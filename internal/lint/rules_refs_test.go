// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// withBody is cleanRuling with body in place of its prose; the body starts on
// line 12.
func withBody(id, body string) string {
	return strings.Replace(ruling(id, "N "+id), "Body.\n", body, 1)
}

// defectFile is a formatted defect with extra front-matter lines.
func defectFile(id, extra, body string) []byte {
	return []byte("---\nid: " + id + "\ntitle: T\nstatus: open\n" + extra + "---\n" + body)
}

// starboard adds a Starboard sibling with one screen, trip.timeline, whose
// layout has a region named add.
func starboard(m project.MemFS) project.MemFS {
	m["starboard.yaml"] = []byte("content: docs/flows\n")
	m["docs/flows/screens.yaml"] = []byte("screens:\n  trip.timeline:\n    layout:\n      - name: add\n")
	return m
}

func TestRefUnresolvedInBodies(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar",
		"fine @ruling:tab-bar and @defect:D-1 and @pass:001\n"+
			"but @ruling:nope\nand @defect:D-9 plus @pass:002 `@ruling:in-code`\n"))
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar]\n", "x\n@ruling:gone\n")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\nid: \"001\"\ntitle: T\ndate: 2026-11-01\nstatus: open\n---\n@ruling:gone2\n")
	m["docs/design/primers/web.md"] = []byte("---\nplatform: web\nlines: []\n---\n@pass:404\n")
	res := lintFS(t, m)
	got := only(res, "ref-unresolved")
	type f struct {
		file string
		line int
		msg  string
	}
	var have []f
	for _, d := range got {
		have = append(have, f{d.File, d.Line, d.Message})
	}
	assert.ElementsMatch(t, []f{
		{"docs/design/rulings/tab-bar.md", 13, "@ruling:nope does not resolve: there is no ruling nope"},
		{"docs/design/rulings/tab-bar.md", 14, "@defect:D-9 does not resolve: there is no defect D-9"},
		{"docs/design/rulings/tab-bar.md", 14, "@pass:002 does not resolve: there is no pass 002"},
		{"docs/design/defects/D-1.md", 8, "@ruling:gone does not resolve: there is no ruling gone"},
		{"docs/design/passes/001-x/pass.md", 7, "@ruling:gone2 does not resolve: there is no ruling gone2"},
		{"docs/design/primers/web.md", 5, "@pass:404 does not resolve: there is no pass 404"},
	}, have)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Greater(t, row(t, res, "ref-unresolved").Examined, 6)
}

func TestBareDefectIDInBody(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "see D-999 for why\n"))
	got := only(lintFS(t, m), "ref-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, 12, got[0].Line)
	assert.Contains(t, got[0].Message, "D-999")
}

func TestRefUnresolvedFrontMatter(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "assertions:",
		"refs: [\"@ruling:tab-bar\", \"@ruling:ghost\"]\nsupersededBy: nowhere\nassertions:", 1))
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar, ghost2]\n", "")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\nid: \"001\"\ntitle: T\ndate: 2026-11-01\nstatus: open\nrulings: [ghost3]\ndefects: [D-77]\n---\n")
	got := only(lintFS(t, m), "ref-unresolved")
	type f struct {
		file, path string
		line       int
	}
	var have []f
	for _, d := range got {
		have = append(have, f{d.File, d.Path, d.Line})
	}
	assert.ElementsMatch(t, []f{
		{"docs/design/rulings/tab-bar.md", "refs[1]", 9},
		{"docs/design/rulings/tab-bar.md", "supersededBy", 10},
		{"docs/design/defects/D-1.md", "rulings[1]", 5},
		{"docs/design/passes/001-x/pass.md", "rulings[0]", 6},
		{"docs/design/passes/001-x/pass.md", "defects[0]", 7},
	}, have)
}

func TestScreenRegionResolves(t *testing.T) {
	m := starboard(clean())
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar",
		"ok @screen:trip.timeline and @screen:trip.timeline#add\n"+
			"bad @screen:trip.timeline#nope and @screen:ghost.screen and @screen:ghost#add\n"))
	res := lintFS(t, m)
	got := only(res, "ref-unresolved")
	require.Len(t, got, 3)
	assert.Equal(t, 13, got[0].Line)
	var msgs []string
	for _, d := range got {
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@screen:trip.timeline#nope does not resolve: screen trip.timeline has no region #nope",
		"@screen:ghost.screen does not resolve: there is no screen ghost.screen",
		"@screen:ghost#add does not resolve: there is no screen ghost",
	}, msgs)
	assert.Empty(t, only(res, "sibling-unchecked"), "screens are checked, not unchecked")
}

