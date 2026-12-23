// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The tauri host over a mocked invoke: a fake of the Rust commands that
// keeps the project in memory. It reads through selectFiles, sends only
// root ids and clean paths, writes only what core computed from its own
// read, and the files-changed event drives the app's external-change
// check, as focus does in the PWA (Review Focus 4).

import type { CaptureInput, CaptureOptions, CaptureResult, EditOp, EditResult, Files, Head, LintResult, Model, RuleInfo, ScopeResult } from "@c65llc/gantry-core";
import { describe, expect, it, vi } from "vitest";

import { DeletionRefusedError, InvalidPathError, NoProjectError, PartialWriteError, UnknownTextError } from "../../src/host/host.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { createProject, DIRTY_UNCHECKED_WARNING, followChanges, onDropped, openDialog, openRecentCheckout, recentCheckouts, TauriHost, WriteRefusedError } from "../../src/host/tauri.ts";
import type { Bridge, HostCore } from "../../src/host/tauri.ts";
import { CAPTURE_DROPPED, CAPTURE_READY, FILES_CHANGED } from "../../src/host/tauri-messages.ts";
import { createState, RELOADED_NOTICE } from "../../src/state.ts";
import { blobPath, kbProject, POINTER_SHA, PULLED_SHA } from "../../e2e/fixtures/kb-project.ts";
import { realCore } from "./real-core.ts";

const CONTENT = "docs/design";
const RULING = `${CONTENT}/rulings/a.md`;
const BLOB = `${CONTENT}/evidence/blobs/aa.png`;
const MANIFEST = `${CONTENT}/evidence/manifest.yaml`;
const GENERATED = `${CONTENT}/generated/index.md`;

interface Entry {
  bytes: Uint8Array;
  mtime: number;
}

const enc = new TextEncoder();
const dec = new TextDecoder();

/**
 * FakeDesktop answers the commands as main.rs does, for one root (id 0)
 * holding files, and emits files-changed after a write and on refresh.
 */
class FakeDesktop {
  files = new Map<string, Entry>();
  calls: [string, Record<string, unknown>][] = [];
  listeners = new Map<string, ((e: { payload: unknown }) => void)[]>();
  clock = 1;
  /** A refusal the next write answers with, as Rust would. */
  /** What git has of every file. */
  held = "changed";
  refuseWrite: { name: string; message: string } | undefined;
  /** How many stats to refuse next, as Rust would when access to the folder goes. */
  refuseStats = 0;
  /** How many stats to refuse once the next write lands. */
  refuseStatsAfterWrite = 0;
  /** Fail the next write after its first file, as Rust writing file by file can. */
  failAfterFirst = false;
  head: (Head & { dirtyChecked: boolean }) | null = { commit: "0123456789abcdef0123456789abcdef01234567", dirty: false, dirtyChecked: false };
  picked: string | null = "/home/someone/proj";
  recents = [{ path: "/home/someone/proj", name: "proj", openedAt: 5 }];
  watchFolder: { name: string } | null = { name: "captures" };

  constructor(files: Record<string, string | Uint8Array>) {
    for (const [p, v] of Object.entries(files)) this.put(p, v);
  }

  put(path: string, v: string | Uint8Array): void {
    this.files.set(path, { bytes: typeof v === "string" ? enc.encode(v) : v, mtime: this.clock++ });
  }

  text(path: string): string | undefined {
    const e = this.files.get(path);
    return e && dec.decode(e.bytes);
  }

  emit(event: string, payload: unknown): void {
    for (const h of this.listeners.get(event) ?? []) h({ payload });
  }

  bridge(): Bridge {
    return {
      invoke: (cmd, args = {}) => this.invoke(cmd, args),
      listen: (event, handler) => {
        const list = this.listeners.get(event) ?? [];
        list.push(handler);
        this.listeners.set(event, list);
        return Promise.resolve(() => {
          this.listeners.set(event, (this.listeners.get(event) ?? []).filter((h) => h !== handler));
        });
      },
    };
  }

  invoke(cmd: string, args: Record<string, unknown>): Promise<unknown> {
    this.calls.push([cmd, args]);
    const path = args["path"] as string;
    const refuse = (name: string, message = name) => Promise.reject({ name, message });
    if ("rootId" in args && args["rootId"] !== 0) return refuse("UnknownRootError");
    switch (cmd) {
      case "open_dialog":
        return Promise.resolve(this.picked === null ? null : { rootId: 0, name: "proj" });
      case "initialize_project":
        if (this.picked === null) return Promise.resolve(null);
        for (const [p, text] of Object.entries(args["files"] as Record<string, string>)) this.put(p, text);
        return Promise.resolve({ rootId: 0, name: "proj" });
      case "open_recent":
        return this.recents.some((r) => r.path === path) ? Promise.resolve({ rootId: 0, name: "proj" }) : refuse("NotRecentError");
      case "recents":
        return Promise.resolve(this.recents);
      case "list":
        return Promise.resolve([...this.files.keys()].sort());
      case "read_text":
        return Promise.resolve(this.files.has(path) ? this.text(path) : null);
      case "read_head": {
        const e = this.files.get(path);
        return Promise.resolve(e ? dec.decode(e.bytes.subarray(0, args["n"] as number)) : null);
      }
      case "read_blob": {
        const e = this.files.get(path);
        // Tauri gives a raw Response's bytes as an ArrayBuffer.
        return e ? Promise.resolve(e.bytes.slice().buffer) : refuse("NotFoundError");
      }
      case "stat": {
        if (this.refuseStats > 0) {
          this.refuseStats--;
          return refuse("IoError", `${path}: permission denied`);
        }
        const e = this.files.get(path);
        return Promise.resolve(e ? { mtime: e.mtime, size: e.bytes.length } : null);
      }
      case "write": {
        if (this.refuseWrite) {
          const r = this.refuseWrite;
          this.refuseWrite = undefined;
          return Promise.reject(r);
        }
        const changes = args["changes"] as Record<string, string | null>;
        const blobs = args["blobs"] as Record<string, string>;
        for (const [p, t] of Object.entries(changes)) {
          if (t === null) this.files.delete(p);
          else this.put(p, t);
          if (this.failAfterFirst) {
            this.failAfterFirst = false;
            return Promise.reject({ name: "IoError", message: `after ${p}: disk full` });
          }
        }
        for (const [p, b] of Object.entries(blobs)) this.put(p, Uint8Array.from(atob(b), (c) => c.charCodeAt(0)));
        this.refuseStats += this.refuseStatsAfterWrite;
        this.refuseStatsAfterWrite = 0;
        this.emit(FILES_CHANGED, { rootId: 0 });
        return Promise.resolve([...Object.keys(changes), ...Object.keys(blobs)].sort());
      }
      case "git_head":
        return Promise.resolve(this.head);
      case "refresh":
        this.emit(FILES_CHANGED, { rootId: 0 });
        return Promise.resolve(null);
      case "set_watch_folder":
        return Promise.resolve(this.watchFolder);
      case "cli_run":
        return Promise.resolve(args["action"] === "evidence-pull" ? null : { command: "gantry doctor", code: 0, stdout: "ok\n", stderr: "", truncated: false, timedOut: false });
      case "git_look":
        return Promise.resolve({ repository: true, head: null, files: Object.fromEntries((args["paths"] as string[]).map((p) => [p, this.held])) });
      default:
        return refuse("UnknownCommand");
    }
  }

