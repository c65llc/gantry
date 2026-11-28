// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/profile"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/scaffold"
)

// paths lists the Path of each finding.
func paths(ds []diag.Diagnostic) []string {
	out := []string{}
	for _, d := range ds {
		out = append(out, d.Path)
	}
	return out
}

func TestNotFormatted(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte("platforms:\n  web: {}\n  ios: {}\nversion: 1\napps: [slides, tasks]\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(cleanRuling + "trailing   \n")
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: [\n---\n")
	m["docs/design/primers/tv.md"] = []byte("---\nlines: []\nplatform: tv\n---\n")
	m["docs/design/rulings/x.md"] = []byte("---\nid: x # a comment\nnoun: X\nstatus: ruled\nowner: split\ncells: {web: w, ios: i}\nassertions: [{kind: ui-test, ref: T, platform: ios}]\n---\n")
	res := lintFS(t, m)
	nf := only(res, "not-formatted")
	require.Len(t, nf, 3)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", nf[0].File)
	assert.Equal(t, "run gantry fmt", nf[0].Fix.Description)
	assert.Equal(t, "docs/design/rulings/x.md", nf[1].File)
	assert.Equal(t, "gantry.yaml", nf[2].File)
	assert.Equal(t, diag.Error, nf[0].Severity)
	// gantry.yaml and the two rulings; the broken defect and the unknown
	// platform's primer did not load, and their own findings say why.
	assert.Equal(t, 3, row(t, res, "not-formatted").Examined)

	m = clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "noun: Tab bar", "noun: !x Tab bar", 1))
	nf = only(lintFS(t, m), "not-formatted")
	require.Len(t, nf, 1)
	assert.Contains(t, nf[0].Message, "cannot be formatted")
	assert.Nil(t, nf[0].Fix)
}

func TestNotFormattedCoversEveryRecordKind(t *testing.T) {
	m := clean()
	m["docs/design/defects/D-1.md"] = []byte("---\ntitle: T\nid: D-1\nstatus: open\n---\n")
	m["docs/design/primers/web.md"] = []byte("---\nlines: []\nplatform: web\n---\n")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\ntitle: T\nid: \"001\"\ndate: 2026-11-01\nstatus: open\n---\n")
	m["docs/design/evidence/manifest.yaml"] = []byte("frames:   []\n")
	res := lintFS(t, m)
	nf := only(res, "not-formatted")
	var files []string
	for _, d := range nf {
		files = append(files, d.File)
	}
	assert.Equal(t, []string{
		"docs/design/defects/D-1.md", "docs/design/evidence/manifest.yaml",
		"docs/design/passes/001-x/pass.md", "docs/design/primers/web.md",
	}, files)
	assert.Equal(t, 6, row(t, res, "not-formatted").Examined)
}

func TestGeneratedStale(t *testing.T) {
	res := lintFS(t, clean())
	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "generated-stale", Skipped: "no generated output to compare"},
		row(t, res, "generated-stale"))

	m := clean()
	m["docs/design/generated/ledger.md"] = []byte("old\n")
	m["docs/design/generated/same.md"] = []byte("same\n")
	p, ds := load(t, m)
	res = Run(p, ds, Options{Generated: map[string][]byte{
		"docs/design/generated/ledger.md":  []byte("new\n"),
		"docs/design/generated/missing.md": []byte("x\n"),
		"docs/design/generated/same.md":    []byte("same\r\n"),
	}})
	gs := only(res, "generated-stale")
	require.Len(t, gs, 2)
	assert.Equal(t, "docs/design/generated/ledger.md", gs[0].File)
	assert.Contains(t, gs[0].Message, "out of date")
	assert.Equal(t, "docs/design/generated/missing.md", gs[1].File)
	assert.Contains(t, gs[1].Message, "missing")
	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "generated-stale", Examined: 3, Findings: 2}, row(t, res, "generated-stale"))
}

func TestGeneratedStaleSkipsALoadError(t *testing.T) {
	p, ds := load(t, clean())
	res := Run(p, ds, Options{LoadErrors: true, Generated: map[string][]byte{"x.md": []byte("x\n")}})
	assert.Equal(t, diag.TallyRow{Rung: diag.RungSchema, Rule: "generated-stale", Skipped: SkipLoadErrors},
		row(t, res, "generated-stale"))
}

