// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { strFromU8, unzipSync } from "fflate";
import { describe, expect, it, vi } from "vitest";

import { DeletionRefusedError, InvalidPathError, NoProjectError } from "../../src/host/host.ts";
import type { ScopeFn } from "../../src/host/host.ts";
import { AmbiguousProjectError, fromDirectoryInput, fromDrop, ReservedPathError } from "../../src/host/readonly.ts";
import type { DropEntry } from "../../src/host/readonly.ts";

// scope stands in for core.scope: gantry.yaml and the default content
// directory are read, and nothing else.
const scope: ScopeFn = (files) =>
  Promise.resolve({
    content: "docs/design",
    read: Object.keys(files)
      .filter((p) => p === "gantry.yaml" || p.startsWith("docs/design/"))
      .sort(),
    heads: [],
  });

/** picked is what <input webkitdirectory> gives for a folder: Files with webkitRelativePath. */
function picked(top: string, files: Record<string, string>, lastModified = 5): File[] {
  return Object.entries(files).map(([path, text]) => {
    const file = new File([text], path.split("/").pop() as string, { lastModified });
    Object.defineProperty(file, "webkitRelativePath", { value: `${top}/${path}` });
    return file;
  });
}

const project = {
  "gantry.yaml": "version: 1\n",
  "docs/design/rulings/a.md": "# A\n",
  "docs/design/defects/D-001.md": "# D\n",
  "docs/design/generated/ledger.md": "old\n",
  "README.md": "not read\n",
};

describe("fromDirectoryInput", () => {
  it("opens the picked folder view-only, with project-relative paths", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    expect(host.kind).toBe("readonly");
    expect(host.canWrite).toBe(false);
    expect(host.name).toBe("reference-slice");
    expect(await host.readAll()).toEqual({
      "gantry.yaml": "version: 1\n",
      "docs/design/rulings/a.md": "# A\n",
      "docs/design/defects/D-001.md": "# D\n",
      "docs/design/generated/ledger.md": "old\n",
    });
    expect(await host.stat("docs/design/rulings/a.md")).toEqual({ mtime: 5, size: 4 });
    expect(await host.stat("nope.md")).toBeNull();
    expect(await host.read("README.md")).toBe("not read\n");
    expect(await host.readHead("README.md", 3)).toBe("not");
    expect(await host.read("nope.md")).toBeNull();
  });

  it("finds the project inside a picked parent folder", async () => {
    const files = picked("Projects", Object.fromEntries(Object.entries(project).map(([p, t]) => [`reference-slice/${p}`, t])));
    const host = await fromDirectoryInput(files, { scope });
    expect(host.name).toBe("reference-slice");
    expect(Object.keys(await host.readAll())).toContain("gantry.yaml");
  });

  it("never lists .git", async () => {
    const seen: string[][] = [];
    const host = await fromDirectoryInput(picked("reference-slice", { ...project, ".git/HEAD": "x", "docs/.git/x": "y" }), {
      scope: (files) => {
        seen.push(Object.keys(files));
        return scope(files);
      },
    });
    await host.readAll();
    expect(seen[0]?.some((p) => p.split("/").includes(".git"))).toBe(false);
    expect(seen[0]).toContain("README.md");
  });

  it("leaves out node_modules, which a picked folder hands over whole, and ignores a gantry.yaml inside it", async () => {
    const seen: string[][] = [];
    const host = await fromDirectoryInput(
      picked("reference-slice", {
        ...project,
        "node_modules/pkg/gantry.yaml": "version: 1\n",
        "node_modules/pkg/a.md": "x",
        "tests/node_modules/kit/a.test.ts": "x",
      }),
      {
        scope: (files) => {
          seen.push(Object.keys(files));
          return scope(files);
        },
      },
    );
    expect(host.name).toBe("reference-slice");
    await host.readAll();
    expect(seen[0]?.filter((p) => p.includes("node_modules"))).toEqual([]);
    expect(await host.stat("node_modules/pkg/a.md")).toBeNull();
  });

  it("refuses a folder holding two projects at the same depth, naming both", async () => {
    const files = picked("Projects", {
      "one/gantry.yaml": "version: 1\n",
      "two/gantry.yaml": "version: 1\n",
      "two/deeper/three/gantry.yaml": "version: 1\n",
    });
    const err = await fromDirectoryInput(files, { scope }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(AmbiguousProjectError);
    expect((err as Error).message).toContain("one/gantry.yaml, two/gantry.yaml");
  });

  it("refuses a path that is not project-relative in every read", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await expect(host.read("../x")).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.readHead("/abs", 1)).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.readBlob("a//b")).rejects.toBeInstanceOf(InvalidPathError);
    await expect(host.stat("a\\b")).rejects.toBeInstanceOf(InvalidPathError);
  });

  it("refuses a folder with no gantry.yaml", async () => {
    await expect(fromDirectoryInput(picked("photos", { "a.jpg": "x" }), { scope })).rejects.toBeInstanceOf(
      NoProjectError,
    );
  });
});