  called(cmd: string): Record<string, unknown>[] {
    return this.calls.filter(([c]) => c === cmd).map(([, a]) => a);
  }
}

const PNG = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3]);

function project(): Record<string, string | Uint8Array> {
  return {
    "gantry.yaml": "version: 1\n",
    [RULING]: "# A\n",
    [MANIFEST]: "frames: []\n",
    [BLOB]: PNG,
    [GENERATED]: "generated\n",
    "node_modules/x/a.md": "# not a record\n",
    "README.md": "not scoped\n",
  };
}

const EMPTY_MODEL = { config: { content: CONTENT } } as unknown as Model;

/**
 * fakeCore scopes the content directory's markdown and yaml in full and
 * its evidence blobs as heads; edit sets each op's ruling path to its
 * summary; capture writes the manifest and one blob per input.
 */
function fakeCore(log: string[] = []) {
  const core = {
    scope(files: Files): Promise<ScopeResult> {
      const paths = Object.keys(files).sort();
      return Promise.resolve({
        content: CONTENT,
        read: paths.filter((p) => p === "gantry.yaml" || (p.startsWith(`${CONTENT}/`) && !p.includes("/blobs/"))),
        heads: Object.hasOwn(files, MANIFEST) ? paths.filter((p) => p.includes("/evidence/blobs/")) : [],
      });
    },
    edit(files: Files, ops: EditOp[]): Promise<EditResult> {
      log.push(`edit:${Object.keys(files).length}`);
      const out: Record<string, string> = {};
      for (const op of ops) if (op.op !== "generate") out[op.ruling ?? ""] = `${op.summary ?? ""} (from ${files[op.ruling ?? ""] === undefined ? "nothing" : "a read"})`;
      return Promise.resolve({ files: out, created: [], diagnostics: [] });
    },
    capture(files: Files, inputs: CaptureInput[], options: CaptureOptions, head: Head): Promise<CaptureResult> {
      log.push(`capture:${head.commit}:${Object.hasOwn(files, MANIFEST)}`);
      const blobs: Record<string, string> = {};
      inputs.forEach((x, i) => {
        blobs[`${CONTENT}/evidence/blobs/new${i}.png`] = x.data;
      });
      return Promise.resolve({ files: { [MANIFEST]: `frames: ${inputs.length} ${options.platform}\n` }, blobs, frames: [], warnings: [] });
    },
    model: (): Promise<Model> => Promise.resolve(EMPTY_MODEL),
    lint: (): Promise<LintResult> => Promise.resolve({ diagnostics: [], tally: [], errors: 0, warnings: 0, infos: 0, passed: true }),
    rules: (): Promise<RuleInfo[]> => Promise.resolve([]),
    // fmt appends "# formatted" to gantry.yaml and a ruling; generate
    // rewrites the generated index from the ruling and removes an obsolete page.
    format: (files: Files) =>
      Promise.resolve({ "gantry.yaml": `${files["gantry.yaml"] ?? ""}# formatted\n`, [RULING]: `${files[RULING] ?? ""}# formatted\n` }),
    generate: (files: Files) =>
      Promise.resolve({ write: { [GENERATED]: `index of ${files[RULING]?.length ?? 0}\n` }, remove: [`${CONTENT}/generated/old.md`] }),
  };
  return core satisfies HostCore;
}

async function opened(files = project(), log: string[] = []) {
  const desk = new FakeDesktop(files);
  const core = fakeCore(log);
  const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
  return { desk, core, host };
}

