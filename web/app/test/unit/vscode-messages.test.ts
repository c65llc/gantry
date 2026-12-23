// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The guards on the messages between VS Code's extension and the embedded
// app, in both directions, and the vscode host and core over a channel
// whose other end is the test.

import { describe, expect, it } from "vitest";

import { Channel, VscodeHost, vscodeCore } from "../../src/host/vscode.ts";
import type { ChannelEnds } from "../../src/host/vscode.ts";
import { checkFromExtension, checkToExtension, checkValue, MAX_CORE_CHARS, MAX_HEAD_BYTES, MAX_WRITE_BYTES } from "../../src/host/vscode-messages.ts";
import type { Request, ToExtension } from "../../src/host/vscode-messages.ts";

const BAD_PATHS = ["", "/etc/passwd", "../outside", "a/../../b", "a//b", "./a", "a\\b", "C:\\x"];

describe("checkToExtension (webview → extension)", () => {
  it("passes each request and notice it knows", () => {
    const good: ToExtension[] = [
      { type: "readAll", id: 1 },
      { type: "read", id: 2, path: "docs/design/rulings/a.md" },
      { type: "readHead", id: 3, path: "docs/design/evidence/blobs/x.png", n: 1024 },
      { type: "readBlob", id: 4, path: "docs/design/evidence/blobs/x.png" },
      { type: "stat", id: 5, path: "gantry.yaml" },
      { type: "listDir", id: 6, dir: "docs/design/defects" },
      { type: "write", id: 7, changes: { "docs/a.md": "text" }, base: { "docs/a.md": null } },
      { type: "core", id: 8, fn: "model", args: [{ "gantry.yaml": "" }] },
      { type: "core", id: 9, fn: "lint", args: [{}, { strict: true }] },
      { type: "core", id: 10, fn: "edit", args: [{}, [{ op: "amend", ruling: "a" }]] },
      { type: "core", id: 11, fn: "rules", args: [] },
      { type: "open", ref: { kind: "ruling", id: "mobile-tab-bar" } },
      { type: "open", ref: { kind: "pass", id: "037" } },
      { type: "rendered", heading: "Mobile tab bar", images: 2, styled: true },
      { type: "applied", outcome: "saved" },
      { type: "edit", id: 12, ops: [{ op: "amend", ruling: "a" }] },
      { type: "replay", id: 13, texts: { "a.md": "x" }, rebuild: true },
      { type: "gitHeld", id: 14, path: "a.md", text: "x" },
      { type: "confirm" },
    ];
    for (const msg of good) expect(checkToExtension(msg), JSON.stringify(msg)).toEqual({ ok: true, value: msg });
  });

  it("refuses an unknown type, a non-message, and a request with no id", () => {
    for (const msg of [null, 42, "readAll", [], { type: "delete", id: 1, path: "a" }, { type: "rm" }, { id: 1 }, { type: "readAll" }, { type: "readAll", id: -1 }, { type: "readAll", id: 1.5 }]) {
      expect(checkToExtension(msg).ok, JSON.stringify(msg)).toBe(false);
    }
    expect(checkToExtension({ type: "nope" })).toEqual({ ok: false, error: 'unknown message type "nope"' });
  });

  it("refuses every path that is not project-relative, wherever it rides", () => {
    for (const path of [...BAD_PATHS, 7, null]) {
      for (const msg of [
        { type: "read", id: 1, path },
        { type: "readBlob", id: 1, path },
        { type: "stat", id: 1, path },
        { type: "readHead", id: 1, path, n: 10 },
        { type: "listDir", id: 1, dir: path },
        // As an object's key, a path is always a string.
        ...(typeof path === "string"
          ? [
              { type: "write", id: 1, changes: { [path]: "x" }, base: { [path]: null } },
              { type: "core", id: 1, fn: "model", args: [{ [path]: "x" }] },
            ]
          : []),
      ]) {
        expect(checkToExtension(msg).ok, JSON.stringify(msg)).toBe(false);
      }
    }
  });

  it("refuses a write that deletes, lacks a base, names extra base files, or is too big", () => {
    const w = (changes: unknown, base: unknown) => checkToExtension({ type: "write", id: 1, changes, base }).ok;
    expect(w({ "a.md": null }, { "a.md": "x" })).toBe(false);
    expect(w({ "a.md": "x" }, {})).toBe(false);
    expect(w({ "a.md": "x" }, { "a.md": 3 })).toBe(false);
    expect(w({ "a.md": "x" }, { "a.md": "y", "b.md": "z" })).toBe(false);
    expect(w({}, {})).toBe(false);
    expect(w("a.md", {})).toBe(false);
    expect(w({ "a.md": "x".repeat(MAX_WRITE_BYTES) }, { "a.md": null })).toBe(true);
    expect(w({ "a.md": "x".repeat(MAX_WRITE_BYTES + 1) }, { "a.md": null })).toBe(false);
    // Counted in UTF-8 bytes, all files together.
    expect(w({ "a.md": "é".repeat(MAX_WRITE_BYTES / 2), "b.md": "x" }, { "a.md": null, "b.md": null })).toBe(false);
  });

  it("refuses a core call it does not forward, or the wrong arguments", () => {
    const c = (fn: unknown, args: unknown) => checkToExtension({ type: "core", id: 1, fn, args }).ok;
    for (const fn of ["scope", "format", "generate", "query", "refs", "symbols", "capture", "close", "constructor", "__proto__"]) expect(c(fn, [{}])).toBe(false);
    expect(c("model", [])).toBe(false);
    expect(c("model", [{ "a.md": 1 }])).toBe(false);
    expect(c("edit", [{}, "ops"])).toBe(false);
    expect(c("edit", [{}, [1]])).toBe(false);
    expect(c("rules", [{}])).toBe(false);
    expect(c("lint", [{}, { base: {} }])).toBe(false);
    expect(c("lint", [{}, { strict: "yes" }])).toBe(false);
    expect(c("model", "files")).toBe(false);
    // The files of a call, together, are capped.
    expect(c("model", [{ "a.md": "x".repeat(MAX_CORE_CHARS - 10) }])).toBe(true);
    expect(c("model", [{ "a.md": "x".repeat(MAX_CORE_CHARS / 2), "b.md": "x".repeat(MAX_CORE_CHARS / 2) }])).toBe(false);
    expect(c("edit", [{ "a.md": "x".repeat(MAX_CORE_CHARS + 1) }, []])).toBe(false);
  });

  it("refuses readHead past its cap, and open of anything but a ruling or a pass", () => {
    expect(checkToExtension({ type: "readHead", id: 1, path: "a", n: MAX_HEAD_BYTES }).ok).toBe(true);
    expect(checkToExtension({ type: "readHead", id: 1, path: "a", n: MAX_HEAD_BYTES + 1 }).ok).toBe(false);
    expect(checkToExtension({ type: "readHead", id: 1, path: "a", n: -1 }).ok).toBe(false);
    for (const ref of [{ kind: "defect", id: "D-1" }, { kind: "ruling", id: "" }, { kind: "ruling" }, "ruling:a"]) {
      expect(checkToExtension({ type: "open", ref }).ok, JSON.stringify(ref)).toBe(false);
    }
  });
});