func TestWidgetRefResolves(t *testing.T) {
	m := starboard(clean())
	m["docs/flows/screens.yaml"] = append(m["docs/flows/screens.yaml"],
		"widgets:\n  price-card:\n    title: Price card\n    layout:\n      - region: card\n        children:\n          - {region: choose}\n"...)
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar",
		"ok @widget:price-card and @widget:price-card#choose\n"+
			"bad @widget:price-card#nope and @widget:ghost and @screen:price-card\n"))
	res := lintFS(t, m)
	var msgs []string
	for _, d := range only(res, "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@widget:price-card#nope does not resolve: widget price-card has no region #nope",
		"@widget:ghost does not resolve: there is no widget ghost in Starboard's docs/flows/screens.yaml",
		"@screen:price-card does not resolve: there is no screen price-card",
	}, msgs)
	assert.Empty(t, only(res, "sibling-unchecked"))
}

func TestSiblingUncheckedCountsWidgets(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@screen:x.y @widget:price-card\n"))
	res := lintFS(t, m)
	got := only(res, "sibling-unchecked")
	require.Len(t, got, 1)
	assert.Equal(t, "2 @screen/@widget refs unchecked (no starboard.yaml)", got[0].Message)
	assert.Equal(t, "starboard", got[0].Subject)
	assert.Equal(t, 2, row(t, res, "sibling-unchecked").Examined)
}

func TestSiblingUncheckedIsInfoOnce(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar",
		"@component:a @component:b @token:c @screen:x.y @screen:x.z#r\n"))
	res := lintFS(t, m)
	got := only(res, "sibling-unchecked")
	require.Len(t, got, 2)
	assert.Equal(t, "2 @screen refs unchecked (no starboard.yaml)", got[0].Message)
	assert.Equal(t, "3 @component/@token refs unchecked (no airframe.yaml)", got[1].Message)
	for _, d := range got {
		assert.Equal(t, diag.Info, d.Severity)
		assert.Empty(t, d.File)
	}
	assert.Zero(t, res.Errors)
	assert.Empty(t, only(res, "ref-unresolved"))
	assert.Equal(t, 5, row(t, res, "sibling-unchecked").Examined)
}

func TestSiblingUncheckedWithSiblingConfigs(t *testing.T) {
	m := clean()
	m["airframe.yaml"] = []byte("content: ../x\n")
	m["starboard.yaml"] = []byte("content: docs/flows\n") // no screens.yaml
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@component:a @token:c @screen:x.y\n"))
	got := only(lintFS(t, m), "sibling-unchecked")
	require.Len(t, got, 2)
	assert.Equal(t, "1 @screen refs unchecked (no Starboard screens registry)", got[0].Message)
	assert.Equal(t, "2 @component/@token refs unchecked (airframe.yaml could not be read: content ../x must be a relative path inside the project)", got[1].Message)

	// No refs, no info.
	assert.Empty(t, only(lintFS(t, clean()), "sibling-unchecked"))
}

func TestSiblingUncheckedIsConfigurable(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    sibling-unchecked: off\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@component:a\n"))
	res := lintFS(t, m)
	assert.Empty(t, only(res, "sibling-unchecked"))
	assert.Equal(t, "off in lint.rules", row(t, res, "sibling-unchecked").Skipped)
}

