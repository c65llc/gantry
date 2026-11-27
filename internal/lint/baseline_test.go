// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// withBaseline is m plus a baseline file holding the findings.
func withBaseline(m project.MemFS, ds ...diag.Diagnostic) project.MemFS {
	m[baseline.File] = baseline.Encode(ds)
	return m
}

// brokenProject is a project with findings: a ruled ruling with a blank cell.
// It returns the project and its findings.
func brokenProject(t *testing.T) (project.MemFS, []diag.Diagnostic) {
	t.Helper()
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "  ios: i\n", "  ios: \"\"\n", 1))
	res := lintFS(t, m)
	require.NotEmpty(t, res.Diagnostics)
	return m, res.Diagnostics
}

func TestBaselineSuppressesAndCounts(t *testing.T) {
	m, found := brokenProject(t)
	p, ds := load(t, m)
	res := Run(p, ds, Options{Baseline: []baseline.Entry{{Rule: found[0].Rule, File: found[0].File, Path: found[0].Path, Message: found[0].Message}}})
	assert.Len(t, res.Diagnostics, len(found)-1)
	assert.Equal(t, len(found)-1, res.Errors+res.Warnings+res.Infos)
	r := row(t, res, found[0].Rule)
	assert.Equal(t, 1, r.Baselined)
	assert.Equal(t, len(only(res, found[0].Rule)), r.Findings, "findings counts only what is reported")
}

func TestBaselineLeavesANewFinding(t *testing.T) {
	m, found := brokenProject(t)
	p, ds := load(t, m)
	res := Run(p, ds, Options{Baseline: []baseline.Entry{{Rule: found[0].Rule, File: found[0].File, Path: found[0].Path, Message: "an old message"}}})
	assert.Len(t, res.Diagnostics, len(found))
	assert.Zero(t, row(t, res, found[0].Rule).Baselined)
}

func TestBaselineNeverSuppressesHistory(t *testing.T) {
	base := withDefects("D-1", "one")
	head := withDefects() // D-1 removed
	p, ds := load(t, head)
	b, _ := load(t, base)
	removed := Run(p, ds, Options{Base: b, BaseRequested: true})
	require.Len(t, only(removed, "defect-id-removed"), 1)
	d := only(removed, "defect-id-removed")[0]

	res := Run(p, ds, Options{Base: b, BaseRequested: true,
		Baseline: []baseline.Entry{{Rule: d.Rule, File: d.File, Path: d.Path, Message: d.Message}}})
	assert.Len(t, only(res, "defect-id-removed"), 1)
	assert.Zero(t, row(t, res, "defect-id-removed").Baselined)
}

func TestBaselineGrew(t *testing.T) {
	old := diag.Diagnostic{Rule: "ruling-cell-blank", File: "a.md", Path: "cells.ios", Message: "old"}
	added := diag.Diagnostic{Rule: "ref-unresolved", File: "b.md", Path: "refs[0]", Message: "new"}
	base := withBaseline(clean(), old)

	res := lintAgainst(t, withBaseline(clean(), old), base)
	assert.Empty(t, only(res, "baseline-grew"))
	assert.Equal(t, 1, row(t, res, "baseline-grew").Examined)

	res = lintAgainst(t, withBaseline(clean()), base)
	assert.Empty(t, only(res, "baseline-grew"), "an entry removed is the baseline shrinking")

	res = lintAgainst(t, withBaseline(clean(), old, added), base)
	got := only(res, "baseline-grew")
	require.Len(t, got, 1)
	assert.Equal(t, baseline.File, got[0].File)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, "entries[1]", got[0].Path)
	assert.Contains(t, got[0].Message, "ref-unresolved")
	assert.Contains(t, got[0].Message, "b.md")
	assert.Contains(t, got[0].Message, "new")
}

func TestBaselineGrewWithoutAFileAtEitherSide(t *testing.T) {
	res := lintAgainst(t, clean(), clean())
	assert.Empty(t, only(res, "baseline-grew"))
	assert.Zero(t, row(t, res, "baseline-grew").Examined)
}

func TestBaselineGrewIgnoresAnUnreadableFile(t *testing.T) {
	head := clean()
	head[baseline.File] = []byte("{")
	res := lintAgainst(t, head, clean())
	assert.Empty(t, only(res, "baseline-grew"))
	res = lintAgainst(t, clean(), head)
	assert.Empty(t, only(res, "baseline-grew"))
}

func TestBaselineGrewSkippedOnAFirstPR(t *testing.T) {
	head := withBaseline(clean(), diag.Diagnostic{Rule: "r", File: "a.md", Message: "m"})
	p, ds := load(t, head)
	b, _ := load(t, clean())
	res := Run(p, ds, Options{Base: b, BaseRequested: true, BaseEmpty: true})
	assert.Equal(t, "base has no gantry project", row(t, res, "baseline-grew").Skipped)
	assert.Empty(t, only(res, "baseline-grew"))
}