describe("checkFromExtension and checkValue (extension → webview)", () => {
  it("passes replies, reload and test-apply", () => {
    for (const msg of [
      { type: "reply", id: 1, ok: true, value: null },
      { type: "reply", id: 1, ok: false, error: "no", name: "Error" },
      { type: "reload" },
      { type: "test-apply", ops: [{ op: "amend" }] },
    ]) {
      expect(checkFromExtension(msg).ok, JSON.stringify(msg)).toBe(true);
    }
  });

  it("refuses an unknown type, a malformed reply and malformed ops", () => {
    for (const msg of [
      null,
      { type: "eval", code: "x" },
      { type: "reply", ok: true },
      { type: "reply", id: "1", ok: true },
      { type: "reply", id: 1, ok: false },
      { type: "test-apply", ops: "amend" },
      { type: "test-apply", ops: [1] },
    ]) {
      expect(checkFromExtension(msg).ok, JSON.stringify(msg)).toBe(false);
    }
  });

  it("checks a value against what its request asked for", () => {
    expect(checkValue("readBlob", new Uint8Array([1, 2])).ok).toBe(true);
    expect(checkValue("readBlob", null).ok).toBe(true);
    expect(checkValue("readBlob", "bytes").ok).toBe(false);
    expect(checkValue("edit", { files: { "a.md": "x" }, created: [], diagnostics: [] }).ok).toBe(true);
    expect(checkValue("edit", { files: { "../a.md": "x" } }).ok).toBe(false);
    expect(checkValue("edit", null).ok).toBe(false);
    expect(checkValue("replay", { files: { "a.md": "x" }, unmade: null }).ok).toBe(true);
    expect(checkValue("replay", { files: { "a.md": "x" }, unmade: "does not parse" }).ok).toBe(true);
    expect(checkValue("replay", { files: { "a.md": "x" } }).ok).toBe(false);
    expect(checkValue("replay", { files: { "../a.md": "x" }, unmade: null }).ok).toBe(false);
    expect(checkValue("gitHeld", "saved").ok).toBe(true);
    expect(checkValue("gitHeld", "yes").ok).toBe(false);
    expect(checkValue("readBlob", [1, 2]).ok).toBe(false);
    expect(checkValue("stat", { mtime: 1, size: 2 }).ok).toBe(true);
    expect(checkValue("stat", { mtime: "1", size: 2 }).ok).toBe(false);
    expect(checkValue("read", "text").ok).toBe(true);
    expect(checkValue("read", 3).ok).toBe(false);
    expect(checkValue("listDir", ["docs/a.md"]).ok).toBe(true);
    expect(checkValue("listDir", ["../a.md"]).ok).toBe(false);
    expect(checkValue("readAll", { files: { "a.md": "" }, content: "docs", heads: [] }).ok).toBe(true);
    expect(checkValue("readAll", { files: { "/a.md": "" }, content: "docs", heads: [] }).ok).toBe(false);
    expect(checkValue("readAll", { files: {}, content: "docs", heads: ["/x"] }).ok).toBe(false);
    expect(checkValue("write", { "a.md": "x" }).ok).toBe(true);
    expect(checkValue("write", { "a.md": null }).ok).toBe(false);
    expect(checkValue("core", { rulings: [] }).ok).toBe(true);
    expect(checkValue("core", "model").ok).toBe(false);
  });
});