describe("TauriHost reads", () => {
  it("is a writing host named for its folder", async () => {
    const { host } = await opened();
    expect(host.kind).toBe("tauri");
    expect(host.canWrite).toBe(true);
    expect(host.name).toBe("proj");
  });

  it("reads the project in selectFiles' two steps: the scoped files in full, the evidence blobs' heads", async () => {
    const { desk, host } = await opened();
    const files = await host.readAll();
    expect(Object.keys(files).sort()).toEqual([BLOB, GENERATED, MANIFEST, RULING, "gantry.yaml"].sort());
    expect(files[BLOB]).toBe(dec.decode(PNG));
    expect([...host.partial()]).toEqual([BLOB]);
    expect(desk.called("read_head")).toEqual([{ rootId: 0, path: BLOB, n: 1024 }]);
    // Only what scope named is read; README.md and node_modules never are.
    expect(desk.called("read_text").map((a) => a["path"]).sort()).toEqual([GENERATED, MANIFEST, RULING, "gantry.yaml"].sort());
  });

  it("reads Airframe's files whole, never as a head, and one over 8 MiB as too large without reading it", async () => {
    const TOKENS = "design-system/base.tokens.json";
    const HUGE = "design-system/huge.tokens.json";
    const files = { ...project(), "airframe.yaml": "content: design-system\n", [TOKENS]: '{"color":{}}', [HUGE]: new Uint8Array(8 * 1024 * 1024 + 10) };
    const desk = new FakeDesktop(files);
    const base = fakeCore();
    const core = {
      ...base,
      async scope(f: Files): Promise<ScopeResult> {
        const s = await base.scope(f);
        return { ...s, read: [...s.read, ...Object.keys(f).filter((p) => p.endsWith(".tokens.json"))] };
      },
    } satisfies HostCore;
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const read = await host.readAll();
    expect(read[TOKENS]).toBe('{"color":{}}');
    expect(new TextEncoder().encode(read[HUGE] ?? "").length).toBe(8 * 1024 * 1024 + 1);
    expect(desk.called("read_head").map((a) => a["path"])).not.toContain(TOKENS);
    expect(desk.called("read_text").map((a) => a["path"])).not.toContain(HUGE);
    expect(host.partial().has(TOKENS)).toBe(false);
  });

  it("refuses a folder with no gantry.yaml", async () => {
    const { host } = await opened({ "README.md": "x" });
    await expect(host.readAll()).rejects.toBeInstanceOf(NoProjectError);
  });

  it("reads one file, a head, a blob, a stat and a directory", async () => {
    const { host } = await opened();
    expect(await host.read(RULING)).toBe("# A\n");
    expect(await host.read(`${CONTENT}/missing.md`)).toBeNull();
    expect(await host.readHead(BLOB, 4)).toBe(dec.decode(PNG.subarray(0, 4)));
    const blob = await host.readBlob(BLOB);
    expect(new Uint8Array(await (blob as Blob).arrayBuffer())).toEqual(PNG);
    expect(await host.readBlob(`${CONTENT}/evidence/blobs/none.png`)).toBeNull();
    expect(await host.stat(RULING)).toEqual({ mtime: expect.any(Number), size: 4 });
    expect(await host.stat("nope.md")).toBeNull();
    expect(await host.listDir(`${CONTENT}/rulings`)).toEqual([RULING]);
    expect(await host.listDir(`${CONTENT}/nothing`)).toEqual([]);
  });

  it("never sends a path that is not project-relative", async () => {
    const { desk, host } = await opened();
    for (const bad of ["../x", "/etc/hosts", "C:\\x", "\\\\?\\C:\\x", "a//b", ""]) {
      await expect(host.read(bad)).rejects.toBeInstanceOf(InvalidPathError);
      await expect(host.readHead(bad, 4)).rejects.toBeInstanceOf(InvalidPathError);
      await expect(host.readBlob(bad)).rejects.toBeInstanceOf(InvalidPathError);
      await expect(host.stat(bad)).rejects.toBeInstanceOf(InvalidPathError);
      await expect(host.listDir(bad)).rejects.toBeInstanceOf(InvalidPathError);
    }
    expect(desk.calls).toEqual([]);
  });

  it("refuses an answer that is not what was asked for", async () => {
    const desk = new FakeDesktop(project());
    const bridge = desk.bridge();
    const lying: Bridge = { ...bridge, invoke: (cmd, args) => (cmd === "list" ? Promise.resolve(["../../etc/passwd"]) : bridge.invoke(cmd, args)) };
    const host = new TauriHost(lying, { rootId: 0, name: "proj" }, { core: fakeCore() });
    await expect(host.readAll()).rejects.toThrow(/list did not answer paths inside the project/);
  });
});

