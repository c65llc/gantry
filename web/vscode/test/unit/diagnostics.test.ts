// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Diagnostics with a core whose lints the test answers by hand: a run that
// read older text never publishes, nested projects keep their own
// findings on a shared file, and a save lints once.

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import type { Diagnostic as Finding, Files, GantryCore, LintResult } from "@c65llc/gantry-core";

import { Diagnostics } from "../../src/diagnostics.ts";
import { Projects } from "../../src/projects.ts";
import { Uri } from "vscode";
import type { StubDocument } from "./vscode-stub.ts";
import { collections, disk, events, textDocuments } from "./vscode-stub.ts";

const encoder = new TextEncoder();

/** One lint call the test has not answered yet. */
interface Call {
  root: string;
  files: Files;
  answer(findings: Finding[]): void;
  fail(error: Error): void;
}

let calls: Call[];
let projects: Projects;
let diagnostics: Diagnostics;
let logged: string[];

/**
 * fakeCore scopes every listed file and holds each lint until the test
 * answers it. close rejects the lints in flight, as the real client does.
 */
function fakeCore(root: () => string): GantryCore {
  const inFlight = new Set<Call>();
  return {
    scope: async (files: Files) => ({ content: "docs", read: Object.keys(files).sort(), heads: [] }),
    lint: (files: Files) =>
      new Promise<LintResult>((resolve, reject) => {
        const call: Call = {
          root: root(),
          files,
          answer: (diagnostics) => {
            inFlight.delete(call);
            resolve({ diagnostics, tally: [], errors: diagnostics.length, warnings: 0, infos: 0, passed: false });
          },
          fail: reject,
        };
        inFlight.add(call);
        calls.push(call);
      }),
    close: () => {
      for (const c of inFlight) c.fail(new Error("gantry core closed"));
      inFlight.clear();
    },
  } as unknown as GantryCore;
}

const finding = (file: string, message: string): Finding =>
  ({ rule: "r", severity: "error", file, path: "", message, docs: "" }) as Finding;

/** next waits for the next unanswered lint call. */
async function next(): Promise<Call> {
  for (let i = 0; i < 200; i++) {
    const c = calls.shift();
    if (c) return c;
    await new Promise((r) => setTimeout(r, 5));
  }
  throw new Error("no lint call came");
}

/** quiet waits a little and reports whether any lint call came. */
async function quiet(): Promise<boolean> {
  await new Promise((r) => setTimeout(r, 40));
  return calls.length === 0;
}

const doc = (path: string, text: string, isDirty = true): StubDocument => ({
  uri: Uri.file(path) as never,
  isDirty,
  getText: () => text,
});

const shown = (path: string) => (collections.at(-1)?.items.get(Uri.file(path).toString()) ?? []).map((d) => d.message);

async function start(files: string[]): Promise<void> {
  disk.clear();
  for (const f of files) disk.set(f, encoder.encode(`${f}\n`));
  let made = 0;
  const roots = files.filter((f) => f.endsWith("/gantry.yaml")).map((f) => f.slice(0, -"/gantry.yaml".length)).sort();
  projects = new Projects(() => {
    const root = roots[made++] ?? "";
    return fakeCore(() => root);
  });
  diagnostics = new Diagnostics(projects, { debounceMs: () => 0, log: (m) => logged.push(m) });
  await projects.refresh();
}

beforeEach(() => {
  calls = [];
  logged = [];
  textDocuments.length = 0;
});

afterEach(() => {
  diagnostics.dispose();
  projects.dispose();
});

