// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// cleanConfig is a formatted gantry.yaml with two platforms and two apps.
const cleanConfig = "version: 1\nplatforms:\n  web: {}\n  ios: {}\napps: [slides, tasks]\n"

// cleanRuling is a formatted ruling that every schema rule passes.
const cleanRuling = `---
id: tab-bar
noun: Tab bar
status: ruled
owner: split
cells:
  web: "n/a: web has no tab bar"
  ios: i
assertions:
  - {kind: ui-test, ref: T.a, platform: ios}
---
Body.
`

// ruling is cleanRuling with its id and noun replaced.
func ruling(id, noun string) string {
	return strings.Replace(strings.Replace(cleanRuling, "id: tab-bar", "id: "+id, 1), "noun: Tab bar", "noun: "+noun, 1)
}

// clean is a project that lints without a finding.
func clean() project.MemFS {
	return project.MemFS{
		"gantry.yaml":                    []byte(cleanConfig),
		"docs/design/rulings/tab-bar.md": []byte(cleanRuling),
	}
}

// load loads fsys, failing the test on a read error.
func load(t *testing.T, fsys project.MemFS) (*project.Project, []diag.Diagnostic) {
	t.Helper()
	p, ds, err := project.Load(fsys)
	require.NoError(t, err)
	return p, ds
}

// lintFS loads and lints fsys with default options.
func lintFS(t *testing.T, fsys project.MemFS) Result {
	t.Helper()
	p, ds := load(t, fsys)
	return Run(p, ds, Options{})
}

// only returns the findings of rule.
func only(res Result, rule string) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range res.Diagnostics {
		if d.Rule == rule {
			out = append(out, d)
		}
	}
	return out
}

// row returns the tally row of rule.
func row(t *testing.T, res Result, rule string) diag.TallyRow {
	t.Helper()
	i := slices.IndexFunc(res.Tally, func(r diag.TallyRow) bool { return r.Rule == rule })
	require.GreaterOrEqual(t, i, 0, "no tally row for %s", rule)
	return res.Tally[i]
}

func TestCleanProject(t *testing.T) {
	res := lintFS(t, clean())
	assert.Empty(t, res.Diagnostics)
	assert.Zero(t, res.Errors+res.Warnings+res.Infos)
	assert.Len(t, res.Tally, len(Rules()), "one tally row per rule")
}

func TestRulesSortedByRungThenID(t *testing.T) {
	rules := Rules()
	require.NotEmpty(t, rules)
	idx := func(r diag.Rung) int { return slices.Index(diag.RungOrder, r) }
	for i := 1; i < len(rules); i++ {
		a, b := rules[i-1], rules[i]
		require.GreaterOrEqual(t, idx(a.Rung), 0, a.ID)
		if idx(a.Rung) == idx(b.Rung) {
			assert.Less(t, a.ID, b.ID)
		} else {
			assert.Less(t, idx(a.Rung), idx(b.Rung), "%s before %s", a.ID, b.ID)
		}
	}
	seen := map[string]bool{}
	for _, r := range rules {
		assert.False(t, seen[r.ID], "duplicate %s", r.ID)
		seen[r.ID] = true
		assert.NotEmpty(t, r.Summary, r.ID)
		if r.Correctness {
			assert.Equal(t, diag.Error, r.Default, r.ID)
			assert.Equal(t, "correctness", r.Kind())
		} else {
			assert.Equal(t, "quality", r.Kind())
		}
	}
}

func TestLoadedRulesRegistered(t *testing.T) {
	byID := map[string]Rule{}
	for _, r := range Rules() {
		byID[r.ID] = r
	}
	for _, id := range []string{
		"content-missing", "defect-id-invalid", "path-invalid", "record-file-mismatch", "schema-invalid",
		"unknown-platform", "config-invalid", "yaml-syntax", "yaml-alias-not-allowed", "frontmatter-invalid",
	} {
		r, ok := byID[id]
		require.True(t, ok, id)
		assert.Nil(t, r.Run, id)
		assert.Equal(t, diag.RungSchema, r.Rung, id)
		assert.True(t, r.Correctness, id)
	}
	r := byID["sibling-unreadable"]
	assert.Nil(t, r.Run)
	assert.Equal(t, diag.RungRefs, r.Rung)
	assert.False(t, r.Correctness)
	assert.Equal(t, diag.Info, r.Default)
}