describe("TauriHost writes only what core computed from its own read", () => {
  it("writes an edit's result, with the content directory, and once confirmed never again", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "new" } as EditOp]);
    expect(res.files).toEqual({ [RULING]: "new (from a read)" });
    await host.write(res.files);
    expect(desk.text(RULING)).toBe("new (from a read)");
    expect(desk.called("write")).toEqual([{ rootId: 0, changes: res.files, blobs: {}, about: { label: "Edit", kept: [] } }]);
    // Until the app confirms it (it took the stamps), Save again may write it again.
    await host.write(res.files);
    host.confirm();
    // Once confirmed, the same result is not written again.
    await expect(host.write(res.files)).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.called("write")).toHaveLength(2);
  });

  it("lays a later edit over one whose write failed, and writes only both together", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const other = `${CONTENT}/rulings/b.md`;
    const first = await host.edit({}, [{ op: "amend", ruling: other, summary: "one" } as EditOp]);
    desk.refuseWrite = { name: "IoError", message: "disk full" };
    await expect(host.write(first.files)).rejects.toMatchObject({ name: "IoError" });
    const second = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "two" } as EditOp]);
    // Neither alone: the first would drop the second, the second the first.
    await expect(host.write(first.files)).rejects.toBeInstanceOf(WriteRefusedError);
    await expect(host.write(second.files)).rejects.toBeInstanceOf(WriteRefusedError);
    await host.write({ ...first.files, ...second.files });
    expect(desk.text(other)).toBe("one (from nothing)");
    expect(desk.text(RULING)).toBe("two (from a read)");
  });

  it("runs edits one at a time, each laid over the one before", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const other = `${CONTENT}/rulings/b.md`;
    const [first, second] = await Promise.all([
      host.edit({}, [{ op: "amend", ruling: other, summary: "one" } as EditOp]),
      host.edit({}, [{ op: "amend", ruling: other, summary: "two" } as EditOp]),
    ]);
    expect(first.files[other]).toBe("one (from nothing)");
    // Run after the first was added: worked out from it, not from the read alone.
    expect(second.files[other]).toBe("two (from a read)");
    await host.write({ ...first.files, ...second.files });
    expect(desk.text(other)).toBe("two (from a read)");
  });

  it("never writes a landed edit again over text written since", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "mine" } as EditOp]);
    await host.write(res.files);
    // Not confirmed, and the file was written since (the user, an agent).
    desk.put(RULING, "# the user's own text\n");
    await expect(host.write(res.files)).rejects.toBeInstanceOf(WriteRefusedError);
    // Nor any later edit laid over it, until a fresh read.
    const later = await host.edit({}, [{ op: "amend", ruling: `${CONTENT}/rulings/b.md`, summary: "later" } as EditOp]);
    await expect(host.write({ ...res.files, ...later.files })).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.text(RULING)).toBe("# the user's own text\n");
    expect(desk.called("write")).toHaveLength(1);
    await host.readAll();
    const fresh = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "again" } as EditOp]);
    await host.write(fresh.files);
    expect(desk.text(RULING)).toBe("again (from a read)");
  });

  it("holds a write that failed part way to each file's text before or after it", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const B = `${CONTENT}/rulings/b.md`;
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "a" } as EditOp, { op: "amend", ruling: B, summary: "b" } as EditOp]);
    desk.failAfterFirst = true;
    await expect(host.write(res.files)).rejects.toMatchObject({ name: "IoError" });
    expect(desk.text(RULING)).toBe("a (from a read)");
    expect(desk.text(B)).toBeUndefined();
    // The user edits the file that landed: the retry would write over it, so it is refused.
    desk.put(RULING, "# the user's own text\n");
    await expect(host.write(res.files)).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.text(RULING)).toBe("# the user's own text\n");
    expect(desk.called("write")).toHaveLength(1);
  });

  it("retries a write that failed part way when nothing else wrote its files", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const B = `${CONTENT}/rulings/b.md`;
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "a" } as EditOp, { op: "amend", ruling: B, summary: "b" } as EditOp]);
    desk.failAfterFirst = true;
    await expect(host.write(res.files)).rejects.toMatchObject({ name: "IoError" });
    await host.write(res.files);
    expect(desk.text(RULING)).toBe("a (from a read)");
    expect(desk.text(B)).toBe("b (from nothing)");
  });

  it("never replays a written edit over a later one", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const first = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "one" } as EditOp]);
    await host.write(first.files);
    // Not confirmed (the stat after it failed), then edited again.
    const second = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "two" } as EditOp]);
    await expect(host.write(first.files)).rejects.toBeInstanceOf(WriteRefusedError);
    await host.write({ ...first.files, ...second.files });
    host.confirm();
    await expect(host.write(first.files)).rejects.toBeInstanceOf(WriteRefusedError);
    await expect(host.write(second.files)).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.text(RULING)).toBe("two (from a read)");
  });

  it("computes from its own read, never the files the page passes", async () => {
    const log: string[] = [];
    const { host } = await opened(project(), log);
    await host.readAll();
    const forged = { [RULING]: "forged", "secret.md": "x" };
    const res = await host.edit(forged, [{ op: "amend", ruling: RULING, summary: "s" } as EditOp]);
    expect(res.files[RULING]).toBe("s (from a read)");
    expect(log).toEqual(["edit:5"]);
  });

  it("refuses a write core did not compute, or one that differs from it at all", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    await expect(host.write({ [RULING]: "made up" })).rejects.toBeInstanceOf(WriteRefusedError);
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "x" } as EditOp]);
    await expect(host.write({ [RULING]: `${res.files[RULING]}!` })).rejects.toBeInstanceOf(WriteRefusedError);
    await expect(host.write({ ...res.files, [`${CONTENT}/rulings/b.md`]: "extra" })).rejects.toBeInstanceOf(WriteRefusedError);
    await expect(host.write(res.files, { [`${CONTENT}/evidence/blobs/z.png`]: "eA==" })).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.called("write")).toEqual([]);
  });

  it("forgets every result at a fresh read", async () => {
    const { host } = await opened();
    await host.readAll();
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "x" } as EditOp]);
    await host.readAll();
    await expect(host.write(res.files)).rejects.toBeInstanceOf(WriteRefusedError);
  });

  it("keeps a result whose write failed, for Save again, and passes Rust's refusal on by name", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const res = await host.edit({}, [{ op: "amend", ruling: RULING, summary: "x" } as EditOp]);
    desk.refuseWrite = { name: "IoError", message: "docs/design/rulings/a.md: disk full" };
    const err = await host.write(res.files).catch((e: unknown) => e);
    expect(err).toMatchObject({ name: "IoError", message: "docs/design/rulings/a.md: disk full" });
    await host.write(res.files);
    expect(desk.text(RULING)).toBe("x (from a read)");
  });

  it("refuses, before Rust, a deletion outside generated/ and a write to a partial head", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    await expect(host.write({ [RULING]: null })).rejects.toBeInstanceOf(DeletionRefusedError);
    await expect(host.write({ [BLOB]: "truncated" })).rejects.toBeInstanceOf(PartialWriteError);
    await expect(host.write({}, { [BLOB]: "eA==" })).rejects.toBeInstanceOf(PartialWriteError);
    await expect(host.write({ "../x.md": "x" })).rejects.toBeInstanceOf(InvalidPathError);
    expect(desk.called("write")).toEqual([]);
  });

  it("writes fmt's and generate's changes under content, an obsolete generated page deleted, as an edit's, and nothing else", async () => {
    const { desk, host } = await opened({ ...project(), [`${CONTENT}/generated/old.md`]: "old\n" });
    await host.readAll();
    const formatted = await host.tidy({}, "format");
    // gantry.yaml is outside content, which the desktop app never writes:
    // fmt's change to it is left out, not kept to fail every later save.
    expect(formatted).toEqual({ [RULING]: `${desk.text(RULING)}# formatted\n` });
    const generated = await host.tidy({}, "generate");
    // generate runs on the formatted ruling, laid over the read.
    expect(generated).toEqual({ [GENERATED]: `index of ${formatted[RULING]?.length}\n`, [`${CONTENT}/generated/old.md`]: null });
    await expect(host.write(generated)).rejects.toBeInstanceOf(WriteRefusedError);
    await host.write({ ...formatted, ...generated });
    expect(desk.text(RULING)).toBe(formatted[RULING]);
    expect(desk.files.has(`${CONTENT}/generated/old.md`)).toBe(false);
  });

  it("writes nothing for an empty write", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    await host.write({});
    expect(desk.called("write")).toEqual([]);
  });

  it("writes a capture's manifest and blobs, stamped with git's head, exactly as core gave them", async () => {
    const log: string[] = [];
    const { desk, host } = await opened(project(), log);
    await host.readAll();
    const options = { platform: "ios", appearance: "light", pass: "", device: "", app: "", label: "", note: "" };
    const res = await host.capture([{ name: "a.png", data: "iVBORw==" }], options);
    expect(log).toEqual(["capture:0123456789abcdef0123456789abcdef01234567:true"]);
    // The app reads the commit from files and runs no git: it says dirt was not checked.
    expect(res.warnings).toEqual([DIRTY_UNCHECKED_WARNING]);
    await expect(host.write(res.files)).rejects.toBeInstanceOf(WriteRefusedError);
    await host.write(res.files, res.blobs);
    expect(desk.text(MANIFEST)).toBe("frames: 1 ios\n");
    expect([...(desk.files.get(`${CONTENT}/evidence/blobs/new0.png`)?.bytes ?? [])]).toEqual([0x89, 0x50, 0x4e, 0x47]);
    // The new blob is the host's now, read in part like any other.
    expect(host.partial().has(`${CONTENT}/evidence/blobs/new0.png`)).toBe(true);
  });

  it("holds a capture whose write failed part way to the manifest's text before or after it", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const options = { platform: "ios", appearance: "light", pass: "", device: "", app: "", label: "", note: "" };
    const res = await host.capture([{ name: "a.png", data: "iVBORw==" }], options);
    desk.failAfterFirst = true;
    await expect(host.write(res.files, res.blobs)).rejects.toMatchObject({ name: "IoError" });
    expect(desk.text(MANIFEST)).toBe("frames: 1 ios\n");
    // The user edits the manifest that landed: the retry would write over it, so it is refused.
    desk.put(MANIFEST, "frames: [the user's]\n");
    await expect(host.write(res.files, res.blobs)).rejects.toBeInstanceOf(WriteRefusedError);
    expect(desk.text(MANIFEST)).toBe("frames: [the user's]\n");
    expect(desk.called("write")).toHaveLength(1);
  });

  it("retries a capture whose write failed part way when nothing else wrote the manifest", async () => {
    const { desk, host } = await opened();
    await host.readAll();
    const options = { platform: "ios", appearance: "light", pass: "", device: "", app: "", label: "", note: "" };
    const res = await host.capture([{ name: "a.png", data: "iVBORw==" }], options);
    desk.failAfterFirst = true;
    await expect(host.write(res.files, res.blobs)).rejects.toMatchObject({ name: "IoError" });
    await host.write(res.files, res.blobs);
    expect(desk.text(MANIFEST)).toBe("frames: 1 ios\n");
    expect(desk.files.has(`${CONTENT}/evidence/blobs/new0.png`)).toBe(true);
  });

  it("captures with no commit when git has none", async () => {
    const log: string[] = [];
    const { desk, host } = await opened(project(), log);
    desk.head = null;
    await host.readAll();
    expect(await host.gitHead()).toBeNull();
    const options = { platform: "ios", appearance: "light", pass: "", device: "", app: "", label: "", note: "" };
    const res = await host.capture([{ name: "a.png", data: "iVBORw==" }], options);
    expect(log).toEqual(["capture::true"]);
    // No commit: core's own no-git warning is the one, not the dirt warning.
    expect(res.warnings).toEqual([]);
  });

  it("a later edit sees the host's own earlier write", async () => {
    const { host } = await opened();
    await host.readAll();
    const first = await host.edit({}, [{ op: "amend", ruling: `${CONTENT}/rulings/new.md`, summary: "one" } as EditOp]);
    expect(first.files[`${CONTENT}/rulings/new.md`]).toBe("one (from nothing)");
    await host.write(first.files);
    const second = await host.edit({}, [{ op: "amend", ruling: `${CONTENT}/rulings/new.md`, summary: "two" } as EditOp]);
    expect(second.files[`${CONTENT}/rulings/new.md`]).toBe("two (from a read)");
  });
});