func TestFrameUnresolved(t *testing.T) {
	m := clean()
	m["docs/design/evidence/manifest.yaml"] = []byte("frames:\n  - id: f-1\n    sha256: " + strings.Repeat("a", 64) + "\n    mime: image/png\n    platform: web\n    pass: \"001\"\n    bytes: 1\n    width: 1\n    height: 1\n    commit: abc\n")
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar]\nframes: [f-1, f-2]\n", "@evidence:f-1 @evidence:f-3\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "---\nBody.", "amendments:\n  - date: 2026-11-01\n    summary: S\n    by: the owner\n    change: answer\n    replaces: none\n    evidence: [f-1, f-4]\n---\nBody.", 1))
	res := lintFS(t, m)
	require.Empty(t, only(res, "schema-invalid"))
	got := only(res, "frame-unresolved")
	require.Len(t, got, 2)
	assert.Equal(t, "docs/design/defects/D-1.md", got[0].File)
	assert.Equal(t, "frames[1]", got[0].Path)
	assert.Equal(t, 6, got[0].Line)
	assert.Contains(t, got[0].Message, "f-2")
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[1].File)
	assert.Equal(t, "amendments[0].evidence[1]", got[1].Path)
	assert.Contains(t, got[1].Message, "f-4")
	// the body @evidence ref is ref-unresolved's, and f-3 is the only miss.
	ru := only(res, "ref-unresolved")
	require.Len(t, ru, 1)
	assert.Contains(t, ru[0].Message, "@evidence:f-3")
	assert.Equal(t, 4, row(t, res, "frame-unresolved").Examined, "f-1 and f-2 in the defect, f-1 and f-4 in the amendment")
}

func TestDefectRulingMissing(t *testing.T) {
	m := clean()
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "", "")
	m["docs/design/defects/D-2.md"] = defectFile("D-2", "class: unruled\n", "")
	m["docs/design/defects/D-3.md"] = defectFile("D-3", "rulings: [tab-bar]\n", "")
	res := lintFS(t, m)
	got := only(res, "defect-ruling-missing")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/defects/D-1.md", got[0].File)
	assert.Equal(t, 2, got[0].Line)
	assert.Equal(t, 3, row(t, res, "defect-ruling-missing").Examined)
}

func TestUnruledWithoutStub(t *testing.T) {
	m := clean()
	m["docs/design/rulings/stub.md"] = []byte(strings.Replace(ruling("stub", "Stub"), "status: ruled", "status: proposed", 1))
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "class: unruled\n", "")
	m["docs/design/defects/D-2.md"] = defectFile("D-2", "class: unruled\nrulings: [tab-bar]\n", "")
	m["docs/design/defects/D-3.md"] = defectFile("D-3", "class: unruled\nrulings: [stub]\n", "")
	m["docs/design/defects/D-4.md"] = defectFile("D-4", "class: unseen\nrulings: [tab-bar]\n", "")
	res := lintFS(t, m)
	got := only(res, "unruled-without-stub")
	require.Len(t, got, 2)
	assert.Equal(t, "docs/design/defects/D-1.md", got[0].File)
	assert.Equal(t, "docs/design/defects/D-2.md", got[1].File)
	assert.Equal(t, 3, row(t, res, "unruled-without-stub").Examined)
}

// An unruled defect is closed by an amendment that answers its stub, so the
// stub is ruled by then: a closed defect may cite its ruling at any status,
// but must still cite one that exists.
func TestUnruledWithoutStubClosed(t *testing.T) {
	m := clean()
	closed := func(id, extra string) []byte {
		return []byte(strings.Replace(string(defectFile(id, extra, "")), "status: open", "status: closed", 1))
	}
	m["docs/design/defects/D-1.md"] = closed("D-1", "class: unruled\nrulings: [tab-bar]\n")
	m["docs/design/defects/D-2.md"] = closed("D-2", "class: unruled\n")
	m["docs/design/defects/D-3.md"] = closed("D-3", "class: unruled\nrulings: [gone]\n")
	res := lintFS(t, m)
	got := only(res, "unruled-without-stub")
	require.Len(t, got, 2)
	assert.Equal(t, "docs/design/defects/D-2.md", got[0].File)
	assert.Equal(t, "docs/design/defects/D-3.md", got[1].File)
}