func TestLoadedFindingsReportedAndTallied(t *testing.T) {
	m := clean()
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: [\n---\n")
	m["docs/design/rulings/other.md"] = []byte(ruling("wrong", "Other"))
	m["docs/design/primers/web.md"] = []byte("---\nplatform: web\nlines: []\n---\n")
	m["docs/design/primers/tv.md"] = []byte("---\nplatform: tv\nlines: []\n---\n")
	m["starboard.yaml"] = []byte("content: [\n")
	res := lintFS(t, m)

	require.Len(t, only(res, "yaml-syntax"), 1)
	assert.Equal(t, "docs/design/defects/D-1.md", only(res, "yaml-syntax")[0].File)
	assert.Equal(t, diag.DocsURL("yaml-syntax"), only(res, "yaml-syntax")[0].Docs)
	require.Len(t, only(res, "record-file-mismatch"), 1)
	assert.Equal(t, "docs/design/rulings/other.md", only(res, "record-file-mismatch")[0].File)
	require.Len(t, only(res, "unknown-platform"), 1)
	assert.Equal(t, "docs/design/primers/tv.md", only(res, "unknown-platform")[0].File)
	require.Len(t, only(res, "sibling-unreadable"), 1)
	assert.Equal(t, diag.Info, only(res, "sibling-unreadable")[0].Severity)
	assert.Equal(t, 1, res.Infos)
	assert.Equal(t, 3, res.Errors)

	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "yaml-syntax", Examined: 6, Findings: 1}, row(t, res, "yaml-syntax"))
	assert.Equal(t, 5, row(t, res, "schema-invalid").Examined)
	assert.Equal(t, 5, row(t, res, "frontmatter-invalid").Examined)
	assert.Equal(t, 3, row(t, res, "record-file-mismatch").Examined)
	assert.Equal(t, 1, row(t, res, "defect-id-invalid").Examined)
	assert.Equal(t, 2, row(t, res, "unknown-platform").Examined)
	assert.Equal(t, 1, row(t, res, "config-invalid").Examined)
	assert.Equal(t, 1, row(t, res, "content-missing").Examined)
	assert.Equal(t, 1, row(t, res, "path-invalid").Examined)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungRefs, Rule: "sibling-unreadable", Examined: 1, Findings: 1}, row(t, res, "sibling-unreadable"))

	assert.Zero(t, row(t, lintFS(t, clean()), "sibling-unreadable").Examined, "no starboard.yaml, nothing looked at")
}

func TestConfigThatDoesNotLoad(t *testing.T) {
	p, ds := load(t, project.MemFS{"gantry.yaml": []byte("version: [\n")})
	require.Nil(t, p)
	res := Run(p, ds, Options{})
	require.Len(t, res.Diagnostics, 1)
	assert.Equal(t, "yaml-syntax", res.Diagnostics[0].Rule)
	assert.Equal(t, 1, res.Errors)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "yaml-syntax", Examined: 1, Findings: 1}, row(t, res, "yaml-syntax"))
	assert.Equal(t, 1, row(t, res, "config-invalid").Examined)
	assert.Equal(t, "gantry.yaml did not load", row(t, res, "ruling-cell-blank").Skipped)
	assert.Equal(t, "gantry.yaml did not load", row(t, res, "schema-invalid").Skipped)
	assert.Equal(t, "gantry.yaml did not load", row(t, res, "evidence-not-lfs").Skipped)
}

func TestTallyCountsExamined(t *testing.T) {
	m := clean()
	m["docs/design/rulings/a.md"] = []byte(ruling("a", "A"))
	m["docs/design/rulings/b.md"] = []byte(ruling("b", "B"))
	res := lintFS(t, m)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "ruling-cell-blank", Examined: 3}, row(t, res, "ruling-cell-blank"))
	assert.Equal(t, 0, row(t, res, "superseded-without-successor").Examined, "no superseded ruling to look at")
}

// testRule is a quality rule that finds one problem in gantry.yaml.
var testRule = Rule{
	ID: "test-quality", Rung: diag.RungAssertions, Default: diag.Warn, Summary: "A test rule.",
	Run: func(*project.Project, *Context) ([]diag.Diagnostic, int) {
		return []diag.Diagnostic{{Rule: "test-quality", File: "gantry.yaml", Message: "found"}}, 1
	},
}

func TestQualityRuleConfigurable(t *testing.T) {
	rules := append(Rules(), testRule)

	p, ds := load(t, clean())
	res := run(p, ds, rules, Options{})
	require.Len(t, only(res, "test-quality"), 1)
	assert.Equal(t, diag.Warn, only(res, "test-quality")[0].Severity)
	assert.Equal(t, 1, res.Warnings)

	for sev, want := range map[string]diag.Severity{"error": diag.Error, "warn": diag.Warn} {
		m := clean()
		m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    test-quality: " + sev + "\n")
		p, ds = load(t, m)
		res = run(p, ds, rules, Options{})
		require.Len(t, only(res, "test-quality"), 1, sev)
		assert.Equal(t, want, only(res, "test-quality")[0].Severity)
	}

	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    test-quality: off\n")
	p, ds = load(t, m)
	res = run(p, ds, rules, Options{})
	assert.Empty(t, res.Diagnostics)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungAssertions, Rule: "test-quality", Skipped: "off in lint.rules"}, row(t, res, "test-quality"))
}

