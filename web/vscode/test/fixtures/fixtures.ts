// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The integration tests' workspaces, built from the repository's examples/
// into a temporary folder for each run, so they never drift from the
// examples and a test's edits never touch the repository.

import { cpSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

/** The ruling the tests edit, and the line (0-based) of the cell they blank. */
export const RULING = "docs/design/rulings/mobile-tab-bar.md";
export const IOS_CELL_LINE = 9;

/** The ios cell of RULING blanked, so lint finds ruling-cell-blank on IOS_CELL_LINE. */
export function blankCell(text: string): string {
  const lines = text.split("\n");
  const line = lines[IOS_CELL_LINE] ?? "";
  if (!line.startsWith("  ios: ")) throw new Error(`line ${IOS_CELL_LINE} of ${RULING} is not the ios cell: ${line}`);
  lines[IOS_CELL_LINE] = '  ios: ""';
  return lines.join("\n");
}

export interface Fixtures {
  /** One folder: a clean copy of examples/reference-slice. */
  single: string;
  /**
   * A .code-workspace of two roots: one/ is examples/minimal, two/ holds
   * examples/reference-slice in app/ (a project in a subfolder), with its
   * ruling's cell blanked on disk, and loose/, under no project, holding a
   * copy of that broken ruling.
   */
  multiroot: string;
}

/** buildFixtures copies the examples under out and returns the paths to open. */
export function buildFixtures(examples: string, out: string): Fixtures {
  const single = join(out, "single");
  cpSync(join(examples, "reference-slice"), single, { recursive: true });

  const multi = join(out, "multi");
  cpSync(join(examples, "minimal"), join(multi, "one"), { recursive: true });
  const app = join(multi, "two", "app");
  cpSync(join(examples, "reference-slice"), app, { recursive: true });
  const broken = blankCell(readFileSync(join(app, RULING), "utf8"));
  writeFileSync(join(app, RULING), broken);
  mkdirSync(join(multi, "two", "loose"), { recursive: true });
  writeFileSync(join(multi, "two", "loose", "mobile-tab-bar.md"), broken);
  const multiroot = join(multi, "multi.code-workspace");
  writeFileSync(multiroot, JSON.stringify({ folders: [{ path: "one" }, { path: "two" }] }, null, 2));
  return { single, multiroot };
}