describe("pending changes", () => {
  it("write collects changes instead of writing, and readAll shows them", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/a.md": "# B1\n" });
    await host.write({ "docs/design/rulings/c.md": "# B\n", "docs/design/generated/ledger.md": null });
    await host.write({ "docs/design/rulings/a.md": "# B2\n" });
    expect(host.pending()).toEqual({
      "docs/design/rulings/a.md": "# B2\n",
      "docs/design/rulings/c.md": "# B\n",
      "docs/design/generated/ledger.md": null,
    });
    const files = await host.readAll();
    expect(files["docs/design/rulings/a.md"]).toBe("# B2\n");
    expect(files["docs/design/rulings/c.md"]).toBe("# B\n");
    expect(files).not.toHaveProperty("docs/design/generated/ledger.md");
    // The folder on disk is unchanged, so its stamp is too.
    expect(await host.stat("docs/design/rulings/a.md")).toEqual({ mtime: 5, size: 4 });
  });

  it("refuses to delete a file that is not a generated page", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await expect(host.write({ "docs/design/rulings/a.md": null })).rejects.toBeInstanceOf(DeletionRefusedError);
    expect(host.pending()).toEqual({});
    // One the app made is only no longer kept.
    await host.write({ "docs/design/rulings/made.md": "x\n" });
    await host.write({ "docs/design/rulings/made.md": null });
    expect(host.pending()).toEqual({});
  });

  it("downloadPending gives one changed file as itself", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "# B1\n" });
    expect(host.downloadName()).toBe("b.md");
    const blob = host.downloadPending();
    expect(blob.type).toBe("text/plain");
    expect(await blob.text()).toBe("# B1\n");
  });

  it("downloadPending gives several files as a zip with project-relative paths", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/rulings/c.md": "# B\n" });
    expect(host.downloadName()).toBe("reference-slice-changes.zip");
    const blob = host.downloadPending();
    expect(blob.type).toBe("application/zip");
    const zip = unzipSync(new Uint8Array(await blob.arrayBuffer()));
    expect(Object.fromEntries(Object.entries(zip).map(([p, d]) => [p, strFromU8(d)]))).toEqual({
      "docs/design/rulings/b.md": "s\n",
      "docs/design/rulings/c.md": "# B\n",
    });
  });

  it("downloadPending's zip is the same bytes whenever it is made, whatever the clock says", async () => {
    vi.useFakeTimers();
    try {
      const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
      await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/rulings/c.md": "# B\n" });
      vi.setSystemTime(new Date("2026-03-01T10:00:00Z"));
      const first = new Uint8Array(await host.downloadPending().arrayBuffer());
      vi.setSystemTime(new Date("2031-07-15T23:59:58Z"));
      const second = new Uint8Array(await host.downloadPending().arrayBuffer());
      expect(second).toEqual(first);
    } finally {
      vi.useRealTimers();
    }
  });

  it("clearPending forgets the changes once downloaded, but the app keeps showing them", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/generated/ledger.md": null });
    host.clearPending();
    expect(host.pending()).toEqual({});
    expect(host.summary()).toEqual({ changed: [], deleted: [] });
    // The downloaded files are what the project now holds, as far as the app knows.
    const files = await host.readAll();
    expect(files["docs/design/rulings/b.md"]).toBe("s\n");
    expect(files).not.toHaveProperty("docs/design/generated/ledger.md");
  });

  it("after a download, the same changes download again until the next edit", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    expect(host.isDownloaded()).toBe(false);
    await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/generated/ledger.md": null });
    expect(host.isDownloaded()).toBe(false);
    const first = await host.downloadPending().arrayBuffer();
    host.clearPending();
    // The browser may have blocked the download: it can be had again.
    expect(host.isDownloaded()).toBe(true);
    expect(host.downloadSummary()).toEqual({ changed: ["docs/design/rulings/b.md"], deleted: ["docs/design/generated/ledger.md"] });
    expect(host.downloadName()).toBe("reference-slice-changes.zip");
    expect(new Uint8Array(await host.downloadPending().arrayBuffer())).toEqual(new Uint8Array(first));
    host.clearPending(); // downloading again keeps it available
    expect(host.isDownloaded()).toBe(true);
    // A save that carries nothing (retry with nothing kept) is not an edit.
    await host.write({});
    expect(host.isDownloaded()).toBe(true);

    await host.write({ "docs/design/rulings/a.md": "# A2\n" });
    expect(host.isDownloaded()).toBe(false);
    expect(host.downloadSummary()).toEqual({ changed: ["docs/design/rulings/a.md"], deleted: [] });
    expect(host.downloadPath()).toBe("docs/design/rulings/a.md");
  });

  it("summary lists the changed and the deleted paths, sorted", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/rulings/c.md": "# B\n" });
    await host.write({ "docs/design/generated/ledger.md": null });
    expect(host.summary()).toEqual({
      changed: ["docs/design/rulings/b.md", "docs/design/rulings/c.md"],
      deleted: ["docs/design/generated/ledger.md"],
    });
  });

  it("one changed file keeps its project-relative path for the UI", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "s\n" });
    expect(host.downloadPath()).toBe("docs/design/rulings/b.md");
    await host.write({ "docs/design/rulings/c.md": "# B\n" });
    expect(host.downloadPath()).toBeNull();
  });

  it("a deletion makes the download a zip, with .gantry-deleted.txt listing the paths to remove", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/rulings/b.md": "s\n", "docs/design/generated/ledger.md": null });
    expect(host.downloadPath()).toBeNull();
    expect(host.downloadName()).toBe("reference-slice-changes.zip");
    const blob = host.downloadPending();
    expect(blob.type).toBe("application/zip");
    const zip = unzipSync(new Uint8Array(await blob.arrayBuffer()));
    expect(Object.keys(zip).sort()).toEqual([".gantry-deleted.txt", "docs/design/rulings/b.md"]);
    expect(strFromU8(zip[".gantry-deleted.txt"] as Uint8Array)).toBe("docs/design/generated/ledger.md\n");
  });

  it("deletions alone download as a zip holding .gantry-deleted.txt", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/generated/ledger.md": null });
    const zip = unzipSync(new Uint8Array(await host.downloadPending().arrayBuffer()));
    expect(Object.keys(zip)).toEqual([".gantry-deleted.txt"]);
  });

  it("refuses to write the deletions list's own name, which a download needs", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await expect(host.write({ ".gantry-deleted.txt": "x\n" })).rejects.toBeInstanceOf(ReservedPathError);
    expect(host.pending()).toEqual({});
  });

  it("deleting a file the folder never held only drops its pending creation", async () => {
    const host = await fromDirectoryInput(picked("reference-slice", project), { scope });
    await host.write({ "docs/design/generated/new.md": "x\n" });
    await host.write({ "docs/design/generated/new.md": null });
    expect(host.pending()).toEqual({});
    expect(host.summary()).toEqual({ changed: [], deleted: [] });
  });
});

