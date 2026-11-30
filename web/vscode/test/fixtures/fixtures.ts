// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The integration tests' workspaces, built from the repository's examples/
// into a temporary folder for each run, so they never drift from the
// examples and a test's edits never touch the repository.

import { cpSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";

import { blobPath, png, sha256 } from "../../../app/e2e/fixtures/png.ts";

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

/** The noun of the ruling the refs workspace plants: a Markdown link to a command, and a tag. */
export const HOSTILE_NOUN = "[x](command:workbench.action.closeWindow) <b>bold</b>";

/** A source file, in a language the extension does not know, citing records in comments. */
export const TS_FILE = "src/tab-bar.test.ts";
export const TS_TEXT = [
  "// Holds @ruling:mobile-tab-bar, fixing D-042 in pass @pass:037.",
  "// Fragment: @ruling:hostile#details. Hostile: @ruling:hostile.",
  "// Dangling: @ruling:no-such-ruling and D-999.",
  "// Completes after @ruling:",
  "// and @defect:",
  "// and D-",
  "// and plain words, no refs.",
  "",
].join("\n");

/** A Swift file under tests/ios, so its platform is ios; no Swift extension is installed. */
export const SWIFT_FILE = "tests/ios/CardTests.swift";
export const SWIFT_TEXT = [
  "import XCTest",
  "",
  "final class CardTests: XCTestCase {",
  "    // Holds @ruling:mobile-tab-bar on this platform.",
  "    func testCard() throws {}",
  "}",
  "",
].join("\n");

/** The ruling the refs workspace adds: a hostile noun, and a heading to go to. */
export const HOSTILE_RULING = "docs/design/rulings/hostile.md";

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
  /** A copy of examples/reference-slice, plus TS_FILE, SWIFT_FILE and a ruling with a hostile noun, HOSTILE_RULING. */
  refs: string;
  /**
   * The project web/app/test/fixtures/defect-new-golden.json files its
   * defect in: examples/reference-slice plus the golden's manifest.
   */
  edits: string;
  /** A copy of examples/reference-slice, plus an image to add as evidence, SHOT. */
  evidence: string;
  /**
   * A copy of examples/reference-slice whose ruling the panel suite
   * amends, with one frame of it in pass 037: PANEL_FRAME, a real PNG.
   */
  panel: string;
}

/** The image the evidence workspace holds, project-relative. */
export const SHOT = "shots/tab-bar.png";

/** The frame the panel workspace adds to pass 037, of mobile-tab-bar on ios. */
export const PANEL_FRAME = "f-bar";

/** The Go-generated golden of a new defect, which the app's form and the extension's command must both write. */
export interface NewDefectGolden {
  manifest: Record<string, string>;
  op: Record<string, unknown>;
  file: string;
  want: string;
}

/** goldenPath is where the new-defect golden is, from the repository's examples/. */
export function goldenPath(examples: string): string {
  return join(examples, "..", "web", "app", "test", "fixtures", "defect-new-golden.json");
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

  const refs = join(out, "refs");
  cpSync(join(examples, "reference-slice"), refs, { recursive: true });
  const ruling = readFileSync(join(refs, RULING), "utf8")
    .replace("id: mobile-tab-bar", "id: hostile")
    .replace("noun: Mobile tab bar", `noun: ${JSON.stringify(HOSTILE_NOUN)}`)
    .trimEnd();
  writeFileSync(join(refs, HOSTILE_RULING), `${ruling}\n\n## Details\n\nThe heading a fragment goes to.\n`);
  for (const [file, text] of [
    [TS_FILE, TS_TEXT],
    [SWIFT_FILE, SWIFT_TEXT],
  ] as const) {
    mkdirSync(join(refs, file, ".."), { recursive: true });
    writeFileSync(join(refs, file), text);
  }
  const edits = join(out, "edits");
  cpSync(join(examples, "reference-slice"), edits, { recursive: true });
  const golden = JSON.parse(readFileSync(goldenPath(examples), "utf8")) as NewDefectGolden;
  for (const [file, text] of Object.entries(golden.manifest)) {
    const destination = join(edits, file);
    mkdirSync(dirname(destination), { recursive: true });
    writeFileSync(destination, text);
  }

  const evidence = join(out, "evidence");
  cpSync(join(examples, "reference-slice"), evidence, { recursive: true });
  mkdirSync(join(evidence, SHOT, ".."), { recursive: true });
  // A PNG's signature is enough: the tests stand in for the CLI that would read it.
  writeFileSync(join(evidence, SHOT), Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]));

  const panel = join(out, "panel");
  cpSync(join(examples, "reference-slice"), panel, { recursive: true });
  const image = png(4, 3);
  const oid = sha256(image);
  const blob = join(panel, blobPath(oid));
  mkdirSync(dirname(blob), { recursive: true });
  writeFileSync(
    join(panel, "docs/design/evidence/manifest.yaml"),
    `frames:\n  - id: ${PANEL_FRAME}\n    sha256: "${oid}"\n    bytes: ${image.length}\n    mime: image/png\n` +
      `    platform: ios\n    device: iPhone SE\n    appearance: light\n    pass: "037"\n    width: 4\n    height: 3\n`,
  );
  writeFileSync(blob, image);

  return { single, multiroot, refs, edits, evidence, panel };
}