/** A channel whose extension end is answer: each request gets its value, or throws to fail it. */
function fake(answer: (req: Request) => unknown): { channel: Channel; sent: unknown[]; warned: string[]; push(msg: unknown): void } {
  const sent: unknown[] = [];
  const warned: string[] = [];
  let handle: (data: unknown) => void = () => undefined;
  const ends: ChannelEnds = {
    post: (msg) => {
      sent.push(msg);
      if (!("id" in msg)) return;
      const req = msg;
      queueMicrotask(() => {
        try {
          handle({ type: "reply", id: req.id, ok: true, value: answer(req) });
        } catch (err) {
          handle({ type: "reply", id: req.id, ok: false, error: (err as Error).message, name: (err as Error).name });
        }
      });
    },
    listen: (h) => {
      handle = h;
    },
    warn: (m) => warned.push(m),
  };
  return { channel: new Channel(ends), sent, warned, push: (msg) => handle(msg) };
}

describe("VscodeHost and vscodeCore over a channel", () => {
  const files = { "gantry.yaml": "x", "docs/design/rulings/a.md": "one", "docs/design/evidence/blobs/x.png": "\u0089PNG" };

  it("asks the extension to put texts back and what git has, and never to delete", async () => {
    const { channel, sent } = fake((req) => (req.type === "gitHeld" ? "saved" : { files: { "a.md": "x" }, unmade: null }));
    const host = new VscodeHost(channel, "proj");
    expect(await host.replay({ "a.md": "x" }, true)).toEqual({ files: { "a.md": "x" }, unmade: null });
    expect(await host.gitHeld("a.md", "x")).toBe("saved");
    expect(sent).toEqual([expect.objectContaining({ type: "replay", texts: { "a.md": "x" }, rebuild: true }), expect.objectContaining({ type: "gitHeld", path: "a.md", text: "x" })]);
    await expect(host.replay({ "a.md": null }, false)).rejects.toThrow(/deletes no file/);
  });

  it("puts a record back though the edit also made a missing generated page, which stays", async () => {
    const page = "docs/design/generated/index.md";
    const { channel, sent } = fake(() => ({ files: { "a.md": "x" }, unmade: null }));
    const host = new VscodeHost(channel, "proj");
    expect(await host.replay({ "a.md": "x", [page]: null }, true)).toEqual({ files: { "a.md": "x" }, unmade: null });
    expect(sent).toEqual([expect.objectContaining({ type: "replay", texts: { "a.md": "x" }, rebuild: true })]);
    await expect(host.replay({ [page]: null }, false)).rejects.toThrow(/deletes no file/);
    await expect(host.replay({ "docs/design/rulings/b.md": null }, true)).rejects.toThrow(/deletes no file/);
  });

  it("refuses a replay or a git question of another shape", () => {
    for (const bad of [{ type: "replay", id: 1, texts: { "a.md": null }, rebuild: true }, { type: "replay", id: 1, texts: { "a.md": "x" } }, { type: "gitHeld", id: 1, path: "../a.md", text: "x" }, { type: "gitHeld", id: 1, path: "a.md" }]) {
      expect(checkToExtension(bad).ok, JSON.stringify(bad)).toBe(false);
    }
  });

  it("reads the project and sends each write with the text it last read as its base", async () => {
    const { channel, sent } = fake((req) => {
      if (req.type === "readAll") return { files, content: "docs/design", heads: ["docs/design/evidence/blobs/x.png"] };
      if (req.type === "write") return Object.fromEntries(Object.keys(req.changes).map((p) => [p, `${req.changes[p] ?? ""}\n`]));
      throw new Error(`unexpected ${req.type}`);
    });
    const host = new VscodeHost(channel, "proj");
    expect(await host.readAll()).toEqual(files);
    expect([...host.partial()]).toEqual(["docs/design/evidence/blobs/x.png"]);
    await host.write({ "docs/design/rulings/a.md": "two", "docs/design/defects/D-1.md": "new" });
    expect(sent.at(-1)).toEqual({
      type: "write",
      id: 2,
      changes: { "docs/design/rulings/a.md": "two", "docs/design/defects/D-1.md": "new" },
      base: { "docs/design/rulings/a.md": "one", "docs/design/defects/D-1.md": null },
    });
    // The next base is the editor's text after the write.
    await host.write({ "docs/design/rulings/a.md": "three" });
    expect(sent.at(-1)).toMatchObject({ base: { "docs/design/rulings/a.md": "two\n" } });
  });

  it("refuses, before sending, a bad path, a deletion, and a write to a file read in part", async () => {
    const { channel, sent } = fake(() => ({ files, content: "docs/design", heads: ["docs/design/evidence/blobs/x.png"] }));
    const host = new VscodeHost(channel, "proj");
    await host.readAll();
    const before = sent.length;
    await expect(host.read("../x")).rejects.toThrow(/not a path inside the project/);
    await expect(host.stat("/etc/hosts")).rejects.toThrow(/not a path inside the project/);
    await expect(host.write({ "docs/design/generated/ledger.md": null })).rejects.toThrow(/deletes no file/);
    await expect(host.write({ "docs/design/rulings/a.md": null })).rejects.toThrow(/deletes only generated pages/);
    await expect(host.write({ "docs/design/evidence/blobs/x.png": "x" })).rejects.toThrow(/read only the start/);
    expect(sent.length).toBe(before);
  });

  it("turns blobs into Blobs, keeps a refusal's name, and rejects a reply of the wrong shape", async () => {
    const { channel } = fake((req) => {
      if (req.type === "readBlob") return req.path === "a.png" ? new Uint8Array([1, 2, 3]) : "not bytes";
      if (req.type === "write") throw Object.assign(new Error("Gantry deletes only…"), { name: "DeletionRefusedError" });
      return null;
    });
    const host = new VscodeHost(channel, "proj");
    const blob = await host.readBlob("a.png");
    expect(new Uint8Array(await (blob as Blob).arrayBuffer())).toEqual(new Uint8Array([1, 2, 3]));
    await expect(host.readBlob("b.png")).rejects.toThrow("readBlob did not answer bytes");
    await expect(host.write({ "a.md": "x" })).rejects.toMatchObject({ name: "DeletionRefusedError" });
  });

  it("forwards model, lint, edit and rules, and refuses the rest without a message", async () => {
    const { channel, sent } = fake((req) => (req.type === "core" ? { fn: req.fn, args: req.args } : null));
    const core = vscodeCore(channel);
    expect(await core.model({ "gantry.yaml": "" })).toEqual({ fn: "model", args: [{ "gantry.yaml": "" }] });
    expect(await core.lint({})).toEqual({ fn: "lint", args: [{}] });
    expect(await core.edit({}, [{ op: "close", id: "D-1" }])).toEqual({ fn: "edit", args: [{}, [{ op: "close", id: "D-1" }]] });
    const n = sent.length;
    await expect(core.scope({})).rejects.toThrow(/not available/);
    await expect(core.query({}, "x")).rejects.toThrow(/not available/);
    expect(sent.length).toBe(n);
  });

  it("sends an edit to save as an edit of its ops alone, and confirm as a notice", async () => {
    const result = { files: { "docs/design/rulings/a.md": "two" }, created: [], diagnostics: [] };
    const { channel, sent } = fake((req) => (req.type === "edit" ? result : null));
    const host = new VscodeHost(channel, "proj");
    // The page's files are not sent: the extension edits its own read.
    expect(await host.edit({ "docs/design/rulings/a.md": "forged" }, [{ op: "close", id: "D-1" }])).toEqual(result);
    expect(sent.at(-1)).toEqual({ type: "edit", id: 1, ops: [{ op: "close", id: "D-1" }] });
    host.confirm();
    expect(sent.at(-1)).toEqual({ type: "confirm" });
  });

  it("refuses an edit whose ops are not a list of objects", () => {
    for (const ops of [undefined, "x", [1], [null], {}]) expect(checkToExtension({ type: "edit", id: 1, ops }).ok, JSON.stringify(ops)).toBe(false);
    expect(checkToExtension({ type: "edit", ops: [] }).ok).toBe(false);
  });

  it("drops an unknown message from the extension, and hands on reload", () => {
    const { channel, warned, push } = fake(() => null);
    const seen: unknown[] = [];
    channel.on((m) => seen.push(m));
    push({ type: "eval", code: "alert(1)" });
    push({ type: "reload" });
    expect(seen).toEqual([{ type: "reload" }]);
    expect(warned).toEqual(['Gantry ignored a message from the extension: unknown message type "eval"']);
  });
});
