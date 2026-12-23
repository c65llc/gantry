// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it, vi } from "vitest";

import { DeletionRefusedError, HEAD_BYTES, InvalidPathError, NoProjectError, PartialWriteError } from "../../src/host/host.ts";
import type { ScopeFn } from "../../src/host/host.ts";
import {
  canOpenInPlace,
  memoryRecentStore,
  openFolder,
  PermissionDeniedError,
  reconnect,
  rememberSummary,
  restoreRecent,
  summaryRecorder,
} from "../../src/host/fsaccess.ts";
import { FakeDir, folder } from "./fake-fs.ts";

// scope stands in for core.scope on these folders: the default content
// directory, read in full but its evidence blobs; a blob is a head once
// the manifest names it.
const scope: ScopeFn = (files) => {
  const manifest = files["docs/design/evidence/manifest.yaml"] ?? "";
  const paths = Object.keys(files).sort();
  return Promise.resolve({
    content: "docs/design",
    read: paths.filter(
      (p) => p === "gantry.yaml" || (p.startsWith("docs/design/") && !p.startsWith("docs/design/evidence/blobs/")),
    ),
    heads: paths.filter((p) => p.startsWith("docs/design/evidence/blobs/") && manifest.includes(p.split("/").pop() ?? "\0")),
  });
};

function project() {
  return folder("reference-slice", {
    "gantry.yaml": "version: 1\n",
    "docs/design/rulings/a.md": "# A\n",
    "docs/design/generated/ledger.md": "old\n",
    "docs/design/evidence/manifest.yaml": "frames: [one.png]\n",
    "docs/design/evidence/blobs/one.png": new Uint8Array([137, 80, 78, 71, ...new Array<number>(2000).fill(1)]),
    "docs/design/evidence/blobs/stray.png": "x",
    "notes/todo.txt": "unrelated\n",
    "node_modules/x/package.json": "{}\n",
    ".git/HEAD": "ref: refs/heads/main\n",
  });
}

describe("feature detection", () => {
  it("edits in place only where showDirectoryPicker exists", () => {
    expect(canOpenInPlace({ showDirectoryPicker: () => undefined })).toBe(true);
    expect(canOpenInPlace({})).toBe(false);
  });
});

describe("openFolder", () => {
  it("asks for a read-write folder and remembers it", async () => {
    const dir = project();
    const store = memoryRecentStore();
    const modes: string[] = [];
    const host = await openFolder({
      scope,
      store,
      picker: (opts) => {
        modes.push(opts.mode);
        return Promise.resolve(dir);
      },
    });
    expect(modes).toEqual(["readwrite"]);
    expect(host.kind).toBe("fsaccess");
    expect(host.name).toBe("reference-slice");
    expect(host.canWrite).toBe(true);
    const recent = await restoreRecent({ store });
    expect(recent.map((r) => [r.id, r.name, r.permission])).toEqual([[host.recentId, "reference-slice", "granted"]]);
  });

  it("opening the same folder again keeps one recent entry", async () => {
    const dir = project();
    const store = memoryRecentStore();
    const a = await openFolder({ scope, store, picker: () => Promise.resolve(dir) });
    const b = await openFolder({ scope, store, picker: () => Promise.resolve(dir) });
    expect(b.recentId).toBe(a.recentId);
    expect(await restoreRecent({ store })).toHaveLength(1);
  });

  it("refuses a folder without gantry.yaml", async () => {
    const dir = folder("photos", { "a.jpg": "x" });
    await expect(
      openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(dir) }),
    ).rejects.toBeInstanceOf(NoProjectError);
  });
});