describe("Diagnostics", () => {
  it("never publishes a run that read older text than the buffer now holds", async () => {
    await start(["/p/gantry.yaml", "/p/docs/a.md"]);
    (await next()).answer([]); // the first lint, of the disk

    events.change.fire({ document: doc("/p/docs/a.md", "v1") });
    const v1 = await next();
    expect(v1.files["docs/a.md"]).toBe("v1");
    events.change.fire({ document: doc("/p/docs/a.md", "v2") }); // typed while v1 lints
    v1.answer([finding("docs/a.md", "from v1")]);

    const v2 = await next();
    expect(v2.files["docs/a.md"]).toBe("v2");
    v2.answer([finding("docs/a.md", "from v2")]);
    await diagnostics.settled();

    const history = collections.at(-1)?.history.flatMap(([, msgs]) => msgs) ?? [];
    expect(history).not.toContain("from v1");
    expect(shown("/p/docs/a.md")).toEqual(["from v2"]);
  });

  it("shows both nested projects' findings on a file they share, and a project's going clears only its own", async () => {
    // The outer project's content, docs/, holds the inner project.
    await start(["/o/gantry.yaml", "/o/docs/inner/gantry.yaml", "/o/docs/inner/docs/x.md"]);
    const first = [await next(), await next()];
    const outer = first.find((c) => c.root === "/o");
    const inner = first.find((c) => c.root === "/o/docs/inner");
    outer?.answer([finding("docs/inner/docs/x.md", "outer's")]);
    inner?.answer([finding("docs/x.md", "inner's")]);
    await diagnostics.settled();
    expect(shown("/o/docs/inner/docs/x.md").sort()).toEqual(["inner's", "outer's"]);

    // A dirty buffer is laid over both projects, and each re-lints with it.
    const x = doc("/o/docs/inner/docs/x.md", "edited");
    events.change.fire({ document: x });
    const again = [await next(), await next()];
    expect(again.map((c) => c.root).sort()).toEqual(["/o", "/o/docs/inner"]);
    expect(again.find((c) => c.root === "/o")?.files["docs/inner/docs/x.md"]).toBe("edited");
    expect(again.find((c) => c.root === "/o/docs/inner")?.files["docs/x.md"]).toBe("edited");
    // The inner project now lints clean: the outer's finding stays.
    again.find((c) => c.root === "/o/docs/inner")?.answer([]);
    again.find((c) => c.root === "/o")?.answer([finding("docs/inner/docs/x.md", "outer's")]);
    await diagnostics.settled();
    expect(shown("/o/docs/inner/docs/x.md")).toEqual(["outer's"]);

    // Both find it again; then the inner project goes away, taking only its own.
    events.change.fire({ document: doc("/o/docs/inner/docs/x.md", "edited", false) });
    for (const c of [await next(), await next()]) {
      c.answer(c.root === "/o" ? [finding("docs/inner/docs/x.md", "outer's")] : [finding("docs/x.md", "inner's")]);
    }
    await diagnostics.settled();
    expect(shown("/o/docs/inner/docs/x.md").sort()).toEqual(["inner's", "outer's"]);
    disk.delete("/o/docs/inner/gantry.yaml");
    await projects.refresh();
    expect(shown("/o/docs/inner/docs/x.md")).toEqual(["outer's"]);
    expect(logged).toEqual([]);
  });

  it("lints a save once: the watcher's change to an open file is the same text", async () => {
    await start(["/p/gantry.yaml", "/p/docs/a.md"]);
    (await next()).answer([]);
    const a = doc("/p/docs/a.md", "saved", false);
    textDocuments.push(a);
    events.save.fire(a);
    const saved = await next();
    events.changeOnDisk.fire(a.uri as never); // the watcher hears the save after its lint began
    saved.answer([]);
    await diagnostics.settled();
    expect(await quiet()).toBe(true);

    // A file not open that changes on disk lints; one under a build folder does not.
    events.changeOnDisk.fire(Uri.file("/p/dist/bundle.js") as never);
    events.changeOnDisk.fire(Uri.file("/p/node_modules/x/y.js") as never);
    expect(await quiet()).toBe(true);
    events.changeOnDisk.fire(Uri.file("/p/docs/b.md") as never);
    (await next()).answer([]);
  });

  it("logs no failure for a project removed while it lints", async () => {
    await start(["/p/gantry.yaml", "/p/docs/a.md"]);
    const pending = await next();
    disk.delete("/p/gantry.yaml");
    await projects.refresh(); // closes the session: the lint in flight fails
    await diagnostics.settled();
    pending.answer([finding("docs/a.md", "late")]); // too late to count
    await new Promise((r) => setTimeout(r, 20));
    expect(shown("/p/docs/a.md")).toEqual([]);
    expect(logged).toEqual([]);
  });
});
