// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { mkdtempSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";

/**
 * Replaces a disposable fixture without truncating an in-flight reader's inode.
 * @param filePath The fixture pathname to replace.
 * @param contents Its complete replacement text.
 * @throws The filesystem error if staging or replacement fails.
 */
export function writeFixtureFile(filePath: string, contents: string): void {
  const staging = mkdtempSync(join(dirname(filePath), ".gantry-fixture-"));
  try {
    const replacement = join(staging, "replacement");
    writeFileSync(replacement, contents);
    renameSync(replacement, filePath);
  } finally {
    rmSync(staging, { recursive: true, force: true });
  }
}
