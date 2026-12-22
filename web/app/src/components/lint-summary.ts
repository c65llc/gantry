// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The project's lint result in words: the toolbar's problems indicator and
// the VS Code panel's header say it.

import type { LintResult } from "@c65llc/gantry-core";

/** count is "1 error" or "3 warnings". */
function count(n: number, one: string): string {
  return `${n} ${one}${n === 1 ? "" : "s"}`;
}

export interface LintSummary {
  /** "0 errors · 2 warnings". */
  text: string;
  /** What a screen reader hears: "Lint: 0 errors, 2 warnings", and "3 in all" where there are both, so it holds the number shown. */
  label: string;
  /** error, warn, ok or busy. */
  tone: string;
  /** The number the toolbar shows beside its glyph: every error and warning, as the list it opens has them. */
  shown: number;
}

export function lintSummary(lint: LintResult | null): LintSummary {
  if (!lint) return { text: "Linting…", label: "Linting the project", tone: "busy", shown: 0 };
  const errors = count(lint.errors, "error");
  const warnings = count(lint.warnings, "warning");
  const tone = lint.errors > 0 ? "error" : lint.warnings > 0 ? "warn" : "ok";
  const shown = lint.errors + lint.warnings;
  const inAll = lint.errors > 0 && lint.warnings > 0 ? `${shown} in all` : "";
  const skipped = lint.tally.filter((check) => check.rung === "history" && check.skipped === "no --base").length;
  const pending = skipped ? `${count(skipped, "git check")} skipped` : "";
  return {
    text: [errors, warnings, pending].filter(Boolean).join(" · "),
    label: `Lint: ${[errors, warnings, inAll, pending].filter(Boolean).join(", ")}`,
    tone,
    shown,
  };
}