func TestRulingRetiredReferenced(t *testing.T) {
	m := clean()
	m["docs/design/rulings/old.md"] = []byte(strings.Replace(ruling("old", "Old"), "status: ruled", "status: retired", 1))
	m["docs/design/rulings/gone.md"] = []byte(strings.Replace(strings.Replace(ruling("gone", "Gone"), "status: ruled", "status: superseded\nsupersededBy: tab-bar", 1), "Body.", "mentions @ruling:old\n", 1))
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "uses @ruling:old twice @ruling:old and @ruling:gone\n"))
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [old, tab-bar]\n", "")
	m["docs/design/passes/001-x/pass.md"] = []byte("---\nid: \"001\"\ntitle: T\ndate: 2026-11-01\nstatus: open\nrulings: [gone]\n---\n")
	res := lintFS(t, m)
	got := only(res, "ruling-retired-referenced")
	type f struct {
		file string
		line int
		msg  string
	}
	var have []f
	for _, d := range got {
		assert.Equal(t, diag.Warn, d.Severity)
		have = append(have, f{d.File, d.Line, d.Message})
	}
	assert.ElementsMatch(t, []f{
		{"docs/design/rulings/tab-bar.md", 12, "cites ruling old, which is retired"},
		{"docs/design/rulings/tab-bar.md", 12, "cites ruling gone, which is superseded"},
		{"docs/design/defects/D-1.md", 5, "cites ruling old, which is retired"},
		{"docs/design/passes/001-x/pass.md", 6, "cites ruling gone, which is superseded"},
	}, have)

	m["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    ruling-retired-referenced: off\n")
	assert.Empty(t, only(lintFS(t, m), "ruling-retired-referenced"))
}

func TestPrimerLineWithoutDefect(t *testing.T) {
	m := clean()
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar]\nowes:\n  - kind: primer\n    ref: {platform: web, line: ok}\n  - kind: primer\n    ref: {platform: ios, line: other}\n", "")
	m["docs/design/primers/web.md"] = []byte("---\nplatform: web\nlines:\n" +
		"  - {id: ok, wrong: a, right: b, defect: D-1}\n" +
		"  - {id: nodefect, wrong: a, right: b}\n" +
		"  - {id: ghost, wrong: a, right: b, defect: D-9}\n" +
		"  - {id: unowed, wrong: a, right: b, defect: D-1}\n" +
		"  - {id: other, wrong: a, right: b, defect: D-1}\n---\n")
	res := lintFS(t, m)
	got := only(res, "primer-line-without-defect")
	require.Len(t, got, 4)
	assert.Equal(t, 5, got[0].Line)
	assert.Equal(t, "lines[1]", got[0].Path)
	assert.Contains(t, got[0].Message, "nodefect")
	assert.Contains(t, got[0].Message, "names no defect")
	assert.Contains(t, got[1].Message, "D-9 does not resolve")
	assert.Equal(t, "lines[2].defect", got[1].Path)
	assert.Contains(t, got[2].Message, "D-1 does not owe web line unowed")
	assert.Contains(t, got[3].Message, "D-1 does not owe web line other")
	assert.Equal(t, 5, row(t, res, "primer-line-without-defect").Examined)
}

func TestCellPlatformUnknown(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "  ios: i\n", "  ios: i\n  tv: t\n", 1))
	res := lintFS(t, m)
	got := only(res, "cell-platform-unknown")
	require.Len(t, got, 1)
	assert.Equal(t, "cells.tv", got[0].Path)
	assert.Equal(t, 9, got[0].Line)
	assert.Contains(t, got[0].Message, "tv is not a platform in gantry.yaml")
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, 3, row(t, res, "cell-platform-unknown").Examined)
}

func TestRefsRungRegistered(t *testing.T) {
	var ids []string
	for _, r := range Rules() {
		if r.Rung == diag.RungRefs {
			ids = append(ids, r.ID)
		}
	}
	assert.Subset(t, ids, []string{
		"cell-platform-unknown", citationScanFailed, citationUnresolved, "defect-ruling-missing", "frame-unresolved", primerLineDrift, "primer-line-without-defect",
		"ref-unresolved", "ruling-retired-referenced", "sibling-unchecked", "sibling-unreadable", "unruled-without-stub",
	})
}

// amended is cleanRuling with one amendment whose replaces line is replaces.
func amended(id, replaces string) []byte {
	return []byte(strings.Replace(ruling(id, "N "+id), "---\nBody.", "amendments:\n  - date: 2026-11-01\n    summary: S\n    by: the owner\n    change: answer\n    replaces: "+replaces+"\n---\nBody.", 1))
}