func TestLoadedQualityRuleConfigurable(t *testing.T) {
	m := clean()
	m["starboard.yaml"] = []byte("content: [\n")
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    sibling-unreadable: off\n")
	res := lintFS(t, m)
	assert.Empty(t, res.Diagnostics)
	assert.Equal(t, "off in lint.rules", row(t, res, "sibling-unreadable").Skipped)

	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    sibling-unreadable: error\n")
	res = lintFS(t, m)
	require.Len(t, res.Diagnostics, 1)
	assert.Equal(t, diag.Error, res.Diagnostics[0].Severity)
}

func TestCorrectnessRuleNotConfigurable(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    ruling-cell-blank: off\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "  ios: i\n", "  ios: \"\"\n", 1))
	res := lintFS(t, m)
	ci := only(res, "config-invalid")
	require.Len(t, ci, 1)
	assert.Equal(t, "gantry.yaml", ci[0].File)
	assert.Equal(t, 8, ci[0].Line)
	assert.Equal(t, "lint.rules.ruling-cell-blank", ci[0].Path)
	assert.Contains(t, ci[0].Message, "correctness rule")
	assert.Len(t, only(res, "ruling-cell-blank"), 1, "still reported, as an error")
	assert.Equal(t, diag.Error, only(res, "ruling-cell-blank")[0].Severity)
	assert.Equal(t, 1, row(t, res, "config-invalid").Findings)
}

func TestUnknownRuleInConfig(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    no-such-rule: warn\n")
	res := lintFS(t, m)
	ci := only(res, "config-invalid")
	require.Len(t, ci, 1)
	assert.Equal(t, 8, ci[0].Line)
	assert.Equal(t, "lint.rules.no-such-rule", ci[0].Path)
	assert.Contains(t, ci[0].Message, "unknown rule no-such-rule")
}

func TestCLIFindingInConfig(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    base-empty: off\n")
	res := lintFS(t, m)
	ci := only(res, "config-invalid")
	require.Len(t, ci, 1)
	assert.Equal(t, "lint.rules.base-empty", ci[0].Path)
	assert.Contains(t, ci[0].Message, "base-empty is reported by the CLI while reading --base")
	assert.NotContains(t, ci[0].Message, "unknown rule", "gantry rules lists it")
}

func TestNeedsBase(t *testing.T) {
	var got *project.Project
	hist := Rule{
		ID: "test-history", Rung: diag.RungHistory, Correctness: true, Default: diag.Error, Summary: "A test rule.",
		NeedsBase: true,
		Run: func(_ *project.Project, c *Context) ([]diag.Diagnostic, int) {
			got = c.Base
			return nil, 2
		},
	}
	p, ds := load(t, clean())
	res := run(p, ds, []Rule{hist}, Options{})
	assert.Equal(t, diag.TallyRow{Rung: diag.RungHistory, Rule: "test-history", Skipped: "no --base"}, row(t, res, "test-history"))
	assert.Nil(t, got, "not run")

	res = run(p, ds, []Rule{hist}, Options{BaseRequested: true})
	assert.Equal(t, "--base did not load", row(t, res, "test-history").Skipped)

	res = run(p, ds, []Rule{hist}, Options{Base: p, BaseRequested: true})
	assert.Equal(t, diag.TallyRow{Rung: diag.RungHistory, Rule: "test-history", Examined: 2}, row(t, res, "test-history"))
	assert.Same(t, p, got)
}

func TestUnregisteredLoadDiagnosticPassesThrough(t *testing.T) {
	p, _ := load(t, clean())
	d := diag.Diagnostic{Rule: "made-up", Severity: diag.Warn, File: "x"}
	res := run(p, []diag.Diagnostic{d}, nil, Options{})
	require.Len(t, res.Diagnostics, 1)
	assert.Equal(t, diag.Warn, res.Diagnostics[0].Severity)
	assert.Equal(t, 1, res.Warnings)
	assert.Empty(t, res.Tally)
}

func TestGateRulesReportedSkipped(t *testing.T) {
	res := lintFS(t, clean())
	for _, id := range []string{"gate-empty-scan", "gate-failed", "gate-selftest-missing"} {
		r := row(t, res, id)
		assert.Equal(t, diag.RungGates, r.Rung, id)
		assert.Equal(t, "run by gantry sweep", r.Skipped, id)
	}
}

func TestListedAddsTheCLIFindingsInOrder(t *testing.T) {
	listed := Listed()
	ids := make([]string, len(listed))
	for i, r := range listed {
		ids[i] = r.ID
	}
	assert.Contains(t, ids, BaseEmpty)
	assert.Contains(t, ids, BaseUnavailable)
	assert.Len(t, listed, len(Rules())+len(CLIFindings))
	assert.True(t, slices.IsSortedFunc(listed, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(rungIndex(a.Rung), rungIndex(b.Rung)), strings.Compare(a.ID, b.ID))
	}), "by rung, then ID")
	for _, r := range Rules() {
		assert.NotEqual(t, BaseEmpty, r.ID, "lint runs no rule for a CLI finding")
		assert.NotEqual(t, BaseUnavailable, r.ID)
	}
}
