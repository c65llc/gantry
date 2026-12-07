// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The two-step scope (docs/reference/core.md), through the real
// gantry.wasm, on a project whose content directory is kb: a host learns
// kb from the first core.scope, only then finds the evidence manifest, and
// only a second scope names the blobs to read the heads of. Each host's
// readAll must hold the manifest and the heads, and equal the steps done
// by hand; the model it gives must see every frame in its state.

import { rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import type { Files, GantryCore } from "@c65llc/gantry-core";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";

import { blobPath, kbProject, MISSING_SHA, POINTER_SHA, PULLED_SHA } from "../../e2e/fixtures/kb-project.ts";
import { memoryRecentStore, openFolder } from "../../src/host/fsaccess.ts";
import type { Host, ScopeFn } from "../../src/host/host.ts";
import { HEAD_BYTES } from "../../src/host/host.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { fromDrop } from "../../src/host/readonly.ts";
import { createState } from "../../src/state.ts";
import { NodeDir, nodeDropEntry } from "./node-dir.ts";
import { readTree, realCore, scopedByHand, writeTree } from "./real-core.ts";

let core: GantryCore;
let dir: string;
let scope: ScopeFn;

beforeAll(() => {
  core = realCore();
  scope = (files) => core.scope(files);
  const { files, blobs } = kbProject();
  files["kb/rulings/tabs.md"] += "\n[Guide](../../external/guide.md), [Missing](../../external/missing.md).\n";
  dir = writeTree({ ...files, ...blobs, "external/guide.md": "A guide." });
});

afterAll(() => {
  core.close();
  rmSync(dir, { recursive: true, force: true });
});

function drop(): DataTransferItemList {
  const entry = nodeDropEntry(dir, "kb-project");
  return Object.assign([{ kind: "file", webkitGetAsEntry: () => entry }], { length: 1 }) as unknown as DataTransferItemList;
}

const hosts: [string, () => Promise<Host>][] = [
  ["fsaccess", () => openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(new NodeDir(dir, "kb-project")) })],
  ["readonly (dropped)", () => fromDrop(drop(), { scope })],
  [
    "memory",
    () => {
      const tree = readTree(dir);
      const text = new Map([...tree].filter(([p]) => !p.endsWith(".png")));
      const files: Files = Object.fromEntries([...text].map(([p, b]) => [p, new TextDecoder().decode(b)]));
      const blobs = new Map([...tree].filter(([p]) => p.endsWith(".png")));
      return Promise.resolve(createMemoryHost(files, { name: "kb-project", scope, blobs }));
    },
  ],
];

describe.each(hosts)("the %s host on a content: kb project", (_, make) => {
  it("readAll holds the manifest and the heads, and equals core.scope done by hand", async () => {
    const host = await make();
    const files = await host.readAll();
    expect(files).toEqual(await scopedByHand(core, readTree(dir)));
    expect(Object.keys(files)).toContain("kb/evidence/manifest.yaml");
    expect(Object.keys(files)).toContain("kb/rulings/tabs.md");
    // The heads: the pulled image cut to HEAD_BYTES, the pointer whole.
    const pulled = blobPath(PULLED_SHA);
    expect(files[blobPath(POINTER_SHA)]).toMatch(/^version https:\/\/git-lfs/);
    expect(files[pulled]).toHaveLength(HEAD_BYTES);
    expect([...(host.partial?.() ?? [])].sort()).toEqual([pulled, blobPath(POINTER_SHA)].sort());
    expect(Object.keys(files)).not.toContain(blobPath(MISSING_SHA));
    // Nothing outside the project's scope: the empty blobs folder's .gitkeep is not a frame.
    expect(Object.keys(files)).not.toContain("kb/evidence/blobs/.gitkeep");
  });

  it("checks a link to an unread file and reports a missing target", async () => {
    const host = await make();
    const files = await host.readAll();
    expect(Object.hasOwn(files, "external/guide.md")).toBe(false);
    expect(host.paths).toContain("external/guide.md");
    const lint = await core.lint(files, { paths: host.paths ?? [] });
    const unresolved = lint.diagnostics.filter((d) => d.rule === "link-unresolved");
    expect(unresolved.map((d) => d.path)).toEqual(["../../external/missing.md"]);
  });

  it("the model sees every frame in its state, and lint names the one not pulled", async () => {
    const files = await (await make()).readAll();
    const model = await core.model(files);
    expect(model.config.content).toBe("kb");
    expect(model.frames.map((f) => [f.id, f.state])).toEqual([
      ["f-missing", "missing"],
      ["f-pointer", "pointer"],
      ["f-pulled", "pulled"],
    ]);
    const lint = await core.lint(files);
    expect(lint.diagnostics.filter((d) => d.rule.startsWith("evidence-")).map((d) => d.rule).sort()).toEqual([
      "evidence-blob-missing",
      "evidence-not-pulled",
      "evidence-unreferenced",
      "evidence-unreferenced",
      "evidence-unreferenced",
    ]);
  });
});