func TestGeneratedStaleOrphans(t *testing.T) {
	m := clean()
	m["docs/design/generated/ledger.md"] = []byte("x\n")
	m["docs/design/generated/platforms/gone.md"] = []byte("old\n")
	m["docs/design/generated/notes.txt"] = []byte("old\n")
	m["docs/design/elsewhere.md"] = []byte("not generated\n")
	p, ds := load(t, m)
	res := Run(p, ds, Options{Generated: map[string][]byte{"docs/design/generated/ledger.md": []byte("x\n")}})
	gs := only(res, "generated-stale")
	require.Len(t, gs, 2)
	assert.Equal(t, "docs/design/generated/notes.txt", gs[0].File)
	assert.Contains(t, gs[0].Message, "is not written by gantry generate")
	assert.Equal(t, "docs/design/generated/platforms/gone.md", gs[1].File)
	assert.Equal(t, "run gantry generate", gs[1].Fix.Description)
	assert.Equal(t, 3, row(t, res, "generated-stale").Examined)
}

func TestRulingDuplicateNoun(t *testing.T) {
	m := clean()
	m["docs/design/rulings/a-bar.md"] = []byte(ruling("a-bar", "\"  tab BAR \""))
	m["docs/design/rulings/z-bar.md"] = []byte(ruling("z-bar", "Tab bar"))
	m["docs/design/rulings/other.md"] = []byte(ruling("other", "Other"))
	res := lintFS(t, m)
	dn := only(res, "ruling-duplicate-noun")
	require.Len(t, dn, 2)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", dn[0].File, "the first by ID keeps the noun")
	assert.Equal(t, "docs/design/rulings/z-bar.md", dn[1].File)
	assert.Equal(t, "noun", dn[0].Path)
	assert.Equal(t, 3, dn[0].Line)
	assert.Contains(t, dn[0].Message, "a-bar")
	assert.Equal(t, 4, row(t, res, "ruling-duplicate-noun").Examined)
}

func TestRulingFieldMissing(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte("version: 1\nplatforms:\n  web: {}\n  ios: {}\nrulings:\n  required: [noun, owner, cells, assertion, touch]\napps: [slides, tasks]\n")
	m["docs/design/rulings/tab-bar.md"] = []byte("---\nid: tab-bar\nnoun: \" \"\nstatus: ruled\ntouch: 44\ncells:\n  web: w\n  ios: i\n---\n")
	m["docs/design/rulings/bare.md"] = []byte("---\nid: bare\nstatus: ruled\ntouch:\n---\n")
	m["docs/design/rulings/stub.md"] = []byte("---\nid: stub\nstatus: proposed\n---\n")
	res := lintFS(t, m)
	fm := only(res, "ruling-field-missing")
	require.Len(t, fm, 6)
	for _, d := range fm[:4] {
		assert.Equal(t, "docs/design/rulings/bare.md", d.File)
	}
	assert.Equal(t, []string{"cells", "noun", "owner", "touch"}, paths(fm[:4]))
	assert.Equal(t, 4, fm[3].Line, "a null profile field is missing, at its key")
	for _, d := range fm[4:] {
		assert.Equal(t, "docs/design/rulings/tab-bar.md", d.File)
	}
	assert.Equal(t, []string{"owner", "noun"}, paths(fm[4:]))
	assert.Equal(t, 3, fm[5].Line, "a blank noun is missing, at its key")
	assert.Equal(t, 2, row(t, res, "ruling-field-missing").Examined, "the proposed stub owes nothing")
}

func TestRulingFieldMissingBlankProfileFields(t *testing.T) {
	cfg, err := profile.Get("reference")
	require.NoError(t, err)
	m := project.MemFS{"gantry.yaml": cfg, "docs/design/rulings/.gitkeep": nil}
	p, _ := load(t, m)
	file, stub, err := scaffold.NewRuling(p, "sheet", "Sheet")
	require.NoError(t, err)
	ruled := strings.Replace(strings.Replace(string(stub), "status: proposed", "status: ruled", 1), "owner: \"\"", "owner: split", 1)
	require.NotEqual(t, string(stub), ruled)
	m[file] = []byte(ruled)
	res := lintFS(t, m)
	assert.Equal(t, []string{"box", "dark-edge", "states", "tokens", "touch"}, sortedPaths(only(res, "ruling-field-missing")),
		"a blank string is as missing as no key")
}

