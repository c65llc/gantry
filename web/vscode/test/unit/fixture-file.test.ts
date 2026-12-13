// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { closeSync, mkdirSync, mkdtempSync, openSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, expect, it } from "vitest";
import { writeFixtureFile } from "../fixtures/fixture-file.ts";

const directories: string[] = [];
afterEach(() => { for (const directory of directories.splice(0)) rmSync(directory, { recursive: true, force: true }); });

it("keeps an in-flight native reader's bytes stable while replacing the fixture with shorter content", () => {
  const root = mkdtempSync(join(tmpdir(), "gantry-fixture-test-")); directories.push(root);
  const file = join(root, "ruling.md");
  const previous = "Amended answer Café 🐟\n".repeat(100);
  writeFileSync(file, previous);
  const reader = openSync(file, "r");
  try {
    writeFixtureFile(file, "Original answer\n");
    expect(readFileSync(reader, "utf8")).toBe(previous);
    expect(readFileSync(file, "utf8")).toBe("Original answer\n");
    expect(readdirSync(root)).toEqual(["ruling.md"]);
  } finally { closeSync(reader); }
});

it("preserves the filesystem cause and cleans staging files when replacement is refused", () => {
  const root = mkdtempSync(join(tmpdir(), "gantry-fixture-test-")); directories.push(root);
  const directory = join(root, "ruling"); mkdirSync(directory);
  writeFileSync(join(directory, "sentinel"), "Keep this fixture");
  let cause: unknown;
  try { writeFixtureFile(directory, "Replacement"); } catch (error) { cause = error; }
  expect(cause).toBeInstanceOf(Error);
  expect((cause as NodeJS.ErrnoException).code).toMatch(/EISDIR|ENOTEMPTY|EPERM|EACCES/);
  expect(readFileSync(join(directory, "sentinel"), "utf8")).toBe("Keep this fixture");
  expect(readdirSync(root)).toEqual(["ruling"]);
});
