// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import {
  checkChanges,
  DeletionRefusedError,
  KnownTexts,
  HEAD_BYTES,
  InvalidPathError,
  manifestPath,
  NoProjectError,
  PartialWriteError,
  selectFiles,
  skipped,
  VendoredBaseError,
} from "../../src/host/host.ts";
import type { ScopeFn, Tree } from "../../src/host/host.ts";
import { createMemoryHost } from "../../src/host/memory.ts";

/** tree serves texts as a folder would, recording what was listed, read and read in part. */
function tree(texts: Record<string, string>): Tree & { reads: string[]; heads: string[] } {
  const reads: string[] = [];
  const heads: string[] = [];
  return {
    reads,
    heads,
    list: () => Promise.resolve(Object.keys(texts)),
    read: (path) => {
      reads.push(path);
      return Promise.resolve(texts[path] ?? "");
    },
    readHead: (path, n) => {
      heads.push(`${path}:${n}`);
      return Promise.resolve((texts[path] ?? "").slice(0, n));
    },
  };
}

// scope stands in for core.scope on a project whose content directory is
// kb: everything under kb/ but its blobs is read, and a blob is a head once
// the manifest, read in, names it. calls records what each call was given.
function kbScope(calls: Record<string, string>[]): ScopeFn {
  return (files) => {
    calls.push({ ...files });
    const manifest = files["kb/evidence/manifest.yaml"] ?? "";
    const paths = Object.keys(files).sort();
    return Promise.resolve({
      content: "kb",
      read: paths.filter((p) => p === "gantry.yaml" || (p.startsWith("kb/") && !p.startsWith("kb/evidence/blobs/"))),
      heads: paths.filter((p) => p.startsWith("kb/evidence/blobs/") && manifest.includes(p.split("/").pop() ?? "\0")),
    });
  };
}

const kb = {
  "gantry.yaml": "version: 1\ncontent: kb\n",
  "kb/rulings/a.md": "---\nid: a\n---\n",
  "kb/evidence/manifest.yaml": "frames:\n  - {id: f1, blob: one.png}\n",
  "kb/evidence/blobs/one.png": `head${"x".repeat(2000)}`,
  "kb/evidence/blobs/stray.png": "not named\n",
  "src/app.ts": "export {}\n",
};