// sortedPaths is paths(ds), sorted.
func sortedPaths(ds []diag.Diagnostic) []string {
	out := paths(ds)
	slices.Sort(out)
	return out
}

func TestRulingCellBlank(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte("version: 1\nplatforms:\n  web: {}\n  ios: {}\n  android: {}\n  macos: {}\napps: [slides, tasks]\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(`---
id: tab-bar
noun: Tab bar
status: ruled
owner: split
cells:
  web: "  "
  ios: "n/a:  "
  android: {default: "n/a: no tabs", apps: {slides: s, nope: x, tasks: ""}}
assertions:
  - {kind: ui-test, ref: T.a, platform: ios}
---
`)
	m["docs/design/rulings/ok.md"] = []byte(`---
id: ok
noun: Ok
status: ruled
owner: split
cells:
  web: "n/a: phone only"
  ios: i
  android: {default: a, apps: {slides: s}}
  macos: N/A because
assertions:
  - {kind: ui-test, ref: T.a, platform: ios}
---
`)
	m["docs/design/rulings/stub.md"] = []byte("---\nid: stub\nstatus: proposed\n---\n")
	m["docs/design/rulings/stub-cells.md"] = []byte("---\nid: stub-cells\nstatus: proposed\ncells: {web: \"\"}\n---\n")
	m["docs/design/rulings/old.md"] = []byte("---\nid: old\nstatus: superseded\nsupersededBy: ok\ncells: {ios: \"\"}\n---\n")
	res := lintFS(t, m)
	cb := only(res, "ruling-cell-blank")
	for _, d := range cb {
		assert.Equal(t, "docs/design/rulings/tab-bar.md", d.File, d.Message)
	}
	assert.Equal(t, []string{"cells", "cells.web", "cells.ios", "cells.android.apps.nope", "cells.android.apps.tasks"}, paths(cb))
	assert.Equal(t, 6, cb[0].Line)
	assert.Contains(t, cb[0].Message, "macos")
	assert.Equal(t, 7, cb[1].Line)
	assert.Contains(t, cb[2].Message, "reason")
	assert.Contains(t, cb[3].Message, "nope is not an app")
	assert.Equal(t, 2, row(t, res, "ruling-cell-blank").Examined, "only ruled rulings are looked at; stubs and superseded rulings may have blank cells")
}

func TestUnknownApp(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "owner: split\n", "apps: [slides, nope]\nowner: split\n", 1))
	m["docs/design/rulings/all.md"] = []byte(strings.Replace(ruling("all", "All"), "owner: split\n", "apps: all\nowner: split\n", 1))
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: T\napps: [gone]\nstatus: open\n---\n")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\nid: \"001\"\ntitle: T\ndate: 2026-11-01\nstatus: open\napps: [tasks, lost]\n---\n")
	res := lintFS(t, m)
	ua := only(res, "unknown-app")
	require.Len(t, ua, 3)
	assert.Equal(t, "docs/design/defects/D-1.md", ua[0].File)
	assert.Equal(t, "apps[0]", ua[0].Path)
	assert.Equal(t, 4, ua[0].Line)
	assert.Equal(t, "docs/design/passes/001-x/pass.md", ua[1].File)
	assert.Equal(t, "apps[1]", ua[1].Path)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", ua[2].File)
	assert.Equal(t, "apps[1]", ua[2].Path)
	assert.Contains(t, ua[2].Message, "nope")
	assert.Equal(t, 4, row(t, res, "unknown-app").Examined)
}

func TestUnknownClassSeverityOwner(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte("version: 1\nplatforms:\n  web: {}\n  ios: {}\ndefects:\n  classes:\n    unseen:\n      owes: {anyOf: [gate]}\napps: [slides, tasks]\n")
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: T\nseverity: huge\nclass: weird\nstatus: open\n---\n")
	m["docs/design/defects/D-2.md"] = []byte("---\nid: D-2\ntitle: T\nseverity: polish\nclass: unseen\nstatus: open\n---\n")
	m["docs/design/defects/D-3.md"] = []byte("---\nid: D-3\ntitle: T\nstatus: open\n---\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "owner: split", "owner: nobody", 1))
	res := lintFS(t, m)

	uc := only(res, "unknown-class")
	require.Len(t, uc, 1)
	assert.Equal(t, "docs/design/defects/D-1.md", uc[0].File)
	assert.Equal(t, "class", uc[0].Path)
	assert.Equal(t, 5, uc[0].Line)
	assert.Equal(t, 2, row(t, res, "unknown-class").Examined)

	us := only(res, "unknown-severity")
	require.Len(t, us, 1)
	assert.Equal(t, "docs/design/defects/D-1.md", us[0].File)
	assert.Equal(t, "severity", us[0].Path)
	assert.Equal(t, 2, row(t, res, "unknown-severity").Examined)

	uo := only(res, "unknown-owner")
	require.Len(t, uo, 1)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", uo[0].File)
	assert.Equal(t, "owner", uo[0].Path)
	assert.Contains(t, uo[0].Message, "os, system or split")
	assert.Equal(t, 1, row(t, res, "unknown-owner").Examined)

	m["gantry.yaml"] = []byte(cleanConfig)
	uc = only(lintFS(t, m), "unknown-class")
	require.Len(t, uc, 2)
	assert.Contains(t, uc[0].Message, "defects.classes in gantry.yaml is empty")
}

func TestSupersededWithoutSuccessor(t *testing.T) {
	m := clean()
	m["docs/design/rulings/old.md"] = []byte(strings.Replace(ruling("old", "Old"), "status: ruled", "status: superseded", 1))
	m["docs/design/rulings/older.md"] = []byte(strings.Replace(ruling("older", "Older"), "status: ruled", "status: superseded\nsupersededBy: tab-bar", 1))
	res := lintFS(t, m)
	ss := only(res, "superseded-without-successor")
	require.Len(t, ss, 1)
	assert.Equal(t, "docs/design/rulings/old.md", ss[0].File)
	assert.Equal(t, "status", ss[0].Path)
	assert.Equal(t, 4, ss[0].Line)
	assert.Equal(t, 2, row(t, res, "superseded-without-successor").Examined)
}

func TestPassDirMismatch(t *testing.T) {
	pass := func(id string) []byte {
		return []byte("---\nid: \"" + id + "\"\ntitle: T\ndate: 2026-11-01\nstatus: open\n---\n")
	}
	m := clean()
	m["docs/design/passes/001-first/pass.md"] = pass("001")
	m["docs/design/passes/001-second/pass.md"] = pass("001")
	m["docs/design/passes/002/pass.md"] = pass("002")
	m["docs/design/passes/003-x/pass.md"] = pass("004")
	m["docs/design/passes/005-ok/pass.md"] = pass("005")
	res := lintFS(t, m)
	pd := only(res, "pass-dir-mismatch")
	require.Len(t, pd, 3)
	assert.Equal(t, "docs/design/passes/001-second/pass.md", pd[0].File)
	assert.Contains(t, pd[0].Message, "docs/design/passes/001-first/pass.md")
	assert.Equal(t, "docs/design/passes/002/pass.md", pd[1].File)
	assert.Contains(t, pd[1].Message, "002-<slug>")
	assert.Equal(t, "docs/design/passes/003-x/pass.md", pd[2].File)
	assert.Equal(t, "id", pd[2].Path)
	assert.Equal(t, 2, pd[2].Line)
	assert.Equal(t, 5, row(t, res, "pass-dir-mismatch").Examined)
}

// A defect or pass on a platform gantry.yaml does not configure would drop out
// of every per-platform page while lint stayed clean.
func TestRecordPlatformUnknown(t *testing.T) {
	m := clean()
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: T\nplatforms: [ios, iso]\nstatus: open\n---\n")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\nid: \"001\"\ntitle: T\ndate: 2026-11-01\nstatus: open\nplatforms: [andriod]\n---\n")
	res := lintFS(t, m)
	got := only(res, "record-platform-unknown")
	require.Len(t, got, 2)
	assert.Equal(t, "docs/design/defects/D-1.md", got[0].File)
	assert.Equal(t, "platforms[1]", got[0].Path)
	assert.Equal(t, 4, got[0].Line)
	assert.Contains(t, got[0].Message, "iso is not a platform in gantry.yaml")
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, "docs/design/passes/001-x/pass.md", got[1].File)
	assert.Equal(t, "platforms[0]", got[1].Path)
	assert.Equal(t, 2, row(t, res, "record-platform-unknown").Examined)
}
