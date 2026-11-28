// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// examples/reference-slice read from disk, as the app bundles it for
// "Try the example".

import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

import type { Files } from "../helpers.ts";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "../../../../examples/reference-slice");

/** RULING is the ruling the specs change, outside the app and through it. */
export const RULING = "docs/design/rulings/naming-labels.md";

export function referenceSlice(): Files {
  const files: Files = {};
  for (const entry of readdirSync(ROOT, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const abs = join(entry.parentPath, entry.name);
    files[relative(ROOT, abs).split(sep).join("/")] = readFileSync(abs, "utf8");
  }
  return files;
}