describe("selectFiles", () => {
  it("lists the folder, reads gantry.yaml, scopes, reads the manifest in, scopes again", async () => {
    const calls: Record<string, string>[] = [];
    const t = tree(kb);
    const { files, content, heads } = await selectFiles(t, kbScope(calls));
    expect(content).toBe("kb");
    // The first call has the whole listing, only gantry.yaml read.
    expect(calls).toHaveLength(2);
    expect(calls[0]).toEqual({
      "gantry.yaml": kb["gantry.yaml"],
      "kb/rulings/a.md": "",
      "kb/evidence/manifest.yaml": "",
      "kb/evidence/blobs/one.png": "",
      "kb/evidence/blobs/stray.png": "",
      "src/app.ts": "",
    });
    // The second has the manifest too.
    expect(calls[1]?.["kb/evidence/manifest.yaml"]).toBe(kb["kb/evidence/manifest.yaml"]);
    expect(files).toEqual({
      "gantry.yaml": kb["gantry.yaml"],
      "kb/rulings/a.md": kb["kb/rulings/a.md"],
      "kb/evidence/manifest.yaml": kb["kb/evidence/manifest.yaml"],
      "kb/evidence/blobs/one.png": kb["kb/evidence/blobs/one.png"].slice(0, HEAD_BYTES),
    });
    expect([...heads]).toEqual(["kb/evidence/blobs/one.png"]);
    // Each file read once; the blob only in part; nothing else.
    expect(t.reads.sort()).toEqual(["gantry.yaml", "kb/evidence/manifest.yaml", "kb/rulings/a.md"]);
    expect(t.heads).toEqual([`kb/evidence/blobs/one.png:${HEAD_BYTES}`]);
  });

  it("scopes once when the content directory has no manifest", async () => {
    const calls: Record<string, string>[] = [];
    const noManifest = Object.fromEntries(Object.entries(kb).filter(([p]) => p !== "kb/evidence/manifest.yaml"));
    const { files, heads } = await selectFiles(tree(noManifest), kbScope(calls));
    expect(calls).toHaveLength(1);
    expect(heads.size).toBe(0);
    expect(Object.keys(files).sort()).toEqual(["gantry.yaml", "kb/rulings/a.md"]);
  });

  it("reads starboard.yaml in the first listing, when the folder holds one", async () => {
    const calls: Record<string, string>[] = [];
    await selectFiles(tree({ ...kb, "starboard.yaml": "version: 1\n" }), kbScope(calls));
    expect(calls[0]?.["starboard.yaml"]).toBe("version: 1\n");
  });

  it("reads an Airframe file by head, never more than 8 MiB + 1 byte of it", async () => {
    const t = tree({ ...kb, "kb/a.tokens.json": '{"a":{"$value":1}}', "kb/components/c.yaml": "id: c\n" });
    const { files } = await selectFiles(t, kbScope([]));
    expect(files["kb/a.tokens.json"]).toBe('{"a":{"$value":1}}');
    expect(files["kb/components/c.yaml"]).toBe("id: c\n");
    expect(t.reads).not.toContain("kb/a.tokens.json");
    expect(t.reads).not.toContain("kb/components/c.yaml");
    expect(t.heads).toContain("kb/a.tokens.json:8388609");
    expect(t.heads).toContain("kb/components/c.yaml:8388609");
  });

  it("reads airframe.lock.json by head too, so an oversized lock cannot abort the load", async () => {
    const t = tree({ ...kb, "airframe.lock.json": '{"version":1}' });
    const scope: ScopeFn = async (f) => {
      const s = await kbScope([])(f);
      return { ...s, read: [...s.read, "airframe.lock.json"] };
    };
    const { files } = await selectFiles(t, scope);
    expect(files["airframe.lock.json"]).toBe('{"version":1}');
    expect(t.reads).not.toContain("airframe.lock.json");
    expect(t.heads).toContain("airframe.lock.json:8388609");
  });

  it("prefers a tree's readCapped (unsaved text over disk) for an Airframe file", async () => {
    const t = { ...tree({ ...kb, "kb/a.tokens.json": "on disk" }), readCapped: (path: string, n: number) => Promise.resolve(`unsaved ${path} ${n}`) };
    const { files } = await selectFiles(t, kbScope([]));
    expect(files["kb/a.tokens.json"]).toBe("unsaved kb/a.tokens.json 8388609");
    expect(t.heads).not.toContain("kb/a.tokens.json:8388609");
  });

  it("reads airframe.yaml in the first listing, when the folder holds one", async () => {
    const calls: Record<string, string>[] = [];
    await selectFiles(tree({ ...kb, "airframe.yaml": "content: ds\n" }), kbScope(calls));
    expect(calls[0]?.["airframe.yaml"]).toBe("content: ds\n");
  });

  it("never lists anything under .git or node_modules, at any depth", async () => {
    const calls: Record<string, string>[] = [];
    await selectFiles(
      tree({ ...kb, "node_modules/x/gantry.yaml": "x", "kb/node_modules/y.md": "y", ".git/HEAD": "h", "kb/rulings/node_modules.md": "z" }),
      kbScope(calls),
    );
    expect(Object.keys(calls[0] ?? {}).filter((p) => p.includes("node_modules") || p.includes(".git"))).toEqual([
      "kb/rulings/node_modules.md",
    ]);
    expect(skipped("a/node_modules/b.ts")).toBe(true);
    expect(skipped("node_modules")).toBe(false); // a file of that name is not a folder of it
  });

  it("finds the manifest of the content directory '.' at the top", () => {
    expect(manifestPath(".")).toBe("evidence/manifest.yaml");
    expect(manifestPath("docs/design")).toBe("docs/design/evidence/manifest.yaml");
  });
});

describe("checkChanges", () => {
  it("deletes only under <content>/generated/", () => {
    expect(() => checkChanges({ "kb/generated/ledger.md": null, "kb/rulings/a.md": "x\n" }, "kb")).not.toThrow();
    expect(() => checkChanges({ "kb/rulings/a.md": null }, "kb")).toThrow(DeletionRefusedError);
    expect(() => checkChanges({ "generated/x.md": null }, "kb")).toThrow(DeletionRefusedError);
  });

  it("with content '.', deletes only under the top-level generated/", () => {
    expect(() => checkChanges({ "generated/ledger.md": null }, ".")).not.toThrow();
    expect(() => checkChanges({ "rulings/a.md": null }, ".")).toThrow(DeletionRefusedError);
  });

  it("refuses to write a file read only in part", () => {
    const heads = new Set(["kb/evidence/blobs/one.png"]);
    expect(() => checkChanges({ "kb/evidence/blobs/one.png": "x" }, "kb", heads)).toThrow(PartialWriteError);
    expect(() => checkChanges({ "kb/rulings/a.md": "x" }, "kb", heads)).not.toThrow();
  });

  it("refuses to write the vendored copy of a base, in any case", () => {
    for (const path of [".gantry/base/suite/gantry.yaml", ".gantry/base/suite/docs/design/rulings/a.md", ".Gantry/BASE/x.md"]) {
      expect(() => checkChanges({ [path]: "x" }, "."), path).toThrow(VendoredBaseError);
      expect(() => checkChanges({ [path]: "x" }, "."), path).toThrow(/gantry extends vendor/);
    }
    expect(() => checkChanges({ ".gantry/lint.baseline.json": "{}" }, ".")).not.toThrow();
    expect(() => checkChanges({ ".gantry/basement/x.md": "x" }, ".")).not.toThrow();
  });

  it("refuses a path that is not project-relative", () => {
    for (const bad of ["", "/abs", "a/../b", "./a", "a//b", "a\\b"]) {
      expect(() => checkChanges({ [bad]: "x" }, "kb"), bad).toThrow(/not a path inside the project/);
    }
  });
});