func TestAmendmentReplacesRulingMustResolve(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = amended("tab-bar", "{ruling: ghost, pass: \"034\"}")
	got := only(lintFS(t, m), "ref-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[0].File)
	assert.Equal(t, "amendments[0].replaces.ruling", got[0].Path)
	assert.Equal(t, 16, got[0].Line)
	assert.Contains(t, got[0].Message, "@ruling:ghost")

	for _, ok := range []string{"{ruling: tab-bar, pass: \"034\"}", "none"} {
		m["docs/design/rulings/tab-bar.md"] = amended("tab-bar", ok)
		res := lintFS(t, m)
		assert.Empty(t, only(res, "schema-invalid"), ok)
		assert.Empty(t, only(res, "ref-unresolved"), ok)
	}
}

func TestAmendmentReplacesSupersededIsNotRetiredReferenced(t *testing.T) {
	m := clean()
	m["docs/design/rulings/old.md"] = []byte(strings.Replace(ruling("old", "Old"), "status: ruled", "status: superseded\nsupersededBy: tab-bar", 1))
	m["docs/design/rulings/tab-bar.md"] = amended("tab-bar", "{ruling: old, pass: \"034\"}")
	res := lintFS(t, m)
	assert.Empty(t, only(res, "schema-invalid"))
	assert.Empty(t, only(res, "ref-unresolved"))
	assert.Empty(t, only(res, "ruling-retired-referenced"))
}

// References in front-matter prose are checked like references in a body:
// ruling cells (plain and per-app), profile fields, amendment summaries,
// primer lines, and defect and pass titles.
func TestRefUnresolvedInFrontMatterProse(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(`---
id: tab-bar
noun: Tab bar
status: ruled
owner: split
cells:
  web: "n/a: uses @ruling:mobile-shell"
  ios: {default: "see @ruling:tab-bar", apps: {slides: "like D-77"}}
assertions:
  - {kind: ui-test, ref: T.a, platform: ios}
amendments:
  - {date: 2026-11-02, pass: "001", by: o, summary: "follows @ruling:gone-amend", change: answer, replaces: none}
---
Body.
`)
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar]\n", "x\n")
	m["docs/design/defects/D-1.md"] = []byte(strings.Replace(string(m["docs/design/defects/D-1.md"]), "title: T", "title: breaks @ruling:gone-title", 1))
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\nlines:\n  - {id: l1, wrong: \"x\", right: \"see @ruling:gone-primer\", reference: r, why: w, defect: D-1}\n---\n")
	res := lintFS(t, m)
	type f struct {
		file, path string
		line       int
		msg        string
	}
	var have []f
	for _, d := range only(res, "ref-unresolved") {
		have = append(have, f{d.File, d.Path, d.Line, d.Message})
	}
	assert.ElementsMatch(t, []f{
		{"docs/design/rulings/tab-bar.md", "cells.web", 7, "@ruling:mobile-shell does not resolve: there is no ruling mobile-shell"},
		{"docs/design/rulings/tab-bar.md", "cells.ios.apps.slides", 8, "@defect:D-77 does not resolve: there is no defect D-77"},
		{"docs/design/rulings/tab-bar.md", "amendments[0].summary", 12, "@ruling:gone-amend does not resolve: there is no ruling gone-amend"},
		{"docs/design/defects/D-1.md", "title", 3, "@ruling:gone-title does not resolve: there is no ruling gone-title"},
		{"docs/design/primers/ios.md", "lines[0].right", 4, "@ruling:gone-primer does not resolve: there is no ruling gone-primer"},
	}, have)
}

// airframeTree is clean() with an Airframe design system under ds (default
// design-system) and body as the tab-bar ruling's prose.
func airframeTree(body string, files map[string]string) project.MemFS {
	m := clean()
	m["airframe.yaml"] = []byte("version: 1\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", body))
	for k, v := range files {
		m[k] = []byte(v)
	}
	return m
}

func TestTokenRefsResolve(t *testing.T) {
	m := airframeTree("@token:gray-50 @token:gray.50 @token:Gray-50 @token:gray @token:space-sm @token:nope.x\n", map[string]string{ //nolint:gosec // design tokens, not credentials
		"design-system/base.tokens.json":        `{"gray": {"50": {"$value": "#fff"}}, "space": {"sm": {"$value": "4px"}}}`,
		"design-system/themes/dark.tokens.json": `{"gray": {"50": {"$value": "#000"}}}`,
	})
	res := lintFS(t, m)
	var msgs []string
	for _, d := range only(res, "ref-unresolved") {
		assert.Equal(t, diag.Error, d.Severity)
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@token:gray.50 does not resolve: there is no token gray.50 in Airframe's design-system; did you mean @token:gray-50?",
		"@token:Gray-50 does not resolve: there is no token Gray-50 in Airframe's design-system",
		"@token:gray does not resolve: there is no token gray in Airframe's design-system",
		"@token:nope.x does not resolve: there is no token nope.x in Airframe's design-system",
	}, msgs, "only Airframe's hyphenated name resolves, and names are case-sensitive")
	assert.Empty(t, only(res, "sibling-unchecked"))
}