/** appendingCore is fakeCore whose edit adds each op's summary to its ruling's text, as an amendment does. */
function appendingCore() {
  return {
    ...fakeCore(),
    edit(files: Files, ops: EditOp[]): Promise<EditResult> {
      const out: Record<string, string> = {};
      for (const op of ops) {
        if (op.op === "generate") continue;
        const path = op.ruling ?? "";
        out[path] = `${out[path] ?? files[path] ?? ""}${op.summary ?? ""}\n`;
      }
      return Promise.resolve({ files: out, created: [], diagnostics: [] });
    },
  } satisfies HostCore;
}

describe("a save that fails, through the app's state", () => {
  it("asks Rust to run a CLI action by root and action alone, and gives its output or null when declined", async () => {
    const { desk, host } = await opened();
    expect(await host.runCli("doctor")).toEqual({ command: "gantry doctor", code: 0, stdout: "ok\n", stderr: "", truncated: false, timedOut: false });
    expect(await host.runCli("evidence-pull")).toBeNull();
    expect(desk.called("cli_run")).toEqual([
      { rootId: 0, action: "doctor" },
      { rootId: 0, action: "evidence-pull" },
    ]);
  });

  async function running() {
    const desk = new FakeDesktop(project());
    const core = appendingCore();
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    await state.open(host);
    return { desk, host, state };
  }
  const amend = (summary: string) => [{ op: "amend", ruling: RULING, summary } as EditOp];

  it("takes a saved edit back and makes it again, naming each write and the files History keeps", async () => {
    const { desk, state } = await running();
    await state.apply(amend("first"));
    expect(await state.undo()).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\n");
    expect(await state.redo()).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\n");
    expect(desk.called("write").map((a) => a["about"])).toEqual(["Amend Ruling", "Undo Amend Ruling", "Redo Amend Ruling"].map((label) => ({ label, kept: [RULING] })));
    // git has been asked before the undo alone.
    expect(desk.called("git_look")).toEqual([{ rootId: 0, paths: [RULING] }]);
  });

  it("takes back an edit whose write failed, and an edit after it", async () => {
    const { desk, state } = await running();
    await state.apply(amend("first"));
    desk.refuseWrite = { name: "IoError", message: "disk full" };
    expect(await state.apply(amend("second"))).toBe("failed");
    expect(await state.undo()).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\n");
    expect(await state.undo()).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\n");
  });

  it("takes a ruling back alone when its pages cannot be made again, as Rust is then asked to write", async () => {
    const page = `${CONTENT}/generated/index.md`;
    const desk = new FakeDesktop({ ...project(), [page]: "old\n" });
    let isBroken = false;
    const base = appendingCore();
    const core = {
      ...base,
      edit: async (files: Files, ops: EditOp[]) => {
        const made = await base.edit(files, ops);
        return { ...made, files: { ...made.files, [page]: "new\n" } };
      },
      generate: (files: Files) => (isBroken ? Promise.reject(new Error("does not parse")) : base.generate(files)),
    } satisfies HostCore;
    const state = createState(core);
    await state.open(new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core }));
    expect(await state.apply(amend("first"))).toBe("saved");
    isBroken = true;
    expect(await state.undo()).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\n");
    expect(desk.text(page)).toBe("new\n");
  });

  it("takes back a new ruling whose save failed before it was written", async () => {
    const { desk, state } = await running();
    const fresh = `${CONTENT}/rulings/fresh.md`;
    desk.refuseStats = 1;
    expect(await state.apply([{ op: "amend", ruling: fresh, summary: "new" } as EditOp])).toBe("failed");
    expect(desk.called("write")).toEqual([]);
    expect(await state.undo()).toBe("saved");
    expect(state.files.value[fresh]).toBeUndefined();
    expect(state.dirty.value.size).toBe(0);
  });

  it("does not take back a ruling git has, and says which", async () => {
    const { desk, state } = await running();
    await state.apply(amend("first"));
    desk.held = "saved";
    expect(await state.undo()).toBeNull();
    expect(state.notices.value).toMatch(/^Can't undo Amend Ruling: git already has /);
    expect(state.gitHas.value).toEqual({ notice: state.notices.value, path: RULING });
    expect(desk.text(RULING)).toBe("# A\nfirst\n");
    expect(state.canUndo.value).toBe(false);
  });

  it("takes back an edit that never reached the disk, though git has the file as it is there", async () => {
    const { desk, state } = await running();
    desk.held = "saved";
    desk.refuseWrite = { name: "IoError", message: "disk full" };
    expect(await state.apply(amend("first"))).toBe("failed");
    expect(await state.undo()).toBe("saved");
    expect(state.files.value[RULING]).toBe("# A\n");
  });

  it("puts back only text it has read, core made, or History or git gave for that file", async () => {
    const { desk, host, state } = await running();
    await expect(host.replay({ [RULING]: "made up\n" }, true)).rejects.toBeInstanceOf(UnknownTextError);
    host.learnedFrom("history_texts", { rootId: 1, id: 1 }, { before: { [RULING]: "made up\n" } });
    await expect(state.applyRestore({ [RULING]: "made up\n" }, state.files.value)).rejects.toThrow(/puts back only text/);
    expect(desk.called("write")).toEqual([]);
    host.learnedFrom("history_texts", { rootId: 0, id: 1 }, { before: { [RULING]: "older\n", gone: null }, after: { [RULING]: "# A\n" } });
    expect(await state.applyRestore({ [RULING]: "older\n" }, state.files.value)).toBe("saved");
    host.learnedFrom("git_version_text", { rootId: 0, path: RULING, commit: "c" }, "oldest\n");
    expect(await state.applyRestore({ [RULING]: "oldest\n" }, state.files.value)).toBe("saved");
    expect(desk.text(RULING)).toBe("oldest\n");
    expect(await state.undo()).toBe("saved");
    expect(desk.text(RULING)).toBe("older\n");
  });

  it("keeps the first amendment when the same ruling is amended again before Save again", async () => {
    const { desk, state } = await running();
    desk.refuseWrite = { name: "IoError", message: "disk full" };
    expect(await state.apply(amend("first"))).toBe("failed");
    expect(state.notices.value).toMatch(/^Not saved: disk full/);
    expect(await state.apply(amend("second"))).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\nsecond\n");
    expect(state.files.value[RULING]).toBe("# A\nfirst\nsecond\n");
    expect(state.notices.value).toBeNull();
  });

  it("keeps the first amendment when the stat before its write failed", async () => {
    const { desk, state } = await running();
    desk.refuseStats = 1;
    expect(await state.apply(amend("first"))).toBe("failed");
    expect(desk.called("write")).toEqual([]);
    expect(await state.apply(amend("second"))).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\nsecond\n");
  });

  it("saves again a write that landed when the stat after it failed, and edits on after", async () => {
    const { desk, state } = await running();
    desk.refuseStatsAfterWrite = 1;
    expect(await state.apply(amend("first"))).toBe("failed");
    expect(state.notices.value).toMatch(/^Saved, not confirmed:/);
    expect(desk.text(RULING)).toBe("# A\nfirst\n");
    expect(await state.retrySave()).toBe("saved");
    expect(state.notices.value).toBeNull();
    expect(desk.called("write")).toHaveLength(2);
    expect(desk.text(RULING)).toBe("# A\nfirst\n");
    // Confirmed: the next edit is written alone, over the first.
    expect(await state.apply(amend("second"))).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\nsecond\n");
    expect(desk.called("write").at(-1)?.["changes"]).toEqual({ [RULING]: "# A\nfirst\nsecond\n" });
  });

  it("amends on after a write whose stat failed, writing both together", async () => {
    const { desk, state } = await running();
    desk.refuseStatsAfterWrite = 1;
    expect(await state.apply(amend("first"))).toBe("failed");
    expect(await state.apply(amend("second"))).toBe("saved");
    expect(desk.text(RULING)).toBe("# A\nfirst\nsecond\n");
    expect(state.notices.value).toBeNull();
  });
});

