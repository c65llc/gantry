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

func TestBaselineKeepsSuppressingRewordedFinding(t *testing.T) {
	m, found := brokenProject(t)
	p, ds := load(t, m)
	res := Run(p, ds, Options{Baseline: []baseline.Entry{{Rule: found[0].Rule, File: found[0].File, Path: found[0].Path, Message: "an old message"}}})
	assert.Len(t, res.Diagnostics, len(found)-1)
	assert.Equal(t, 1, row(t, res, found[0].Rule).Baselined)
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

func TestBaselineGrewComparesStableSubjects(t *testing.T) {
	base := clean()
	base[baseline.File] = []byte(`{"version":1,"entries":[{"rule":"ref-unresolved","file":"a.md","path":"","message":"@ruling:old does not resolve: old explanation"}]}`)
	old := diag.Diagnostic{Rule: "ref-unresolved", File: "a.md", Subject: "@ruling:old", Message: "rewritten"}
	assert.Empty(t, only(lintAgainst(t, withBaseline(clean(), old), base), "baseline-grew"))

	added := old
	added.Subject = "@ruling:new"
	added.Message = "new unresolved citation"
	got := only(lintAgainst(t, withBaseline(clean(), old, added), base), "baseline-grew")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, added.Message)
}

func TestBaselineDistinguishesMissingPlatformCells(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(strings.Replace(cleanConfig, "  web: {}\n", "  web: {}\n  android: {}\n  macos: {}\n", 1))
	m[baseline.File] = []byte(`{"version":1,"entries":[{"rule":"ruling-cell-blank","file":"docs/design/rulings/tab-bar.md","path":"cells","message":"no cell for android; write the answer, or n/a: <reason>"}]}`)
	p, ds := load(t, m)
	entries, err := baseline.Load(m)
	require.NoError(t, err)
	res := Run(p, ds, Options{Baseline: entries})
	got := only(res, "ruling-cell-blank")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "macos")
	assert.Equal(t, "cells", got[0].Path)
	assert.Equal(t, 1, row(t, res, "ruling-cell-blank").Baselined)

	all := only(Run(p, ds, Options{}), "ruling-cell-blank")
	head := withBaseline(clean(), all...)
	growth := only(lintAgainst(t, head, m), "baseline-grew")
	require.Len(t, growth, 1)
	assert.Contains(t, growth[0].Message, "macos")
}

func TestBaselineGrewWithoutAFileAtEitherSide(t *testing.T) {
	res := lintAgainst(t, clean(), clean())
	assert.Empty(t, only(res, "baseline-grew"))
	assert.Zero(t, row(t, res, "baseline-grew").Examined)
}

func TestBaselineGrewUnreadableBaseBaseline(t *testing.T) {
	broken := clean()
	broken[baseline.File] = []byte("{")
	head := withBaseline(clean(), diag.Diagnostic{Rule: "r", File: "a.md", Message: "m"})

	res := lintAgainst(t, head, broken)
	got := only(res, "baseline-grew")
	require.Len(t, got, 1, "an unreadable base baseline is never a silent pass")
	assert.Equal(t, baseline.File, got[0].File)
	assert.Contains(t, got[0].Message, "the base baseline is unreadable")
	assert.Equal(t, diag.Error, got[0].Severity)

	res = lintFrom(t, head, withBaseline(clean(), diag.Diagnostic{Rule: "r", File: "a.md", Message: "m"}), broken)
	got = only(res, "baseline-grew")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "the merge-base baseline is unreadable")
}

func TestBaselineGrewKnowsTheAncestorsEntries(t *testing.T) {
	old := diag.Diagnostic{Rule: "ruling-cell-blank", File: "a.md", Path: "cells.ios", Message: "old"}
	fixed := diag.Diagnostic{Rule: "ref-unresolved", File: "b.md", Path: "refs[0]", Message: "fixed on main"}
	ancestor := withBaseline(clean(), old, fixed)
	mainShrank := withBaseline(clean(), old)
	branch := withBaseline(clean(), old, fixed)

	res := lintFrom(t, branch, mainShrank, ancestor)
	assert.Empty(t, only(res, "baseline-grew"), "main shrinking after the fork is not the branch growing")

	added := diag.Diagnostic{Rule: "ref-unresolved", File: "c.md", Path: "refs[0]", Message: "new"}
	res = lintFrom(t, withBaseline(clean(), old, fixed, added), mainShrank, ancestor)
	got := only(res, "baseline-grew")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "c.md")
}