func TestTokenRefsResolveAgainstTheLock(t *testing.T) {
	m := airframeTree("@token:ink @token:accent @token:brand @token:nope\n", map[string]string{ //nolint:gosec // design tokens, not credentials
		"design-system/app.tokens.json": `{"brand": {"$value": "#00f"}}`,
		"airframe.lock.json": `{"version": 1, "extends": {"name": "reef-ui"}, "tokens": [
  {"name": "accent", "type": "color", "tier": "semantic"},
  {"name": "ink", "type": "color", "tier": "semantic", "retired": true}]}`,
	})
	res := lintFS(t, m)
	var msgs []string
	for _, d := range only(res, "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.Equal(t, []string{"@token:nope does not resolve: there is no token nope in Airframe's design-system"}, msgs,
		"base tokens the lock lists resolve, as the app's own do")
}

func TestComponentRefsResolveAgainstTheLock(t *testing.T) {
	m := airframeTree("@component:button @component:card @component:nope\n", map[string]string{
		"design-system/components/card.yaml": "id: card\n",
		"airframe.lock.json":                 `{"version": 1, "extends": {"name": "reef-ui"}, "tokens": [], "components": ["button"]}`,
	})
	var msgs []string
	for _, d := range only(lintFS(t, m), "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.Equal(t, []string{"@component:nope does not resolve: there is no component nope in Airframe's design-system"}, msgs,
		"base components the lock lists resolve, as the app's own do")
}

func TestUnreadableAirframeFilesAreNamedInTheFinding(t *testing.T) {
	m := airframeTree("@token:a @component:b\n", map[string]string{ //nolint:gosec // design tokens, not credentials
		"design-system/a.tokens.json": `{"a": `,
	})
	var msgs []string
	for _, d := range only(lintFS(t, m), "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@token:a does not resolve: there is no token a in Airframe's design-system (1 Airframe file unreadable)",
		"@component:b does not resolve: there is no component b in Airframe's design-system (1 Airframe file unreadable)",
	}, msgs)
}

func TestComponentRefsResolve(t *testing.T) {
	m := airframeTree("@component:card @component:Card @component:ghost\n", map[string]string{
		"design-system/components/card.yaml": "id: other\n",
	})
	var msgs []string
	res := lintFS(t, m)
	for _, d := range only(res, "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@component:Card does not resolve: there is no component Card in Airframe's design-system",
		"@component:ghost does not resolve: there is no component ghost in Airframe's design-system",
	}, msgs)
	assert.Empty(t, only(res, "sibling-unchecked"))

	// airframe.yaml and no component directory: the reader ran and found none.
	res = lintFS(t, airframeTree("@component:card @token:a\n", nil))
	assert.Len(t, only(res, "ref-unresolved"), 2, "unknown, not unchecked")
	assert.Empty(t, only(res, "sibling-unchecked"))

	// A named content directory is named in the finding.
	m = airframeTree("@component:card\n", map[string]string{"airframe.yaml": "content: ui/ds\n"})
	got := only(lintFS(t, m), "ref-unresolved")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "in Airframe's ui/ds")
}

func TestAirframeUncheckedReasons(t *testing.T) {
	res := lintFS(t, airframeTree("@token:a @component:b\n", map[string]string{"airframe.yaml": "content: [\n"}))
	got := only(res, "sibling-unchecked")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "2 @component/@token refs unchecked (airframe.yaml could not be read: ")
	assert.NotContains(t, got[0].Message, "reader not available")
	assert.Empty(t, only(res, "ref-unresolved"))

	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@token:a\n"))
	got = only(lintFS(t, m), "sibling-unchecked")
	require.Len(t, got, 1)
	assert.Equal(t, "1 @component/@token refs unchecked (no airframe.yaml)", got[0].Message)
}