describe("the memory host", () => {
  it("given scope, reads as the folder hosts do and takes its content directory from it", async () => {
    const host = createMemoryHost(kb, { name: "p", scope: kbScope([]) });
    const files = await host.readAll();
    expect(Object.keys(files).sort()).toEqual([
      "gantry.yaml",
      "kb/evidence/blobs/one.png",
      "kb/evidence/manifest.yaml",
      "kb/rulings/a.md",
    ]);
    expect([...host.partial()]).toEqual(["kb/evidence/blobs/one.png"]);
    await host.write({ "kb/generated/old.md": "x" });
    await host.write({ "kb/generated/old.md": null });
    expect(await host.stat("kb/generated/old.md")).toBeNull();
    await expect(host.write({ "kb/rulings/a.md": null })).rejects.toBeInstanceOf(DeletionRefusedError);
  });

  it("refuses a project without gantry.yaml, as the folder hosts do, before asking scope", async () => {
    let asked = false;
    const scope: ScopeFn = (files) => {
      asked = true;
      return kbScope([])(files);
    };
    const host = createMemoryHost({ "kb/rulings/a.md": "x" }, { name: "loose", scope });
    await expect(host.readAll()).rejects.toBeInstanceOf(NoProjectError);
    await expect(host.readAll()).rejects.toThrow(/^loose has no gantry\.yaml/);
    expect(asked).toBe(false);
  });

  it("refuses to write an evidence head it read in part, and the write changes nothing", async () => {
    const host = createMemoryHost(kb, { name: "p", scope: kbScope([]) });
    await host.readAll();
    await expect(host.write({ "kb/rulings/a.md": "new\n", "kb/evidence/blobs/one.png": "x" })).rejects.toBeInstanceOf(
      PartialWriteError,
    );
    expect(await host.read("kb/rulings/a.md")).toBe(kb["kb/rulings/a.md"]);
  });

  it("without scope, readAll gives the text files and leaves blobs out", async () => {
    const host = createMemoryHost(
      { "gantry.yaml": "version: 1\n" },
      { name: "p", blobs: new Map([["docs/design/evidence/blobs/aa/x.png", new Uint8Array([137, 80])]]) },
    );
    expect(await host.readAll()).toEqual({ "gantry.yaml": "version: 1\n" });
    expect(await host.readBlob("docs/design/evidence/blobs/aa/x.png")).not.toBeNull();
  });

  it("refuses a path that is not project-relative in every read", async () => {
    const host = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "p" });
    await expect(host.read("../x")).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.readHead("/abs", 1)).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.readBlob("a//b")).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.stat("./gantry.yaml")).rejects.toBeInstanceOf(InvalidPathError);
  });

  it("reads one file, or null for a missing one", async () => {
    const host = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "p" });
    expect(await host.read("gantry.yaml")).toBe("version: 1\n");
    expect(await host.read("nope.md")).toBeNull();
    expect(await host.readHead("gantry.yaml", 3)).toBe("ver");
    expect(await host.readHead("nope.md", 3)).toBeNull();
  });

  it("stamps each write with a later time, and its size in bytes", async () => {
    const host = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "p" });
    const before = await host.stat("gantry.yaml");
    await host.write({ "gantry.yaml": "é\n" });
    const after = await host.stat("gantry.yaml");
    expect(after?.size).toBe(3);
    expect(after?.mtime).toBeGreaterThan(before?.mtime ?? Infinity);
  });

  it("a host that cannot write changes nothing, but still checks the write", async () => {
    const host = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "p", canWrite: false });
    await host.write({ "docs/design/rulings/a.md": "x" });
    expect(await host.read("docs/design/rulings/a.md")).toBeNull();
    await expect(host.write({ "gantry.yaml": null })).rejects.toBeInstanceOf(DeletionRefusedError);
  });
});

describe("KnownTexts", () => {
  it("knows each file's texts, the newest of them once there are many", () => {
    const known = new KnownTexts();
    known.saw({ a: "1", b: null });
    expect(known.unknown({ a: "1", b: null })).toBeNull();
    expect(known.unknown({ a: "2" })).toBe("a");
    expect(known.unknown({ b: "1" })).toBe("b");
    for (let i = 2; i <= 200; i++) known.saw({ a: String(i) });
    known.saw({ a: "1" });
    known.saw({ a: "201" });
    expect(known.unknown({ a: "2" })).toBe("a");
    expect(known.unknown({ a: "1" })).toBeNull();
  });
});
