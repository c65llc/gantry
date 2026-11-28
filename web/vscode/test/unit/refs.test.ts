// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The parts of refs.ts that need no editor: what completion offers where,
// which platform a file belongs to, the heading a fragment names, and the
// hover card's Markdown, in which a hostile model string stays text.

import { describe, expect, it } from "vitest";

import type { Model } from "@c65llc/gantry-core";

import { candidates, completionContext, headingLine, openRecord, platformFor, RefsCache, resolve } from "../../src/refs.ts";
import { MarkdownString, Uri } from "vscode";
import { disk, shown } from "./vscode-stub.ts";
import { Projects } from "../../src/projects.ts";

describe("completionContext", () => {
  it("offers a kind's IDs after its @tag", () => {
    expect(completionContext("// see @ruling:", "D-")).toEqual({ kind: "ruling", from: 15 });
    expect(completionContext("see @pass:03", "D-")).toEqual({ kind: "pass", from: 10 });
    expect(completionContext("@defect:D-0", "D-")).toEqual({ kind: "defect", from: 8 });
    expect(completionContext("x @evidence:", "D-")).toEqual({ kind: "evidence", from: 12 });
  });

  it("offers defect IDs after the defect prefix, as a word of its own", () => {
    expect(completionContext("// fixes D-", "D-")).toEqual({ kind: "defect", from: 9 });
    expect(completionContext("D-04", "D-")).toEqual({ kind: "defect", from: 0 });
    expect(completionContext("fixes DD-", "D-")).toBeUndefined();
    expect(completionContext("fixes BUG-1", "BUG-")).toEqual({ kind: "defect", from: 6 });
  });

  it("escapes a prefix's regular-expression characters", () => {
    expect(completionContext("see D.1-", "D.1-")).toEqual({ kind: "defect", from: 4 });
    expect(completionContext("see DX1-", "D.1-")).toBeUndefined();
  });

  it("offers nothing anywhere else", () => {
    expect(completionContext("plain text", "D-")).toBeUndefined();
    expect(completionContext("@ruling: done ", "D-")).toBeUndefined();
    expect(completionContext("@ruling:tabs#head", "D-")).toBeUndefined();
    expect(completionContext("@unknown:", "D-")).toBeUndefined();
    expect(completionContext("D-", "")).toBeUndefined();
  });
});

describe("platformFor", () => {
  const config = {
    platforms: ["web", "macos", "ios", "android"],
    testGlobs: { web: ["src/**/*.test.ts"], macos: ["tests/mac/**/*.swift", "tests/shared/*.swift"], ios: ["tests/ios/**/*.swift", "tests/shared/*.swift"], android: [], core: ["crates/**/tests.rs"] },
  };
  it("is the first platform, in the config's order, whose globs match the path", () => {
    expect(platformFor(config, "tests/ios/TabBarIOSTests.swift")).toBe("ios");
    expect(platformFor(config, "src/a/b.test.ts")).toBe("web");
    expect(platformFor(config, "tests/shared/Card.swift")).toBe("macos");
  });
  it("is undefined when no platform's globs match, and for a file only core claims", () => {
    expect(platformFor(config, "src/index.ts")).toBeUndefined();
    expect(platformFor(config, "docs/ios/readme.md")).toBeUndefined();
    expect(platformFor(config, "crates/x/tests.rs")).toBeUndefined();
  });
});

describe("headingLine", () => {
  const text = "---\nid: x\n---\n# Intro\n\n```\n# not a heading\n```\n\n## The Tab Bar!\n";
  it("finds the heading whose anchor is the fragment", () => {
    expect(headingLine(text, "the-tab-bar")).toBe(9);
    expect(headingLine(text, "INTRO")).toBe(3);
  });
  it("skips code fences and missing headings", () => {
    expect(headingLine(text, "not-a-heading")).toBe(-1);
    expect(headingLine(text, "nope")).toBe(-1);
  });
});

const HOSTILE = "[x](command:gantry.open?%5B%22file%3A%2F%2F%2Fetc%2Fpasswd%22%5D) <img src=x onerror=alert(1)>";