func TestMalformedAirframeFileLeavesItsNamesOut(t *testing.T) {
	m := airframeTree("@token:a @token:b\n", map[string]string{ //nolint:gosec // design tokens, not credentials
		"design-system/a.tokens.json": `{"a": {"$value": 1}}`,
		"design-system/b.tokens.json": `{"b": `,
	})
	res := lintFS(t, m)
	got := only(res, "ref-unresolved")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "@token:b")
	assert.Len(t, only(res, "sibling-unreadable"), 1)
}

func TestAirframeUnreadableCountsInWords(t *testing.T) {
	p := &project.Project{}
	assert.Empty(t, airframeUnreadable(p))
	p.Siblings.AirframeUnreadable = 1
	assert.Equal(t, " (1 Airframe file unreadable)", airframeUnreadable(p))
	p.Siblings.AirframeUnreadable = 3
	assert.Equal(t, " (3 Airframe files unreadable)", airframeUnreadable(p))
}

func TestSiblingUnlistedNamesAnUnlistedAirframeProject(t *testing.T) {
	m := clean()
	m["website/airframe.yaml"] = []byte("version: 1\n")
	m["node_modules/pkg/airframe.yaml"] = []byte("version: 1\n")
	m[".gantry/base/site/airframe.yaml"] = []byte("version: 1\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@component:site-button @token:accent\n"))
	res := lintFS(t, m)
	got := only(res, "sibling-unlisted")
	require.Len(t, got, 1)
	assert.Equal(t, diag.Warn, got[0].Severity)
	assert.Equal(t, "2 @component/@token refs go unchecked, but website/airframe.yaml is an Airframe project: add `airframe: [website]` to gantry.yaml", got[0].Message)
	assert.Equal(t, "airframe", got[0].Subject)
	assert.Len(t, only(res, "sibling-unchecked"), 1, "the info still counts them")
}

func TestSiblingUnlistedIsQuietWhenRefsAreChecked(t *testing.T) {
	m := clean()
	m["gantry.yaml"] = []byte(cleanConfig + "airframe: [website]\n")
	m["website/airframe.yaml"] = []byte("version: 1\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@component:site-button\n"))
	assert.Empty(t, only(lintFS(t, m), "sibling-unlisted"))

	// No Airframe project anywhere: the info alone.
	m = clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@component:site-button\n"))
	assert.Empty(t, only(lintFS(t, m), "sibling-unlisted"))
}

func TestScreenStateRefsResolve(t *testing.T) {
	m := starboard(clean())
	m["docs/flows/screens.yaml"] = []byte("screens:\n  cart.main:\n    states: [empty, filled]\n    layout:\n      - name: items\n  trip.timeline:\n    layout:\n      - name: add\n  odd.one:\n    states: {empty: 1}\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar",
		"ok @screen:cart.main~empty and @screen:cart.main~filled#items\n"+
			"bad @screen:cart.main~loading and @screen:trip.timeline~empty#add and @screen:odd.one~empty and @widget:price-card~open and @token:ink~dark\n"))
	var msgs []string
	for _, d := range only(lintFS(t, m), "ref-unresolved") {
		msgs = append(msgs, d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@screen:cart.main~loading does not resolve: screen cart.main has no state ~loading; its states are empty, filled",
		"@screen:trip.timeline~empty#add does not resolve: screen trip.timeline has no state ~empty; it lists no states",
		"@screen:odd.one~empty does not resolve: screen odd.one has no state ~empty; it lists no states",
		"@widget:price-card~open does not resolve: only a @screen reference names a state, and this @widget names ~open",
	}, msgs, "a @token ref with a state is unchecked here: no airframe.yaml")
}

func TestRulingMotionTokensResolve(t *testing.T) {
	m := airframeTree("Body.\n", map[string]string{ //nolint:gosec // design tokens, not credentials
		"design-system/base.tokens.json": `{"sheet": {"enter": {"$type": "transition", "$value": {}}}}`,
	})
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "assertions:", "motion: [sheet-enter, sheet-exit]\nassertions:", 1))
	got := only(lintFS(t, m), "ref-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, "motion[1]", got[0].Path)
	assert.Equal(t, 9, got[0].Line)
	assert.Equal(t, "@token:sheet-exit does not resolve: there is no token sheet-exit in Airframe's design-system", got[0].Message)
}

