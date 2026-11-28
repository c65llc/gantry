// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The parts of Add evidence and the edit commands that need no editor:
// the CLI's arguments, the root check, and the preview's findings in words.

import { describe, expect, it } from "vitest";

import type { Diagnostic } from "@c65llc/gantry-core";

import { describe as describeFindings } from "../../src/commands.ts";
import { evidenceArgs, insideRoot } from "../../src/evidence.ts";

describe("evidenceArgs", () => {
  it("is evidence add, the file, then the platform and appearance, and the pass when there is one", () => {
    expect(evidenceArgs("shots/a.png", { platform: "ios", appearance: "light", pass: "" })).toEqual([
      "evidence", "add", "shots/a.png", "--platform", "ios", "--appearance", "light",
    ]);
    expect(evidenceArgs("a b.png", { platform: "web", appearance: "dark", pass: "037" })).toEqual([
      "evidence", "add", "a b.png", "--platform", "web", "--appearance", "dark", "--pass", "037",
    ]);
  });

  it("writes a file named like a flag as ./name, so the CLI reads it as a file", () => {
    expect(evidenceArgs("--help.png", { platform: "ios", appearance: "light", pass: "" })[2]).toBe("./--help.png");
  });

  it("keeps shell specials as they are: there is no shell to read them", () => {
    expect(evidenceArgs("$(rm -rf x);`y`.png", { platform: "ios", appearance: "light", pass: "" })[2]).toBe("$(rm -rf x);`y`.png");
  });
});

describe("insideRoot", () => {
  it("takes a path under the root and refuses one that leaves it or names nothing", () => {
    expect(insideRoot("shots/a.png")).toBe(true);
    expect(insideRoot("a.png")).toBe(true);
    for (const bad of ["", "../a.png", "shots/../../a.png", "./a.png", "shots//a.png", "shots/"]) expect(insideRoot(bad), bad).toBe(false);
  });
});

describe("describe", () => {
  it("says lint finds nothing, or lists each finding with its file and line", () => {
    expect(describeFindings([])).toBe("Lint finds nothing in the changed files.");
    const d: Diagnostic = { severity: "warn", rule: "defect-frame-missing", message: "no blob", file: "docs/D-1.md", path: "", docs: "", line: 3 };
    expect(describeFindings([d, { ...d, line: 0 }])).toBe(
      "Lint in the changed files:\nwarn defect-frame-missing: no blob (docs/D-1.md:3)\nwarn defect-frame-missing: no blob (docs/D-1.md)",
    );
  });
});
