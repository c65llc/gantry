// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import "github.com/c65llc/gantry/internal/diag"

// skipEvidence is why the evidence rules do not run yet.
const skipEvidence = "evidence rules land in plan 3"

// evidenceRules are the evidence rung's rules. They are registered so that
// `gantry rules` lists them and the tally names them, but do not run yet.
var evidenceRules = []Rule{
	{
		ID: "evidence-blob-missing", Rung: diag.RungEvidence, Correctness: true, Default: diag.Error, Skip: skipEvidence,
		Summary: "A manifest entry has no file, real or LFS pointer, at its blob path.",
	},
	{
		ID: "evidence-hash-mismatch", Rung: diag.RungEvidence, Correctness: true, Default: diag.Error, Skip: skipEvidence,
		Summary: "An LFS pointer's oid, or a pulled file's SHA-256, differs from the manifest.",
	},
	{
		ID: "evidence-not-lfs", Rung: diag.RungEvidence, Correctness: true, Default: diag.Error, Skip: skipEvidence,
		Summary: "An evidence blob is committed as a regular git object, not through Git LFS.",
	},
	{
		ID: "evidence-unreferenced", Rung: diag.RungEvidence, Default: diag.Warn, Skip: skipEvidence,
		Summary: "A frame in the manifest is cited by no ruling, defect or pass.",
	},
}
