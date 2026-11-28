// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// readBlob, through which the app shows an evidence image: every host
// gives a file's bytes back unchanged (a PNG is not text), and null for a
// file the folder does not hold.

import { rmSync } from "node:fs";

import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { memoryRecentStore, openFolder } from "../../src/host/fsaccess.ts";
import type { Host, ScopeFn } from "../../src/host/host.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { fromDirectoryInput, fromDrop } from "../../src/host/readonly.ts";
import { folder } from "./fake-fs.ts";
import { NodeDir, nodeDropEntry } from "./node-dir.ts";
import { png, writeTree } from "./real-core.ts";

const IMAGE = "docs/design/evidence/blobs/ab/ab12.png";
const bytes = png();
const files = { "gantry.yaml": "version: 1\n", "docs/design/rulings/a.md": "# A\n" };

// No host reads a blob through scope here; readAll is not called.
const scope: ScopeFn = () => Promise.resolve({ content: "docs/design", read: [], heads: [] });

let dir: string;
beforeAll(() => {
  dir = writeTree({ ...files, [IMAGE]: bytes });
});
afterAll(() => rmSync(dir, { recursive: true, force: true }));

function picked(): File[] {
  return [...Object.entries(files), [IMAGE, bytes] as const].map(([path, data]) => {
    const file = new File([data as BlobPart], path.split("/").pop() as string);
    Object.defineProperty(file, "webkitRelativePath", { value: `p/${path}` });
    return file;
  });
}

const hosts: [string, () => Promise<Host>][] = [
  ["memory", () => Promise.resolve(createMemoryHost(files, { name: "p", blobs: new Map([[IMAGE, bytes]]) }))],
  [
    "fsaccess (fake folder)",
    () =>
      openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(folder("p", { ...files, [IMAGE]: bytes })) }),
  ],
  ["fsaccess (folder on disk)", () => openFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(new NodeDir(dir, "p")) })],
  ["readonly (picked)", () => fromDirectoryInput(picked(), { scope })],
  [
    "readonly (dropped)",
    () => {
      const entry = nodeDropEntry(dir, "p");
      return fromDrop(Object.assign([{ kind: "file", webkitGetAsEntry: () => entry }], { length: 1 }) as unknown as DataTransferItemList, {
        scope,
      });
    },
  ],
];

describe.each(hosts)("the %s host", (_, make) => {
  it("readBlob gives the bytes back", async () => {
    const blob = await (await make()).readBlob(IMAGE);
    expect(blob).not.toBeNull();
    expect(new Uint8Array(await (blob as Blob).arrayBuffer())).toEqual(bytes);
  });

  it("readBlob returns null for a missing file", async () => {
    const host = await make();
    expect(await host.readBlob("docs/design/evidence/blobs/ab/gone.png")).toBeNull();
    expect(await host.readBlob("nowhere/at/all.png")).toBeNull();
  });

  it("readHead gives the first bytes only", async () => {
    const head = await (await make()).readHead(IMAGE, 4);
    expect(head).toBe(new TextDecoder().decode(bytes.slice(0, 4)));
  });
});