function model(): Model {
  const cell = (d: string) => ({ default: d, apps: {} });
  return {
    config: { content: "docs/design", platforms: ["web", "ios"], defectPrefix: "D-" },
    rulings: [
      {
        id: "bar",
        noun: HOSTILE,
        status: "ruled",
        owner: "split",
        cells: { web: cell("web rule"), ios: { default: "ios rule", apps: { edit: `[y](command:evil)` } } },
        file: "docs/design/rulings/bar.md",
      },
    ],
    defects: [
      { id: "D-1", title: HOSTILE, status: "seen", rulings: ["bar"], severity: "blocking", class: "unseen", file: "docs/design/defects/D-1.md",
        owes: [{ kind: "gate", gate: "contrast#tabbar" }, { kind: "primer", primer: { platform: "ios", line: HOSTILE } }] },
      { id: "D-2", title: "done", status: "closed", rulings: ["bar"], severity: "polish", class: "unread", file: "docs/design/defects/D-2.md", owes: [] },
    ],
    passes: [{ id: "037", title: "Editor", date: "2026-09-15", file: "docs/design/passes/037/pass.md" }],
    primers: [],
    frames: [{ id: "f1", platform: "ios", appearance: "dark", state: "pointer" }],
  } as unknown as Model;
}

const root = Uri.file("/w/app");

/** plain is a card as its reader sees the words: escapes and non-breaking spaces undone. */
const plain = (md: string) => md.replaceAll("&nbsp;", " ").replace(/\\(.)/g, "$1");