describe("opening a folder and the recent checkouts", () => {
  it("opens through the dialog, or gives null when it is cancelled", async () => {
    const desk = new FakeDesktop(project());
    const host = await openDialog(desk.bridge(), { core: fakeCore() });
    expect(host).toBeInstanceOf(TauriHost);
    expect(host?.name).toBe("proj");
    desk.picked = null;
    expect(await openDialog(desk.bridge(), { core: fakeCore() })).toBeNull();
  });

  it("has Rust write a new project into the folder its dialog picks, or gives null when it is cancelled", async () => {
    const desk = new FakeDesktop({});
    const files = { "gantry.yaml": "version: 1\n", "docs/design/rulings/.gitkeep": "" };
    const host = await createProject(desk.bridge(), files, { core: fakeCore() });
    expect(host).toBeInstanceOf(TauriHost);
    expect(desk.calls.find(([cmd]) => cmd === "initialize_project")?.[1]).toEqual({ files });
    desk.picked = null;
    expect(await createProject(desk.bridge(), files, { core: fakeCore() })).toBeNull();
    await expect(createProject(desk.bridge(), { "../x": "" }, { core: fakeCore() })).rejects.toThrow(/files maps paths inside the project/);
  });

  it("reopens a recent checkout by Rust's own path, and lists them", async () => {
    const desk = new FakeDesktop(project());
    expect(await recentCheckouts(desk.bridge())).toEqual(desk.recents);
    const host = await openRecentCheckout(desk.bridge(), "/home/someone/proj", { core: fakeCore() });
    expect(host.name).toBe("proj");
    await expect(openRecentCheckout(desk.bridge(), "/etc", { core: fakeCore() })).rejects.toMatchObject({ name: "NotRecentError" });
  });
});