it("refreshes link lint on a file-system check without reopening the project or reading the target", async () => {
  const target = "external/missing.md";
  const path = join(dir, target);
  const host = await openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(new NodeDir(dir, "kb-project")) });
  const readAll = vi.spyOn(host, "readAll");
  const stat = vi.spyOn(host, "stat");
  const state = createState(core);
  const unresolved = () => state.lint.value?.diagnostics.filter((d) => d.rule === "link-unresolved").map((d) => d.path);
  try {
    await state.open(host);
    // The first lint runs in the background; under a loaded runner the
    // real core can take longer than waitFor's default second.
    await vi.waitFor(() => expect(unresolved()).toEqual([`../../${target}`]), { timeout: 15_000 });
    writeFileSync(path, "just a target");
    expect(await state.checkDisk()).toBe(false);
    expect(unresolved()).toEqual([]);
    rmSync(path);
    expect(await state.checkDisk()).toBe(false);
    expect(unresolved()).toEqual([`../../${target}`]);
    expect(readAll).toHaveBeenCalledTimes(1);
    expect(stat).not.toHaveBeenCalledWith(target);
    expect(Object.hasOwn(state.files.value, target)).toBe(false);
  } finally {
    state.close();
    rmSync(path, { force: true });
  }
});

it("rescopes a folder when a ruling appears or a listed evidence head disappears", async () => {
  const { files, blobs } = kbProject();
  const folder = writeTree({ ...files, ...blobs });
  const host = await openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(new NodeDir(folder, "kb-project")) });
  const state = createState(core);
  const pulled = blobPath(PULLED_SHA);
  const stat = vi.spyOn(host, "stat");
  try {
    await state.open(host);
    expect(state.model.value?.rulings.map((r) => r.id)).toEqual(["safe-area", "tabs"]);
    writeFileSync(join(folder, "kb/rulings/sidebar.md"), (files["kb/rulings/tabs.md"] ?? "").replace("id: tabs", "id: sidebar"));
    expect(await state.checkDisk()).toBe(true);
    expect(state.model.value?.rulings.map((r) => r.id)).toEqual(["safe-area", "sidebar", "tabs"]);

    // The listing sees the removal first: the head is not stat'd for it.
    stat.mockClear();
    rmSync(join(folder, pulled));
    expect(await state.checkDisk()).toBe(true);
    expect(state.model.value?.frames.find((frame) => frame.id === "f-pulled")?.state).toBe("missing");
    expect(state.files.value).not.toHaveProperty(pulled);
    expect(stat).not.toHaveBeenCalledWith(pulled);
    expect(state.reads.value).toBe(3);
  } finally {
    state.close();
    rmSync(folder, { recursive: true, force: true });
  }
});

it("refreshes an evidence head that Git LFS replaced at the same path, reading only that head", async () => {
  const { files, blobs } = kbProject();
  const folder = writeTree({ ...files, ...blobs });
  const host = await openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(new NodeDir(folder, "kb-project")) });
  const state = createState(core);
  const pointer = blobPath(POINTER_SHA);
  const frameState = (id: string) => state.model.value?.frames.find((frame) => frame.id === id)?.state;
  try {
    await state.open(host);
    expect(frameState("f-pointer")).toBe("pointer");
    const readHead = vi.spyOn(host, "readHead");
    const readAll = vi.spyOn(host, "readAll");

    // An unchanged head is not read again.
    expect(await state.checkDisk()).toBe(false);
    expect(readHead).not.toHaveBeenCalled();

    // git lfs pull: the image replaces its pointer under the same name.
    const png = blobs[blobPath(PULLED_SHA)];
    if (!png) throw new Error("fixture has no PNG");
    writeFileSync(join(folder, pointer), png);
    expect(await state.checkDisk()).toBe(false);
    expect(frameState("f-pointer")).toBe("pulled");
    expect(frameState("f-pulled")).toBe("pulled");
    expect(readHead.mock.calls).toEqual([[pointer, HEAD_BYTES]]);
    expect(readAll).not.toHaveBeenCalled();
    expect(state.reads.value).toBe(1);
    expect(state.notices.value).toBeNull();

    // And back: the pointer replaces the image (git lfs checkout of an older commit).
    writeFileSync(join(folder, pointer), files[pointer] ?? "");
    expect(await state.checkDisk()).toBe(false);
    expect(frameState("f-pointer")).toBe("pointer");
    expect(state.reads.value).toBe(1);

    // A pulled image whose bytes change past its head (the same first
    // bytes) stays pulled, but its URL is forgotten and its revision moves,
    // so a frame on screen asks for the new bytes.
    const pulled = blobPath(PULLED_SHA);
    const before = await state.blobURL(pulled);
    writeFileSync(join(folder, pulled), Buffer.concat([png, Buffer.from("more bytes past the head")]));
    expect(await state.checkDisk()).toBe(false);
    expect(frameState("f-pulled")).toBe("pulled");
    expect(state.blobRevs.value[pulled]).toBe(1);
    const after = await state.blobURL(pulled);
    expect(after).not.toBeNull();
    expect(after).not.toBe(before);
    expect(state.reads.value).toBe(1);

    // A file no frame references is never read, however it changes.
    readHead.mockClear();
    writeFileSync(join(folder, "kb/evidence/blobs/cc/unreferenced.png"), png);
    await state.checkDisk();
    expect(readHead).not.toHaveBeenCalled();
  } finally {
    state.close();
    rmSync(folder, { recursive: true, force: true });
  }
});