func TestFigmaCitationsAndKnownFiles(t *testing.T) {
	m := starboard(clean())
	m["gantry.yaml"] = []byte(cleanConfig + "figma:\n  files: [KnownKey]\n")
	m["docs/flows/screens.yaml"] = []byte("screens:\n  trip.timeline:\n    comp: comps/timeline.png\n    layout:\n      - name: add\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(withBody("tab-bar", "See @figma:OtherKey/09:10 and @figma:KnownKey/missing. `@figma:ignored/1:2`\n"), "assertions:", `design:
  - https://www.figma.com/design/KnownKey/Plans?node-id=01-002
  - "@screen:trip.timeline"
  - "@figma:OtherKey/3:4"
  - "@figma:KnownKey/1:bad"
  - "@screen:ghost"
refs:
  - https://figma.com/file/KnownKey?node-id=5-6
  - "@figma:KnownKey/7:8"
assertions:`, 1))
	res := lintFS(t, m)
	assert.Empty(t, only(res, "schema-invalid"))
	missing := only(res, "ref-unresolved")
	require.Len(t, missing, 3, "%v", missing)
	assert.Contains(t, missing[0].Message+missing[1].Message+missing[2].Message, "@screen:ghost")
	assert.Contains(t, missing[0].Message+missing[1].Message+missing[2].Message, "@figma:KnownKey/1:bad")
	assert.Contains(t, missing[0].Message+missing[1].Message+missing[2].Message, "@figma:KnownKey/missing")
	unknown := only(res, "figma-file-unknown")
	require.Len(t, unknown, 2, "%v", unknown)
	for _, d := range unknown {
		assert.Equal(t, diag.Info, d.Severity)
		assert.Contains(t, d.Message, "OtherKey")
	}
	assert.Equal(t, 5, row(t, res, "figma-file-unknown").Examined)
	m["gantry.yaml"] = []byte(cleanConfig)
	assert.Empty(t, only(lintFS(t, m), "figma-file-unknown"))
}

func TestMalformedFigmaURLInDesignIsRedacted(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "assertions:", `design:
  - https://fixture-private-value@www.figma.com/design/Key?node-id=1-2
  - "@ruling:tab-bar"
assertions:`, 1))
	res := lintFS(t, m)
	missing := only(res, "ref-unresolved")
	require.Len(t, missing, 2)
	for _, d := range missing {
		assert.NotContains(t, d.Message, "fixture-private-value")
		assert.Contains(t, d.Path, "design[")
	}
}

func TestFollowingFigmaURLDoesNotHideRecordCitation(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "assertions:", `refs:
  - "https://figma.com/design/Key?node-id=1-2&t=compare @ruling:missing before shipping"
assertions:`, 1))
	missing := only(lintFS(t, m), "ref-unresolved")
	require.Len(t, missing, 1)
	assert.Contains(t, missing[0].Message, "@ruling:missing")
}

func TestPenpotCitationsUseTheConfiguredInstanceWithoutLeakingInput(t *testing.T) {
	m := clean()
	const file = "12345678-1234-1234-1234-123456789abc"
	const page = "23456789-1234-1234-1234-123456789abc"
	const shape = "3456789a-1234-1234-1234-123456789abc"
	const other = "456789ab-1234-1234-1234-123456789abc"
	const base = "https://design.example.test:8443"
	m["gantry.yaml"] = []byte(cleanConfig + "penpot:\n  baseUrl: " + base + "\n  files: [" + file + "]\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(withBody("tab-bar", "See @penpot:"+other+"/"+shape+" and @penpot:bad/fixture-private.\n"), "assertions:", "design:\n  - "+base+"/?screen=workspace&file-id="+file+"&page-id="+page+"&board-id="+shape+"\n  - "+base+"/?screen=workspace&file-id="+file+"&board-id="+shape+"&token=fixture-private\n  - \"@penpot:"+file+"/"+shape+"\"\nassertions:", 1))
	res := lintFS(t, m)
	require.Empty(t, only(res, "schema-invalid"))
	missing := only(res, "ref-unresolved")
	require.Len(t, missing, 2, "%v", missing)
	for _, d := range missing {
		assert.NotContains(t, d.Message, "fixture-private")
	}
	unknown := only(res, "penpot-file-unknown")
	require.Len(t, unknown, 1)
	assert.Equal(t, diag.Info, unknown[0].Severity)
	assert.Contains(t, unknown[0].Message, other)
}
