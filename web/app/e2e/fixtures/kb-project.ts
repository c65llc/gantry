// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A project whose content directory is kb, not docs/design: examples/minimal
// with its docs/design moved to kb/, and an evidence manifest of three
// frames, one in each state: pulled (a PNG built here), pointer (a Git LFS
// pointer, not pulled) and missing (no blob at all). A host finds the
// manifest only after a first core.scope names kb, so this is the fixture
// for the two-step scope.

import { createHash } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

export type Files = Record<string, string>;

// A path, not a URL: under jsdom the global URL is jsdom's, which node:fs refuses.
const MINIMAL = join(dirname(fileURLToPath(import.meta.url)), "../../../../examples/minimal");

/** The first bytes of a PNG, then filler: longer than the 1024 bytes a host reads of a blob. */
export const PNG = (() => {
  const bytes = new Uint8Array(3000).fill(7);
  bytes.set([137, 80, 78, 71, 13, 10, 26, 10]);
  return bytes;
})();

const sha = (data: Uint8Array) => createHash("sha256").update(data).digest("hex");

export const PULLED_SHA = sha(PNG);
export const POINTER_SHA = "c".repeat(64);
export const MISSING_SHA = "d".repeat(64);

/** blobPath is where a frame's blob lives under kb (internal/evidence.BlobPath). */
export const blobPath = (oid: string) => `kb/evidence/blobs/${oid.slice(0, 2)}/${oid}.png`;

export const FRAMES = ["f-pulled", "f-pointer", "f-missing"] as const;

/** kbProject is the fixture: its text files, and its one binary blob. */
export function kbProject(): { files: Files; blobs: Record<string, Uint8Array> } {
  const files: Files = {};
  for (const entry of readdirSync(MINIMAL, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const rel = relative(MINIMAL, join(entry.parentPath, entry.name)).split(sep).join("/");
    const text = readFileSync(join(MINIMAL, rel), "utf8");
    files[rel.startsWith("docs/design/") ? `kb/${rel.slice("docs/design/".length)}` : rel] = text.replaceAll(
      "docs/design/",
      "kb/",
    );
  }
  files["gantry.yaml"] = (files["gantry.yaml"] ?? "").replace("content: docs/design", "content: kb");
  // In canonical form (sorted by ID), so the only findings are the evidence ones.
  const frame = (id: string, oid: string, bytes: number, platform: string, appearance: string) =>
    `  - id: ${id}\n    sha256: "${oid}"\n    bytes: ${bytes}\n    mime: image/png\n    platform: ${platform}\n    appearance: ${appearance}\n`;
  files["kb/evidence/manifest.yaml"] =
    "frames:\n" +
    frame("f-missing", MISSING_SHA, 3, "web", "light") +
    frame("f-pointer", POINTER_SHA, 99, "ios", "dark") +
    frame("f-pulled", PULLED_SHA, PNG.length, "ios", "light");
  files[blobPath(POINTER_SHA)] = `version https://git-lfs.github.com/spec/v1\noid sha256:${POINTER_SHA}\nsize 99\n`;
  return { files, blobs: { [blobPath(PULLED_SHA)]: PNG } };
}