describe("the external-change path, driven by files-changed (Review Focus 4)", () => {
  async function running() {
    const desk = new FakeDesktop(project());
    const core = fakeCore();
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    await state.open(host);
    const warn = vi.fn();
    const stop = await followChanges(host, state, warn);
    return { desk, host, state, stop, warn };
  }

  /** settled waits until the state's queue (checkDisk, reload) has run. */
  async function settled(state: ReturnType<typeof createState>) {
    await state.checkDisk();
  }

  it("a file changed on disk reloads it and says Reloaded", async () => {
    const { desk, state } = await running();
    desk.put(RULING, "# A, changed by an agent\n");
    desk.emit(FILES_CHANGED, { rootId: 0 });
    await settled(state);
    expect(state.notices.value).toBe(RELOADED_NOTICE);
    expect(state.files.value[RULING]).toBe("# A, changed by an agent\n");
  });

  it("relints on an unread target appearing and disappearing without reloading or opening it", async () => {
    const target = "external/guide.md";
    const { files } = kbProject();
    files["kb/rulings/tabs.md"] += "\n[Guide](../../external/guide.md).\n";
    const desk = new FakeDesktop(files);
    const core = realCore();
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    const check = vi.spyOn(state, "checkDisk");
    const stop = await followChanges(host, state);
    const unresolved = () => state.lint.value?.diagnostics.filter((d) => d.rule === "link-unresolved").map((d) => d.path);
    const changed = () => {
      desk.emit(FILES_CHANGED, { rootId: 0 });
      return check.mock.results.at(-1)?.value;
    };
    try {
      await state.open(host);
      // The first lint runs in the background; under a loaded runner the
      // real core can take longer than waitFor's default second.
      await vi.waitFor(() => expect(unresolved()).toEqual([`../../${target}`]), { timeout: 15_000 });
      desk.put(target, "just a target");
      expect(await changed()).toBe(false);
      expect(unresolved()).toEqual([]);
      desk.files.delete(target);
      expect(await changed()).toBe(false);
      expect(unresolved()).toEqual([`../../${target}`]);
      expect(state.reads.value).toBe(1);
      expect(desk.calls.filter(([, args]) => args["path"] === target)).toEqual([]);
    } finally {
      stop();
      state.close();
      core.close();
    }
  });

  it("files-changed refreshes added rulings and deleted evidence heads", async () => {
    const { files, blobs } = kbProject();
    const desk = new FakeDesktop({ ...files, ...blobs });
    const core = realCore();
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    const stop = await followChanges(host, state);
    const pulled = blobPath(PULLED_SHA);
    try {
      await state.open(host);
      expect(state.model.value?.rulings.map((r) => r.id)).toEqual(["safe-area", "tabs"]);
      desk.put("kb/rulings/sidebar.md", (files["kb/rulings/tabs.md"] ?? "").replace("id: tabs", "id: sidebar"));
      desk.emit(FILES_CHANGED, { rootId: 0 });
      await settled(state);
      expect(state.model.value?.rulings.map((r) => r.id)).toEqual(["safe-area", "sidebar", "tabs"]);

      // The listing sees the removal first: the head is not stat'd for it.
      const statted = desk.called("stat").length;
      desk.files.delete(pulled);
      desk.emit(FILES_CHANGED, { rootId: 0 });
      await settled(state);
      expect(state.model.value?.frames.find((frame) => frame.id === "f-pulled")?.state).toBe("missing");
      expect(state.files.value).not.toHaveProperty(pulled);
      expect(desk.called("stat").slice(statted).some((args) => args["path"] === pulled)).toBe(false);
      expect(state.reads.value).toBe(3);
    } finally {
      stop();
      state.close();
      core.close();
    }
  });

  it("files-changed reads again only the evidence head Git LFS replaced at the same path", async () => {
    const { files, blobs } = kbProject();
    const desk = new FakeDesktop({ ...files, ...blobs });
    const core = realCore();
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    const stop = await followChanges(host, state);
    const pointer = blobPath(POINTER_SHA);
    const frameState = (id: string) => state.model.value?.frames.find((frame) => frame.id === id)?.state;
    try {
      await state.open(host);
      expect(frameState("f-pointer")).toBe("pointer");
      const heads = desk.called("read_head").length;
      const png = blobs[blobPath(PULLED_SHA)];
      if (!png) throw new Error("fixture has no PNG");
      desk.put(pointer, png);
      desk.emit(FILES_CHANGED, { rootId: 0 });
      await settled(state);
      expect(frameState("f-pointer")).toBe("pulled");
      expect(desk.called("read_head").slice(heads).map((args) => args["path"])).toEqual([pointer]);
      expect(state.reads.value).toBe(1);
      expect(state.notices.value).toBeNull();
    } finally {
      stop();
      state.close();
      core.close();
    }
  });

  it("the app's own write emits files-changed and reloads nothing", async () => {
    const { desk, state } = await running();
    const outcome = await state.apply([{ op: "amend", ruling: RULING, summary: "mine" } as EditOp]);
    expect(outcome).toBe("saved");
    expect(desk.called("write")).toHaveLength(1);
    await settled(state);
    expect(state.notices.value).toBeNull();
    expect(state.files.value[RULING]).toBe("mine (from a read)");
  });

  it("an edit to a file that changed on disk reloads instead of overwriting it", async () => {
    const { desk, state } = await running();
    desk.put(RULING, "# theirs\n");
    const outcome = await state.apply([{ op: "amend", ruling: RULING, summary: "mine" } as EditOp]);
    expect(outcome).toBe("reloaded");
    expect(desk.text(RULING)).toBe("# theirs\n");
    expect(state.notices.value).toBe(RELOADED_NOTICE);
  });

  it("an explicit refresh runs the same check", async () => {
    const { desk, host, state } = await running();
    desk.put(RULING, "# refreshed\n");
    await host.refresh();
    await settled(state);
    expect(state.notices.value).toBe(RELOADED_NOTICE);
    expect(desk.called("refresh")).toEqual([{ rootId: 0 }]);
  });

  it("ignores another root's event and a malformed one, and stops when told", async () => {
    const { desk, state, stop, warn } = await running();
    const check = vi.spyOn(state, "checkDisk");
    desk.emit(FILES_CHANGED, { rootId: 4 });
    desk.emit(FILES_CHANGED, { path: "/etc/hosts" });
    expect(check).not.toHaveBeenCalled();
    expect(warn).toHaveBeenCalledTimes(1);
    desk.emit(FILES_CHANGED, { rootId: 0 });
    expect(check).toHaveBeenCalledTimes(1);
    stop();
    expect(desk.listeners.get(FILES_CHANGED)).toEqual([]);
  });

  it("does nothing once another project is open", async () => {
    const { desk, state } = await running();
    const other = new TauriHost(new FakeDesktop(project()).bridge(), { rootId: 0, name: "other" }, { core: fakeCore() });
    await state.open(other);
    const check = vi.spyOn(state, "checkDisk");
    desk.emit(FILES_CHANGED, { rootId: 0 });
    expect(check).not.toHaveBeenCalled();
  });
});