describe("fromDrop", () => {
  // Entries as webkitGetAsEntry gives them; readEntries answers in batches.
  function dirEntry(name: string, children: DropEntry[]): DropEntry {
    let batches = [children.slice(0, 1), children.slice(1), []];
    return {
      isFile: false,
      isDirectory: true,
      name,
      createReader: () => ({
        readEntries: (ok: (entries: DropEntry[]) => void) => {
          const [next = [], ...rest] = batches;
          batches = rest;
          ok(next);
        },
      }),
    };
  }
  function fileEntry(name: string, text: string): DropEntry {
    return { isFile: true, isDirectory: false, name, file: (ok: (f: File) => void) => ok(new File([text], name)) };
  }
  function items(...entries: DropEntry[]): DataTransferItemList {
    return Object.assign(
      entries.map((e) => ({ kind: "file", webkitGetAsEntry: () => e })),
      { length: entries.length },
    ) as unknown as DataTransferItemList;
  }

  it("opens a dropped project folder, skipping .git", async () => {
    const root = dirEntry("reference-slice", [
      fileEntry("gantry.yaml", "version: 1\n"),
      dirEntry(".git", [fileEntry("HEAD", "x")]),
      dirEntry("docs", [dirEntry("design", [dirEntry("rulings", [fileEntry("a.md", "# A\n")])])]),
    ]);
    const host = await fromDrop(items(root), { scope });
    expect(host.name).toBe("reference-slice");
    expect(await host.readAll()).toEqual({
      "gantry.yaml": "version: 1\n",
      "docs/design/rulings/a.md": "# A\n",
    });
    expect(await host.stat(".git/HEAD")).toBeNull();
  });

  it("asks for a folder when files are dropped", async () => {
    await expect(fromDrop(items(fileEntry("gantry.yaml", "")), { scope })).rejects.toThrow(/Drop the project folder/);
  });
});
