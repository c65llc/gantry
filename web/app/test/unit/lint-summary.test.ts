// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";
import type { LintResult } from "@c65llc/gantry-core";

import { lintSummary } from "../../src/components/lint-summary.ts";

const lint = (errors: number, warnings: number) => ({ errors, warnings, diagnostics: [], tally: [] }) as unknown as LintResult;

describe("the lint summary", () => {
  it.each([
    [0, 0, 0, "ok", "Lint: 0 errors, 0 warnings"],
    [0, 3, 3, "warn", "Lint: 0 errors, 3 warnings"],
    [1, 0, 1, "error", "Lint: 1 error, 0 warnings"],
    [1, 5, 6, "error", "Lint: 1 error, 5 warnings, 6 in all"],
  ])("counts %i errors and %i warnings as %i, the length of the list it opens", (errors, warnings, shown, tone, label) => {
    expect(lintSummary(lint(errors, warnings))).toMatchObject({ shown, tone, label });
    // The name a screen reader hears holds the number on the button.
    expect(label).toContain(String(shown));
  });

  it("is busy until there is a result", () => {
    expect(lintSummary(null)).toMatchObject({ tone: "busy", shown: 0 });
  });
});