describe("captures brought in, and recorded through the app's state", () => {
  const file = { name: "shot.png", base64: btoa("PNG") };

  it("hears a drop onto the window and this root's watch folder, and nothing else", async () => {
    const { desk, host } = await opened();
    const got: unknown[] = [];
    const warn = vi.fn();
    const stop = await host.onCaptures((c) => got.push(c), warn);
    desk.emit(CAPTURE_DROPPED, { files: [file], refused: [{ name: "shots", reason: "is a folder" }] });
    desk.emit(CAPTURE_READY, { rootId: 0, files: [file], refused: [] });
    desk.emit(CAPTURE_READY, { rootId: 0, files: [], refused: [{ name: "huge.mov", reason: "is over 64 MiB" }] });
    desk.emit(CAPTURE_READY, { rootId: 3, files: [file], refused: [] });
    desk.emit(CAPTURE_READY, { rootId: 0, ...file });
    desk.emit(CAPTURE_DROPPED, { files: [{ name: "/Users/x/a.png", base64: "" }], refused: [] });
    expect(got).toEqual([
      { files: [file], refused: [{ name: "shots", reason: "is a folder" }] },
      { files: [file], refused: [] },
      { files: [], refused: [{ name: "huge.mov", reason: "is over 64 MiB" }] },
    ]);
    // The old shape, and the path in a drop, are refused.
    expect(warn).toHaveBeenCalledTimes(2);
    stop();
    expect(desk.listeners.get(CAPTURE_DROPPED)).toEqual([]);
    expect(desk.listeners.get(CAPTURE_READY)).toEqual([]);
  });

  it("asks Rust for the watch folder by root alone, and gives its name", async () => {
    const { desk, host } = await opened();
    expect(await host.setWatchFolder()).toEqual({ name: "captures" });
    desk.watchFolder = null;
    expect(await host.setWatchFolder()).toBeNull();
    expect(desk.called("set_watch_folder")).toEqual([{ rootId: 0 }, { rootId: 0 }]);
  });

  async function running() {
    const desk = new FakeDesktop(project());
    const log: string[] = [];
    const core = fakeCore(log);
    const host = new TauriHost(desk.bridge(), { rootId: 0, name: "proj" }, { core });
    const state = createState(core);
    await state.open(host);
    await followChanges(host, state);
    return { desk, host, state, log };
  }

  const OPTS = { platform: "ios", appearance: "dark", pass: "", device: "", app: "", label: "", note: "" };

  it("writes the manifest and blobs core made, reads the project afresh, and reloads nothing", async () => {
    const { desk, state, log } = await running();
    const reads = state.reads.value;
    const { outcome, result } = await state.capture([{ name: file.name, data: file.base64 }], OPTS);
    expect(outcome).toBe("saved");
    expect(result?.warnings).toEqual([DIRTY_UNCHECKED_WARNING]);
    expect(log).toContain("capture:0123456789abcdef0123456789abcdef01234567:true");
    expect(desk.text(MANIFEST)).toBe("frames: 1 ios\n");
    expect(desk.text(`${CONTENT}/evidence/blobs/new0.png`)).toBe("PNG");
    expect(state.files.value[MANIFEST]).toBe("frames: 1 ios\n");
    // Taken in place: no fresh read, and the blob is held as its head.
    expect(state.reads.value).toBe(reads);
    expect(state.files.value[`${CONTENT}/evidence/blobs/new0.png`]).toBe("PNG");
    // The write's own files-changed finds nothing moved.
    await state.checkDisk();
    expect(state.notices.value).toBeNull();
  });

  it("reloads, writing nothing, when the manifest changed on disk", async () => {
    const { desk, state } = await running();
    desk.put(MANIFEST, "frames: [theirs]\n");
    const { outcome, result } = await state.capture([{ name: file.name, data: file.base64 }], OPTS);
    expect(outcome).toBe("reloaded");
    expect(result).toBeNull();
    expect(desk.called("write")).toEqual([]);
    expect(desk.text(MANIFEST)).toBe("frames: [theirs]\n");
    expect(state.notices.value).toBe(RELOADED_NOTICE);
  });

  it("passes on a refused write, and is refused where the host records no captures", async () => {
    const { desk, state } = await running();
    desk.refuseWrite = { name: "IoError", message: "disk full" };
    await expect(state.capture([{ name: file.name, data: file.base64 }], OPTS)).rejects.toThrow("disk full");
    const memory = createState(fakeCore());
    await memory.open(createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "m", scope: fakeCore().scope }));
    await expect(memory.capture([], OPTS)).rejects.toThrow(/desktop app/);
  });
});

describe("a drop with no project open", () => {
  it("is heard whatever is open, and its folder named, so the Open screen can say what to do", async () => {
    const desk = new FakeDesktop(project());
    const got: unknown[] = [];
    const warn = vi.fn();
    const stop = await onDropped(desk.bridge(), (d) => got.push(d), warn);
    desk.emit(CAPTURE_DROPPED, { files: [], refused: [{ name: "proj", reason: "is a folder" }] });
    desk.emit(CAPTURE_DROPPED, { files: "nope", refused: [] });
    expect(got).toEqual([{ files: [], refused: [{ name: "proj", reason: "is a folder" }] }]);
    expect(warn).toHaveBeenCalledTimes(1);
    stop();
    expect(desk.listeners.get(CAPTURE_DROPPED)).toEqual([]);
  });
});