func TestBaselineGrewSkippedOnAFirstPR(t *testing.T) {
	head := withBaseline(clean(), diag.Diagnostic{Rule: "r", File: "a.md", Message: "m"})
	p, ds := load(t, head)
	b, _ := load(t, clean())
	res := Run(p, ds, Options{Base: b, BaseRequested: true, BaseEmpty: true})
	assert.Equal(t, "base has no gantry project", row(t, res, "baseline-grew").Skipped)
	assert.Empty(t, only(res, "baseline-grew"))
}

// entries is the baseline entries of ds.
func entries(ds []diag.Diagnostic) []baseline.Entry {
	out := make([]baseline.Entry, 0, len(ds))
	for _, d := range ds {
		out = append(out, baseline.Entry{Rule: d.Rule, File: d.File, Path: d.Path, Message: d.Message})
	}
	return out
}

func TestBaselineNeverSuppressesLoadOrGeneratedFindings(t *testing.T) {
	stale := map[string][]byte{"docs/design/generated.md": []byte("x\n")}
	cases := []struct {
		rule string
		edit func(project.MemFS)
		gen  map[string][]byte
	}{
		{"yaml-syntax", func(m project.MemFS) { m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: [\n---\n") }, nil},
		{"frontmatter-invalid", func(m project.MemFS) { m["docs/design/rulings/b.md"] = []byte("no front matter\n") }, nil},
		{"schema-invalid", func(m project.MemFS) {
			m["docs/design/rulings/b.md"] = []byte(strings.Replace(ruling("b", "B"), "status: ruled\n", "status: ruled\nbogus: 1\n", 1))
		}, nil},
		{"yaml-alias-not-allowed", func(m project.MemFS) {
			m["docs/design/rulings/b.md"] = []byte(strings.Replace(ruling("b", "B"), "owner: split\n", "owner: &o split\n", 1))
		}, nil},
		{"record-file-mismatch", func(m project.MemFS) { m["docs/design/rulings/other.md"] = []byte(ruling("wrong", "Other")) }, nil},
		{"defect-id-invalid", func(m project.MemFS) { m["docs/design/defects/X-1.md"] = titled("X-1", "one") }, nil},
		{"unknown-platform", func(m project.MemFS) { m["docs/design/primers/tv.md"] = []byte("---\nplatform: tv\nlines: []\n---\n") }, nil},
		{"config-invalid", func(m project.MemFS) {
			m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    no-such-rule: warn\n")
		}, nil},
		{"content-missing", func(m project.MemFS) { m["gantry.yaml"] = []byte(cleanConfig + "content: nowhere\n") }, nil},
		{"path-invalid", func(m project.MemFS) { m["gantry.yaml"] = []byte(cleanConfig + "content: ../out\n") }, nil},
		{"generated-stale", func(project.MemFS) {}, stale},
	}
	for _, tc := range cases {
		t.Run(tc.rule, func(t *testing.T) {
			assert.True(t, NeverBaselined(tc.rule))
			m := clean()
			tc.edit(m)
			p, ds := load(t, m)
			first := Run(p, ds, Options{Generated: tc.gen})
			require.NotEmpty(t, only(first, tc.rule), "the case must produce a %s finding", tc.rule)

			res := Run(p, ds, Options{Generated: tc.gen, Baseline: entries(first.Diagnostics)})
			assert.Len(t, only(res, tc.rule), len(only(first, tc.rule)), "a baselined %s finding is still reported", tc.rule)
			assert.Positive(t, res.Errors)
			assert.Zero(t, row(t, res, tc.rule).Baselined)
		})
	}
}

func TestNeverBaselined(t *testing.T) {
	for _, id := range []string{"defect-id-removed", "baseline-grew", "generated-stale", "yaml-syntax", "config-invalid", "content-missing", "path-invalid"} {
		assert.True(t, NeverBaselined(id), id)
	}
	for _, id := range []string{"ruling-cell-blank", "not-formatted", "ref-unresolved", "sibling-unreadable", "no-such-rule"} {
		assert.False(t, NeverBaselined(id), id)
	}
}
