// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import "github.com/c65llc/gantry/internal/diag"

// skipGates is why the gates rules do not run under lint.
const skipGates = "run by gantry sweep"

// gatesRules are the gates rung's rules. Lint runs no commands, so they are
// registered only so that `gantry rules` lists them and the tally names them;
// `gantry sweep` runs the gates and reports them.
var gatesRules = []Rule{
	{
		ID: "gate-empty-scan", Rung: diag.RungGates, Correctness: true, Default: diag.Error, Skip: skipGates,
		Summary: "A gate, or one of its checks, scanned no items, or sweep ran with no gates configured: a clean result that read nothing proves nothing.",
	},
	{
		ID: "gate-failed", Rung: diag.RungGates, Correctness: true, Default: diag.Error, Skip: skipGates,
		Summary: "A gate reported a finding, or could not be believed: it timed out, printed no JSON report, exited non-zero without a finding, exempted without a reason, or reported other checks than gantry.yaml declares.",
	},
	{
		ID: "gate-selftest-missing", Rung: diag.RungGates, Correctness: true, Default: diag.Error, Skip: skipGates,
		Summary: "A gate reported no selftest, a failed one, or one that flagged nothing: it cannot prove it still detects what it checks for.",
	},
}