describe("restoreRecent and reconnect", () => {
  async function remembered(permission: "granted" | "prompt" | "denied") {
    const dir = project();
    const store = memoryRecentStore();
    await openFolder({ scope, store, picker: () => Promise.resolve(dir) });
    dir.permission = permission; // as after a reload
    return { dir, store };
  }

  it("reports a remembered folder's permission without asking for it", async () => {
    const { dir, store } = await remembered("prompt");
    const [entry] = await restoreRecent({ store });
    expect(entry?.permission).toBe("prompt");
    expect(dir.requests).toEqual([]);
  });

  it("reconnect asks for read-write permission and opens the folder when granted", async () => {
    const { dir, store } = await remembered("prompt");
    dir.answer = "granted";
    const [entry] = await restoreRecent({ store });
    if (!entry) throw new Error("no recent entry");
    const host = await reconnect(entry, { scope, store });
    expect(dir.requests).toEqual(["readwrite"]);
    expect(host.name).toBe("reference-slice");
    expect(Object.keys(await host.readAll())).toContain("docs/design/rulings/a.md");
  });

  it("reconnect rejects with PermissionDeniedError, never silently, when denied", async () => {
    const { dir, store } = await remembered("prompt");
    dir.answer = "denied";
    const [entry] = await restoreRecent({ store });
    if (!entry) throw new Error("no recent entry");
    const err = await reconnect(entry, { scope, store }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(PermissionDeniedError);
    expect((err as Error).message).toMatch(/Reconnect folder/);
  });

  it("reconnect rejects when the prompt is dismissed (prompt stays prompt)", async () => {
    const { dir, store } = await remembered("prompt");
    dir.answer = "prompt";
    const [entry] = await restoreRecent({ store });
    if (!entry) throw new Error("no recent entry");
    await expect(reconnect(entry, { scope, store })).rejects.toBeInstanceOf(PermissionDeniedError);
  });

  it("rememberSummary stores the lint summary shown in Recent", async () => {
    const { store } = await remembered("granted");
    const [entry] = await restoreRecent({ store });
    if (!entry) throw new Error("no recent entry");
    await rememberSummary(entry.id, { rulings: 10, defects: 4, errors: 0, warnings: 1 }, { store });
    const [again] = await restoreRecent({ store });
    expect(again?.summary).toEqual({ rulings: 10, defects: 4, errors: 0, warnings: 1 });
  });

  it("rememberSummary writes nothing when the summary is unchanged", async () => {
    const { store } = await remembered("granted");
    let saves = 0;
    const counting = { load: () => store.load(), save: (r: Parameters<typeof store.save>[0]) => (saves++, store.save(r)) };
    const [entry] = await restoreRecent({ store });
    if (!entry) throw new Error("no recent entry");
    const summary = { rulings: 10, defects: 4, errors: 0, warnings: 1 };
    await rememberSummary(entry.id, summary, { store: counting });
    await rememberSummary(entry.id, { ...summary }, { store: counting });
    expect(saves).toBe(1);
    await rememberSummary(entry.id, { ...summary, warnings: 0 }, { store: counting });
    expect(saves).toBe(2);
  });
});

describe("summaryRecorder", () => {
  it("writes in order, one at a time, skips counts already written, and retries counts whose write failed", async () => {
    const writes: string[] = [];
    let fail = true;
    const gates: (() => void)[] = [];
    const record = summaryRecorder(async (id, s) => {
      await new Promise<void>((resolve) => gates.push(resolve));
      if (fail) {
        fail = false;
        throw new Error("IndexedDB is unavailable");
      }
      writes.push(`${id}:${s.errors}`);
    });
    const s = (errors: number) => ({ rulings: 1, defects: 1, errors, warnings: 0 });
    const a = record("r", s(1)); // fails
    const b = record("r", s(1)); // retried, as the first never landed
    const c = record("r", s(2));
    const d = record("r", s(2)); // already written by then: skipped
    for (let i = 0; i < 3; i++) {
      await new Promise((r) => setTimeout(r, 0));
      expect(gates).toHaveLength(i + 1); // one write at a time
      gates[i]?.();
    }
    await Promise.all([a, b, c, d]);
    expect(writes).toEqual(["r:1", "r:2"]);
    expect(gates).toHaveLength(3);
  });
});

describe("the fsaccess host", () => {
  async function opened(opts: { canMove?: boolean } = {}) {
    const dir = opts.canMove === false ? folder("reference-slice", {}, { canMove: false }) : project();
    if (opts.canMove === false) {
      for (const [path, text] of Object.entries({ "gantry.yaml": "version: 1\n", "docs/design/rulings/a.md": "s\n" }))
        dir.put(path, text);
    }
    const host = await openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(dir) });
    dir.log.ops.length = 0;
    return { dir, host };
  }

  it("readAll reads gantry.yaml, then what scope says: the content in full, the named blob's head", async () => {
    const { dir, host } = await opened();
    const files = await host.readAll();
    expect(Object.keys(files).sort()).toEqual([
      "docs/design/evidence/blobs/one.png",
      "docs/design/evidence/manifest.yaml",
      "docs/design/generated/ledger.md",
      "docs/design/rulings/a.md",
      "gantry.yaml",
    ]);
    expect(files["docs/design/rulings/a.md"]).toBe("# A\n");
    expect(files["docs/design/evidence/blobs/one.png"]).toHaveLength(HEAD_BYTES);
    expect([...host.partial()]).toEqual(["docs/design/evidence/blobs/one.png"]);
    const read = dir.log.ops.filter((op) => op.startsWith("getFile")).sort();
    expect(read).toEqual([
      "getFile docs/design/evidence/blobs/one.png",
      "getFile docs/design/evidence/manifest.yaml",
      "getFile docs/design/generated/ledger.md",
      "getFile docs/design/rulings/a.md",
      "getFile gantry.yaml",
    ]);
  });

  it("readAll lists the whole folder but .git and node_modules, at any depth", async () => {
    const { dir, host } = await opened();
    dir.put("tests/web/node_modules/kit/a.test.ts", "x");
    dir.put("tests/web/a.test.ts", "x");
    await host.readAll();
    const listed = dir.log.ops.filter((op) => op.startsWith("list "));
    expect(listed).toContain("list notes");
    expect(listed).toContain("list tests/web");
    expect(listed.filter((op) => /(^| |\/)(\.git|node_modules)(\/|$)/.test(op))).toEqual([]);
  });

  it("refuses to write a file it read only in part (an evidence head)", async () => {
    const { dir, host } = await opened();
    await host.readAll();
    await expect(host.write({ "docs/design/evidence/blobs/one.png": "x", "docs/design/rulings/a.md": "y\n" })).rejects.toBeInstanceOf(
      PartialWriteError,
    );
    expect(dir.read("docs/design/rulings/a.md")).toBe("# A\n");
  });

  it("refuses a path that is not project-relative in every read", async () => {
    const { host } = await opened();
    for (const read of [
      () => host.read("../x"),
      () => host.readHead("/abs", 1),
      () => host.readBlob("a//b"),
      () => host.stat("a\\b"),
    ]) {
      await expect(read()).rejects.toBeInstanceOf(InvalidPathError);
    }
  });

  it("a file the browser refuses to open counts as missing, as the CLI finds no such file", async () => {
    const { dir, host } = await opened();
    dir.put("docs/design/secret.md", "x");
    dir.log.denied = ["docs/design/secret.md"];
    expect(await host.read("bad:dir/x.md")).toBeNull();
    expect(await host.stat("docs/design/rulings/a.md ")).toBeNull();
    await expect(host.read("docs/design/secret.md")).rejects.toThrow(/refused/);
  });

  it("stat gives the modified time and size, or null", async () => {
    const { dir, host } = await opened();
    dir.put("docs/design/rulings/a.md", "# A, longer\n", 42);
    expect(await host.stat("docs/design/rulings/a.md")).toEqual({ mtime: 42, size: 12 });
    expect(await host.stat("docs/design/nope.md")).toBeNull();
    expect(await host.stat("nope/deeper.md")).toBeNull();
  });

  it("read gives one file's text, readHead its first bytes, or null", async () => {
    const { dir, host } = await opened();
    dir.put("docs/design/rulings/a.md", "# A changed\n", 43);
    expect(await host.read("docs/design/rulings/a.md")).toBe("# A changed\n");
    expect(await host.readHead("docs/design/rulings/a.md", 3)).toBe("# A");
    expect(await host.read("docs/design/nope.md")).toBeNull();
    expect(await host.readHead("nope/deeper.md", 3)).toBeNull();
  });

  it("writes each file through a temporary file and move()", async () => {
    const { dir, host } = await opened();
    await host.write({ "docs/design/rulings/a.md": "# A2\n", "docs/design/rulings/b.md": "# B\n" });
    expect(dir.read("docs/design/rulings/a.md")).toBe("# A2\n");
    expect(dir.read("docs/design/rulings/b.md")).toBe("# B\n");
    expect(dir.log.ops).toContain("move docs/design/rulings/.a.md.gantry-tmp -> a.md");
    expect(dir.files().some((p) => p.endsWith(".gantry-tmp"))).toBe(false);
  });

  it("overwrites in place, and removes the temporary file, where move() is missing", async () => {
    const { dir, host } = await opened({ canMove: false });
    await host.write({ "docs/design/rulings/a.md": "t\n" });
    expect(dir.read("docs/design/rulings/a.md")).toBe("t\n");
    expect(dir.log.ops).toContain("remove docs/design/rulings/.a.md.gantry-tmp");
    expect(dir.files().some((p) => p.endsWith(".gantry-tmp"))).toBe(false);
  });

  it("removes the temporary file when writing it fails", async () => {
    const { dir, host } = await opened();
    dir.log.failWrite = ".a.md.gantry-tmp";
    await expect(host.write({ "docs/design/rulings/a.md": "x\n" })).rejects.toThrow(/disk full/);
    expect(dir.files().some((p) => p.endsWith(".gantry-tmp"))).toBe(false);
    expect(dir.read("docs/design/rulings/a.md")).toBe("# A\n");
  });

  it("readAll never reads a temporary file left by a crash", async () => {
    const { dir, host } = await opened();
    dir.put("docs/design/rulings/.a.md.gantry-tmp", "half a fi");
    expect(Object.keys(await host.readAll()).some((p) => p.endsWith(".gantry-tmp"))).toBe(false);
  });

  it("deletes generated pages only, and refuses the whole write otherwise", async () => {
    const { dir, host } = await opened();
    await host.readAll();
    await host.write({ "docs/design/generated/ledger.md": null });
    expect(dir.read("docs/design/generated/ledger.md")).toBeUndefined();

    await expect(host.write({ "docs/design/rulings/b.md": "x\n", "docs/design/rulings/a.md": null })).rejects.toBeInstanceOf(
      DeletionRefusedError,
    );
    expect(dir.read("docs/design/rulings/b.md")).toBeUndefined();
    expect(dir.read("docs/design/rulings/a.md")).toBe("# A\n");
  });

  it("deletes a file it made, while the file holds what it wrote", async () => {
    const { dir, host } = await opened();
    await host.readAll();
    const made = "docs/design/rulings/made.md";
    await host.write({ [made]: "x\n" });
    await host.write({ [made]: null });
    expect(dir.read(made)).toBeUndefined();
    await host.write({ [made]: "x\n" });
    dir.put(made, "theirs\n");
    await expect(host.write({ [made]: null })).rejects.toBeInstanceOf(DeletionRefusedError);
    expect(dir.read(made)).toBe("theirs\n");
  });

  it("still knows a file it made as its own when deleting it failed", async () => {
    const { host } = await opened();
    const made = "docs/design/rulings/made.md";
    await host.write({ [made]: "x\n" });
    const refused = vi.spyOn(FakeDir.prototype, "removeEntry").mockRejectedValueOnce(new DOMException("access was refused", "NotAllowedError"));
    await expect(host.write({ [made]: null })).rejects.toThrow("access was refused");
    refused.mockRestore();
    await host.write({ [made]: null });
    expect(await host.stat(made)).toBeNull();
  });

  it("says what git has of a file from the folder's own index, and nothing without one", async () => {
    const { dir, host } = await opened();
    expect(await host.gitHeld("docs/design/rulings/a.md", "# A\n")).toBe("unknown");
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    dir.put(".git/index", "not an index");
    expect(await host.gitHeld("docs/design/rulings/a.md", "# A\n")).toBe("unknown");
  });

  it("deletes a file it made again, as Save again does when the rest of a save failed", async () => {
    const { dir, host } = await opened();
    const made = "docs/design/rulings/made.md";
    await host.write({ [made]: "x\n" });
    await host.write({ [made]: null });
    await host.write({ [made]: null });
    dir.put(made, "theirs\n");
    await expect(host.write({ [made]: null })).rejects.toBeInstanceOf(DeletionRefusedError);
    expect(dir.read(made)).toBe("theirs\n");
  });

  it("refuses paths outside the project", async () => {
    const { host } = await opened();
    await expect(host.write({ "../escape.txt": "x" })).rejects.toThrow(/not a path inside the project/);
  });
});
