// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
)

// noDefects is examples/minimal without its one defect, so new IDs start at 1.
func noDefects(t *testing.T) Files {
	t.Helper()
	f := minimalFiles(t)
	delete(f, "docs/design/defects/D-0001.md")
	return f
}

func minimalFiles(t *testing.T) Files {
	t.Helper()
	return maps.Clone(readTree(t, filepath.Join("..", "examples", "minimal")))
}

func TestEditNewDefectThenClose(t *testing.T) {
	res, err := Edit(noDefects(t), []EditOp{
		{Op: "new-defect", Title: "Bar clips", Class: "unseen", Severity: "polish", Platforms: []string{"ios"}, Rulings: []string{"safe-area"}},
		{Op: "close", Defect: "D-0001", Owes: []string{"assertion:ui-test:ios:T.a"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"D-0001"}, res.Created)
	require.Len(t, res.Files, 1)
	for name, data := range res.Files {
		assert.Equal(t, "docs/design/defects/D-0001.md", name)
		assert.Contains(t, data, "status: closed")
	}
	assert.NotNil(t, res.Diagnostics)
}

func TestEditAtomicOnError(t *testing.T) {
	res, err := Edit(minimalFiles(t), []EditOp{
		{Op: "new-ruling", ID: "scroll", Noun: "Scroll"},
		{Op: "close", Defect: "D-9999"},
	})
	require.ErrorIs(t, err, ErrUnknownRecord)
	assert.Contains(t, err.Error(), "op 1 (close)")
	assert.Equal(t, EditResult{}, res)
}

func TestEditUnknownOp(t *testing.T) {
	_, err := Edit(minimalFiles(t), []EditOp{{Op: "explode"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "op 0 (explode)")
}

func TestEditUnknownRuling(t *testing.T) {
	_, err := Edit(minimalFiles(t), []EditOp{{Op: "amend", Ruling: "nope", Summary: "s", Replaces: "none"}})
	require.ErrorIs(t, err, ErrUnknownRecord)
}

func TestEditBadGrammar(t *testing.T) {
	f := minimalFiles(t)
	for name, op := range map[string]EditOp{
		"replaces":  {Op: "amend", Ruling: "safe-area", Summary: "s", Date: "2026-11-27", Replaces: "bogus"},
		"assertion": {Op: "amend", Ruling: "safe-area", Summary: "s", Date: "2026-11-27", Replaces: "none", Assertions: []string{"bogus"}},
		"change":    {Op: "amend", Ruling: "safe-area", Summary: "s", Date: "2026-11-27", Replaces: "none", Change: "bogus"},
		"owe":       {Op: "close", Defect: "D-0001", Owes: []string{"bogus"}},
		"ruling":    {Op: "new-ruling", ID: "tabs"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Edit(f, []EditOp{op})
			require.Error(t, err)
		})
	}
}

func TestEditNewPassAndLoadErrors(t *testing.T) {
	res, err := Edit(minimalFiles(t), []EditOp{{Op: "new-pass", Slug: "first", Title: "First", Date: "2026-11-27"}})
	require.NoError(t, err)
	require.Len(t, res.Created, 1)
	assert.Len(t, res.Files, 1)

	_, err = Edit(Files{"gantry.yaml": ": : not yaml ["}, []EditOp{{Op: "new-pass"}})
	require.ErrorIs(t, err, ErrNotLoaded)
	_, err = Edit(Files{"a\\b": ""}, nil)
	require.ErrorIs(t, err, ErrInvalidPath)
	_, err = Edit(Files{"README.md": ""}, nil)
	require.ErrorIs(t, err, ErrNoProject)
}

func TestEditMatchesCLI(t *testing.T) {
	f := minimalFiles(t)
	date := time.Now().Format("2006-01-02")
	dir := writeTree(t, f)
	gantry(t, "--dir", dir, "amend", "safe-area", "--summary", "Tighten", "--replaces", "none",
		"--change", "none", "--by", "reviewer", "--pass", "001",
		"--assertion", "ui-test:ios:TabsUITests.testBarClearsTheHomeIndicator")
	want := readTree(t, dir)

	res, err := Edit(f, []EditOp{{
		Op: "amend", Ruling: "safe-area", Summary: "Tighten", Replaces: "none", Change: "none",
		By: "reviewer", Pass: "001", Date: date,
		Assertions: []string{"ui-test:ios:TabsUITests.testBarClearsTheHomeIndicator"},
	}})
	require.NoError(t, err)
	name := "docs/design/rulings/safe-area.md"
	require.Contains(t, res.Files, name)
	assert.Equal(t, want[name], res.Files[name])
}

func TestEditAmendEvidence(t *testing.T) {
	f := minimalFiles(t)
	f["docs/design/evidence/manifest.yaml"] = "frames:\n  - id: f1\n    sha256: \"" + strings.Repeat("0", 64) + "\"\n    bytes: 1\n    mime: image/png\n"
	op := EditOp{Op: "amend", Ruling: "safe-area", Summary: "s", Replaces: "none", Date: "2026-11-27", Evidence: []string{"f1"}}
	res, err := Edit(f, []EditOp{op})
	require.NoError(t, err)
	assert.Contains(t, res.Files["docs/design/rulings/safe-area.md"], "evidence:")
	assert.Contains(t, res.Files["docs/design/rulings/safe-area.md"], "f1")

	op.Evidence = []string{"f1", "nope"}
	_, err = Edit(f, []EditOp{op})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `op 0 (amend): unknown evidence frame "nope"`)
}

func TestEditReportsTouchedFindings(t *testing.T) {
	f := noDefects(t)
	res, err := Edit(f, []EditOp{
		{Op: "new-defect", Title: "Bar clips", Class: "unseen", Severity: "polish", Platforms: []string{"ios"}, Rulings: []string{"safe-area"}},
		{Op: "close", Defect: "D-0001", Owes: []string{"primer:ios:pin-to-safe-area"}},
	})
	require.NoError(t, err)
	rules := []string{}
	for _, d := range res.Diagnostics {
		assert.Contains(t, res.Files, d.File)
		rules = append(rules, d.Rule)
	}
	assert.Contains(t, rules, "defect-closed-owing")
}

// withContent is examples/minimal with its content directory moved to dir.
func withContent(t *testing.T, dir string) Files {
	t.Helper()
	f := noDefects(t)
	f["gantry.yaml"] = strings.Replace(f["gantry.yaml"], "content: docs/design", "content: "+dir, 1)
	return f
}

func TestEditRefusesPathsOutsideTheProject(t *testing.T) {
	ops := map[string]EditOp{
		"new-ruling": {Op: "new-ruling", ID: "scroll", Noun: "Scroll"},
		"new-defect": {Op: "new-defect", Title: "Bar clips", Class: "unseen", Severity: "polish", Platforms: []string{"ios"}},
		"new-pass":   {Op: "new-pass", Slug: "first", Title: "First", Date: "2026-11-27"},
	}
	for _, dir := range []string{"../out", "/abs", "a/../../x"} {
		for name, op := range ops {
			t.Run(dir+"/"+name, func(t *testing.T) {
				res, err := Edit(withContent(t, dir), []EditOp{op})
				require.ErrorIs(t, err, ErrInvalidPath)
				assert.Contains(t, err.Error(), "op 0 ("+name+")")
				assert.Equal(t, EditResult{}, res)
			})
		}
	}
}

func TestEditRequiresADate(t *testing.T) {
	amend := EditOp{Op: "amend", Ruling: "safe-area", Summary: "s", Replaces: "none"}
	pass := EditOp{Op: "new-pass", Slug: "first", Title: "First"}
	for _, tc := range []struct {
		op   EditOp
		date string
		want string
	}{
		{amend, "", "op 0 (amend): date is required"},
		{pass, "", "op 0 (new-pass): date is required"},
		{amend, "27/11/2026", "op 0 (amend): date must be YYYY-MM-DD"},
		{pass, "2026-11-27T10:00:00Z", "op 0 (new-pass): date must be YYYY-MM-DD"},
	} {
		t.Run(tc.op.Op+"/"+tc.date, func(t *testing.T) {
			op := tc.op
			op.Date = tc.date
			res, err := Edit(minimalFiles(t), []EditOp{op})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Equal(t, EditResult{}, res)
		})
	}
}