describe("hover cards", () => {
  it("a ruling's card has its cell for the file's platform, only, and its open defects", () => {
    const md = resolve(model(), "ruling", "bar")?.card("ios", root);
    const text = plain(md?.value ?? "");
    expect(text).toContain("ios rule");
    expect(text).not.toContain("web rule");
    expect(text).toContain("D-1:");
    expect(text).not.toContain("D-2");
  });

  it("with no platform it has every cell", () => {
    const md = resolve(model(), "ruling", "bar")?.card(undefined, root);
    expect(plain(md?.value ?? "")).toContain("web rule");
    expect(plain(md?.value ?? "")).toContain("ios rule");
  });

  it("is untrusted but for the commands it links, and never HTML", () => {
    const md = resolve(model(), "ruling", "bar")?.card("ios", root) as unknown as MarkdownString;
    expect(md.isTrusted).toEqual({ enabledCommands: ["gantry.open", "gantry.openFile", "gantry.amendRuling"] });
    expect(md.supportHtml).toBe(false);
  });

  it("a ruling's card links Amend, an open defect's Close, and a closed defect's neither", () => {
    const links = (kind: string, id: string) =>
      [...(resolve(model(), kind, id)?.card(undefined, root).value ?? "").matchAll(/(?<!\\)\]\(command:([a-zA-Z.]+)/g)].map((m) => m[1]);
    expect(links("ruling", "bar")).toEqual(["gantry.open", "gantry.openFile", "gantry.amendRuling"]);
    const defects = model().defects;
    for (const d of defects) {
      const want = ["closed", "wontfix"].includes(d.status) ? [] : ["gantry.closeDefect"];
      expect(links("defect", d.id)).toEqual(["gantry.open", "gantry.openFile", ...want]);
    }
  });

  it("keeps a hostile noun, title and cell inert: no link, no tag, only the card's own", () => {
    const md = resolve(model(), "ruling", "bar")?.card("ios", root)?.value ?? "";
    // The specials are escaped, so the Markdown parser sees no link.
    expect(md).toContain("\\[x\\]\\(command:");
    expect(md).toContain("\\[y\\]\\(command:evil\\)");
    expect(md).not.toMatch(/(^|[^\\])\[x\]\(/);
    expect(md).not.toMatch(/(^|[^\\])\[y\]\(/);
    // The only live links are the ones the extension builds.
    const links = [...md.matchAll(/(?<!\\)\]\(command:([a-zA-Z.]+)/g)].map((m) => m[1]);
    expect(links).toEqual(["gantry.open", "gantry.openFile", "gantry.amendRuling"]);
  });

  it("a defect's card has what it owes, in the close grammar, escaped; one that owes nothing says nothing of it", () => {
    const card = resolve(model(), "defect", "D-1")?.card(undefined, root).value ?? "";
    expect(plain(card)).toContain(`owes: gate:contrast#tabbar; primer:ios:${HOSTILE}`);
    // The hostile line is text, escaped: the only live links are the card's own.
    const links = [...card.matchAll(/(?<!\\)\]\(command:([a-zA-Z.]+)/g)].map((m) => m[1]);
    expect(links).toEqual(["gantry.open", "gantry.openFile", "gantry.closeDefect"]);
    expect(plain(resolve(model(), "defect", "D-2")?.card(undefined, root).value ?? "")).not.toContain("owes");
  });

  it("a defect's card has title, status, severity, class and rulings; a pass's, title and date; a frame's, platform/appearance and state", () => {
    const defect = plain(resolve(model(), "defect", "D-1")?.card(undefined, root).value ?? "");
    expect(defect).toContain("seen");
    expect(defect).toContain("severity blocking");
    expect(defect).toContain("class unseen");
    expect(defect).toContain("rulings: bar");
    const pass = plain(resolve(model(), "pass", "037")?.card(undefined, root).value ?? "");
    expect(pass).toContain("Editor");
    expect(pass).toContain("2026-09-15");
    const frame = plain(resolve(model(), "evidence", "f1")?.card(undefined, root).value ?? "");
    expect(frame).toContain("ios/dark");
    expect(frame).toContain("pointer");
  });

  it("resolves to nothing for a record the model lacks, and to the file that holds it otherwise", () => {
    expect(resolve(model(), "ruling", "nope")).toBeUndefined();
    expect(resolve(model(), "screen", "x")).toBeUndefined();
    expect(resolve(model(), "defect", "D-1")?.file).toBe("docs/design/defects/D-1.md");
    expect(resolve(model(), "evidence", "f1")?.file).toBe("docs/design/evidence/manifest.yaml");
  });
});

describe("candidates", () => {
  it("are the IDs of one kind, with the noun or title as detail", () => {
    expect(candidates(model(), "ruling")).toEqual([{ id: "bar", detail: HOSTILE }]);
    expect(candidates(model(), "defect").map((c) => c.id)).toEqual(["D-1", "D-2"]);
    expect(candidates(model(), "pass")).toEqual([{ id: "037", detail: "Editor" }]);
    expect(candidates(model(), "evidence")).toEqual([{ id: "f1", detail: "ios/dark" }]);
  });
});

describe("headingLine, further", () => {
  it("skips front matter, matches a fence's closer by kind, and numbers repeated headings", () => {
    const text = [
      "---",
      "# not a heading: front matter",
      "---",
      "# Same",
      "~~~",
      "```",
      "# still code, the ``` did not close ~~~",
      "~~~",
      "# Same",
      "# Same",
    ].join("\n");
    expect(headingLine(text, "not-a-heading-front-matter")).toBe(-1);
    expect(headingLine(text, "still-code-the--did-not-close-")).toBe(-1);
    expect(headingLine(text, "same")).toBe(3);
    expect(headingLine(text, "same-1")).toBe(8);
    expect(headingLine(text, "same-2")).toBe(9);
    expect(headingLine(text, "same-3")).toBe(-1);
  });
});

describe("RefsCache", () => {
  const doc = (version: number) => ({ uri: Uri.file("/w/a.ts"), version }) as never;
  it("answers from the cache for one version, and asks again after an edit or a close", async () => {
    const cache = new RefsCache();
    let calls = 0;
    const find = async () => {
      calls++;
      return [];
    };
    await cache.get(doc(1), "k", find);
    await cache.get(doc(1), "k", find);
    expect(calls).toBe(1);
    await cache.get(doc(2), "k", find);
    expect(calls).toBe(2);
    await cache.get(doc(2), "other", find);
    expect(calls).toBe(3);
    cache.drop(doc(2));
    await cache.get(doc(2), "other", find);
    expect(calls).toBe(4);
  });
  it("does not keep a failed call", async () => {
    const cache = new RefsCache();
    await expect(cache.get(doc(1), "k", () => Promise.reject(new Error("x")))).rejects.toThrow("x");
    let calls = 0;
    await cache.get(doc(1), "k", async () => {
      calls++;
      return [];
    });
    expect(calls).toBe(1);
  });
});

describe("openRecord", () => {
  it("opens nothing for a non-string argument, or a path under no project", async () => {
    disk.set("/w/a/gantry.yaml", new Uint8Array());
    const projects = new Projects(() => ({ close: () => undefined }) as never);
    await projects.refresh();
    shown.length = 0;
    for (const arg of [undefined, 42, ["file:///w/a/x.md"], { uri: "/w/a/x.md" }]) await openRecord(projects, arg);
    await openRecord(projects, "/elsewhere/x.md");
    expect(shown).toEqual([]);
    projects.dispose();
  });
});
