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
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/symbols"
)

// assertConfig is a formatted gantry.yaml with test globs for macos and ios,
// a web platform with none, and one gate that declares a check.
const assertConfig = `version: 1
platforms:
  macos:
    tests: ["mac/**/*.swift"]
  ios:
    tests: ["ios/**/*.swift"]
  web: {}
apps: [slides]
gates:
  chrome:
    run: ./gate.sh
    checks: [pattern-has-row]
`

// assertRuling is a ruling with the given status, cells (indented lines) and
// assertions (a front-matter block); the id line is line 2.
func assertRuling(status, cells, assertions string) []byte {
	return []byte("---\nid: tab-bar\nnoun: Tab bar\nstatus: " + status + "\nowner: split\ncells:\n" + cells + assertions + "---\nBody.\n")
}

const bothCells = "  macos: m\n  ios: i\n  web: \"n/a: no\"\n"

// assertFS is a project with the two test files and the ruling.
func assertFS(config string, ruling []byte) project.MemFS {
	return project.MemFS{
		"gantry.yaml":                    []byte(config),
		"docs/design/rulings/tab-bar.md": ruling,
		"mac/RailTests.swift":            []byte("class RailMacTests { func testMacOnly() {} }\n"),
		"ios/RailTests.swift":            []byte("class RailIOSTests { func testPlacesLeads() {} }\n"),
	}
}

// lintWithSymbols lints fsys with a symbol index built from its globs.
func lintWithSymbols(t *testing.T, fsys project.MemFS) Result {
	t.Helper()
	p, ds := load(t, fsys)
	globs := map[string][]string{}
	for name, pf := range p.Config.Platforms {
		globs[name] = pf.Tests
	}
	if p.Config.Core != nil {
		globs["core"] = p.Config.Core.Tests
	}
	idx, err := symbols.Build(fsys, globs)
	require.NoError(t, err)
	return Run(p, ds, Options{Symbols: idx})
}

func assertionList(items ...string) string {
	return "assertions:\n  - " + strings.Join(items, "\n  - ") + "\n"
}

func TestAssertionResolves(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}",
		"{kind: unit-test, ref: testMacOnly, platform: macos}",
		"{kind: geometry-fn, ref: RailMacTests.testMacOnly, platform: macos}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	assert.Empty(t, only(res, "assertion-unresolved"))
	assert.Equal(t, 3, row(t, res, "assertion-unresolved").Examined)
}

// Review Focus 4: a test that exists only under another platform's globs
// does not satisfy this platform's assertion.
func TestAssertionResolvesOnlyInItsPlatform(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailMacTests.testMacOnly, platform: ios}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	got := only(res, "assertion-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[0].File)
	assert.Equal(t, "assertions[0]", got[0].Path)
	assert.Equal(t, 11, got[0].Line)
	assert.Contains(t, got[0].Message, "RailMacTests.testMacOnly")
	assert.Contains(t, got[0].Message, "ios")
}

func TestAssertionOnAnyStatusAndInAmendments(t *testing.T) {
	src := "---\nid: tab-bar\nnoun: Tab bar\nstatus: proposed\nowner: split\nassertions:\n  - {kind: ui-test, ref: Gone.a, platform: ios}\n" +
		"amendments:\n  - date: 2026-11-01\n    pass: \"001\"\n    by: reviewer\n    summary: s\n    change: none\n    replaces: none\n    assertions:\n      - {kind: ui-test, ref: Gone.b, platform: ios}\n---\nBody.\n"
	res := lintWithSymbols(t, assertFS(assertConfig, []byte(src)))
	got := only(res, "assertion-unresolved")
	require.Len(t, got, 2)
	assert.Equal(t, "assertions[0]", got[0].Path)
	assert.Equal(t, "amendments[0].assertions[0]", got[1].Path)
	assert.Contains(t, got[1].Message, "Gone.b")
}

func TestAssertionPlatformProblems(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: A.b, platform: web}",
		"{kind: ui-test, ref: A.b, platform: windows}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	got := only(res, "assertion-unresolved")
	require.Len(t, got, 2)
	assert.Contains(t, got[0].Message, "web configures no test globs")
	assert.Contains(t, got[1].Message, "windows is not a configured platform")
}

func TestAssertionCore(t *testing.T) {
	a := assertionList("{kind: unit-test, ref: CoreTests::testCore, platform: core}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	got := only(res, "assertion-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, "no core: tests configured in gantry.yaml", got[0].Message)

	fsys := assertFS(assertConfig+"core:\n  tests: [\"core/**/*.rs\"]\n", assertRuling("ruled", bothCells, a))
	fsys["core/lib.rs"] = []byte("mod CoreTests {\n    #[test]\n    fn testCore() {}\n}\n")
	assert.Empty(t, only(lintWithSymbols(t, fsys), "assertion-unresolved"))
	fsys["core/lib.rs"] = []byte("fn nothing() {}\n")
	got = only(lintWithSymbols(t, fsys), "assertion-unresolved")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "core")
}

func TestGateCheckAssertion(t *testing.T) {
	good := assertionList("{kind: gate-check, ref: \"chrome#pattern-has-row\", platform: ios}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, good)))
	assert.Empty(t, only(res, "assertion-unresolved"))

	for ref, want := range map[string]string{
		"chrome#nope":     "gate chrome declares no check nope",
		"other#x":         "there is no gate other in gantry.yaml",
		"pattern-has-row": "a gate-check ref is <gate>#<check>",
		"#x":              "a gate-check ref is <gate>#<check>",
		"chrome#":         "a gate-check ref is <gate>#<check>",
	} {
		a := assertionList("{kind: gate-check, ref: \"" + ref + "\", platform: ios}")
		got := only(lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a))), "assertion-unresolved")
		require.Len(t, got, 1, ref)
		assert.Contains(t, got[0].Message, want, ref)
	}
}

func TestRulingAssertionMissing(t *testing.T) {
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, "assertions: []\n")))
	got := only(res, "ruling-assertion-missing")
	require.Len(t, got, 1)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[0].File)
	assert.Equal(t, 1, row(t, res, "ruling-assertion-missing").Examined)

	for _, st := range []string{"proposed", "retired", "superseded"} {
		res = lintWithSymbols(t, assertFS(assertConfig, assertRuling(st, bothCells, "assertions: []\n")))
		assert.Empty(t, only(res, "ruling-assertion-missing"), st)
		assert.Empty(t, only(res, "cell-unasserted"), st)
	}
}

func TestCellUnassertedWarn(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	got := only(res, "cell-unasserted")
	require.Len(t, got, 1, "macos has a cell and no assertion; web is n/a")
	assert.Equal(t, diag.Warn, got[0].Severity)
	assert.Equal(t, "cells.macos", got[0].Path)
	assert.Equal(t, 7, got[0].Line)
	assert.Contains(t, got[0].Message, "macos")
	assert.Equal(t, 3, row(t, res, "cell-unasserted").Examined)

	// A per-app cell that is not n/a is a ruled cell.
	cells := "  macos: {default: \"n/a: x\", apps: {slides: s}}\n  ios: i\n  web: \"n/a: x\"\n"
	src := string(assertRuling("ruled", cells, a))
	res = lintWithSymbols(t, assertFS(assertConfig, []byte(src)))
	assert.Len(t, only(res, "cell-unasserted"), 1, "macos varies by app and is unasserted")

	// An assertion in an amendment counts.
	src = strings.Replace(src, "---\nBody.", "amendments:\n  - date: 2026-11-01\n    pass: \"001\"\n    by: reviewer\n    summary: s\n    change: none\n    replaces: none\n    assertions:\n      - {kind: ui-test, ref: RailMacTests.testMacOnly, platform: macos}\n---\nBody.", 1)
	assert.Empty(t, only(lintWithSymbols(t, assertFS(assertConfig, []byte(src))), "cell-unasserted"))

	// A quality rule: lint.rules sets it.
	cfg := assertConfig + "lint:\n  rules:\n    cell-unasserted: off\n"
	res = lintWithSymbols(t, assertFS(cfg, assertRuling("ruled", bothCells, a)))
	assert.Empty(t, only(res, "cell-unasserted"))
	assert.Equal(t, skipOff, row(t, res, "cell-unasserted").Skipped)
}

func TestTestGlobsEmpty(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}")
	fsys := assertFS(assertConfig+"core:\n  tests: [\"core/**/*.rs\"]\n", assertRuling("ruled", bothCells, a))
	delete(fsys, "mac/RailTests.swift")
	got := only(lintWithSymbols(t, fsys), "test-globs-empty")
	require.Len(t, got, 2)
	assert.Equal(t, diag.Info, got[0].Severity)
	assert.Equal(t, "gantry.yaml", got[0].File)
	assert.Equal(t, "platforms.macos.tests[0]", got[0].Path)
	assert.Equal(t, 4, got[0].Line)
	assert.Contains(t, got[0].Message, `macos: no file matches "mac/**/*.swift"`)
	assert.Equal(t, "core.tests[0]", got[1].Path)
	assert.Contains(t, got[1].Message, `core: no file matches "core/**/*.rs"`)
	assert.Empty(t, only(lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a))), "test-globs-empty"))
}

func TestAssertionRulesSkippedWithoutIndex(t *testing.T) {
	res := lintFS(t, assertFS(assertConfig, assertRuling("ruled", bothCells, "assertions: []\n")))
	assert.Equal(t, "no test-symbol index", row(t, res, "assertion-unresolved").Skipped)
	assert.Equal(t, "no test-symbol index", row(t, res, "test-globs-empty").Skipped)
	assert.Empty(t, row(t, res, "ruling-assertion-missing").Skipped)
	assert.Empty(t, row(t, res, "cell-unasserted").Skipped)
}

// An assertion of an unknown kind is schema-invalid's, which keeps the
// ruling from loading; were one to reach this rule it would be left alone.
func TestAssertionUnknownKindIgnored(t *testing.T) {
	fsys := assertFS(assertConfig, assertRuling("ruled", bothCells, assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}")))
	p, _ := load(t, fsys)
	r := p.Rulings["tab-bar"]
	r.Assertions = append(r.Assertions, records.Assertion{Kind: "bogus", Ref: "x", Platform: "ios"})
	got, examined := ruleAssertionUnresolved(p, &Context{Symbols: symbols.Index{"ios": {"RailIOSTests.testPlacesLeads": true}}})
	assert.Empty(t, got)
	assert.Equal(t, 1, examined)
}

// One omission, one finding: a ruled ruling with no assertions key gets
// ruling-assertion-missing and not ruling-field-missing.
func TestMissingAssertionsKeyReportedOnce(t *testing.T) {
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, "")))
	got := only(res, "ruling-assertion-missing")
	require.Len(t, got, 1)
	assert.Equal(t, 2, got[0].Line)
	assert.Empty(t, only(res, "ruling-field-missing"))
	assert.Equal(t, 1, row(t, res, "ruling-field-missing").Examined)
}

// rulings.required may spell the key as the ruling does, assertions: a
// ruling that has them is not missing a field, and one without them is
// reported once, by ruling-assertion-missing.
func TestRequiredAssertionsKeySpelledAsTheRulingDoes(t *testing.T) {
	cfg := assertConfig + "rulings:\n  required: [noun, owner, cells, assertions]\n"
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}")
	res := lintWithSymbols(t, assertFS(cfg, assertRuling("ruled", bothCells, a)))
	assert.Empty(t, only(res, "ruling-field-missing"))
	assert.Empty(t, only(res, "schema-invalid"))

	res = lintWithSymbols(t, assertFS(cfg, assertRuling("ruled", bothCells, "")))
	assert.Len(t, only(res, "ruling-assertion-missing"), 1)
	assert.Empty(t, only(res, "ruling-field-missing"))
}

func TestAssertionResolvesALoopTitle(t *testing.T) {
	cfg := strings.Replace(assertConfig, "  web: {}\n", "  web:\n    tests: [\"web/**/*.ts\"]\n", 1)
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}",
		"{kind: ui-test, ref: \"the rail reads in dark\", platform: web}",
		"{kind: ui-test, ref: \"the rail reads in sepia mode\", platform: web}")
	fsys := assertFS(cfg, assertRuling("ruled", bothCells, a))
	fsys["web/rail.spec.ts"] = []byte("for (const s of [\"light\", \"dark\"]) {\n  test(`the rail reads in ${s}`, () => {});\n}\n")
	got := only(lintWithSymbols(t, fsys), "assertion-unresolved")
	require.Len(t, got, 0, "${s} stands for any text (gantry cannot know the loop's values), so both refs name the loop's test")

	fsys["web/rail.spec.ts"] = []byte("test(`the rail reads in light`, () => {});\n")
	got = only(lintWithSymbols(t, fsys), "assertion-unresolved")
	require.Len(t, got, 2, "a plain title matches only itself")
}

// baseModeConfig is a base: its platforms have no tests, and it has no core
// or gates.
const baseModeConfig = `version: 1
base: true
platforms:
  macos: {}
  ios: {}
  web: {}
`

// In a base, an assertion is checked for its shape and left for the apps
// that extend the base to resolve; the tally says so. Every other rule runs.
func TestAssertionInABaseIsCheckedForShapeOnly(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testNowhere, platform: ios}",
		"{kind: unit-test, ref: anything at all, platform: macos}",
		"{kind: unit-test, ref: CoreTests::testCore, platform: core}",
		"{kind: gate-check, ref: \"chrome#grey\", platform: ios}")
	res := lintWithSymbols(t, assertFS(baseModeConfig, assertRuling("ruled", bothCells, a)))
	assert.Empty(t, only(res, "assertion-unresolved"))
	r := row(t, res, "assertion-unresolved")
	assert.Equal(t, 4, r.Examined)
	assert.Empty(t, r.Skipped)
	assert.Equal(t, baseNote, r.Note)

	// Other rules still run: a ruled ruling with no assertion is still one.
	res = lintWithSymbols(t, assertFS(baseModeConfig, assertRuling("ruled", bothCells, "")))
	assert.Len(t, only(res, "ruling-assertion-missing"), 1)
}

func TestAssertionInABaseWithABadShape(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: A.b, platform: windows}",
		"{kind: gate-check, ref: \"pattern-has-row\", platform: ios}",
		"{kind: gate-check, ref: \"#x\", platform: ios}")
	am := "amendments:\n  - date: 2026-11-01\n    pass: \"001\"\n    by: reviewer\n    summary: s\n    change: none\n    replaces: none\n    assertions:\n      - {kind: unit-test, ref: t, platform: tvos}\n"
	res := lintWithSymbols(t, assertFS(baseModeConfig, assertRuling("ruled", bothCells, a+am)))
	got := only(res, "assertion-unresolved")
	require.Len(t, got, 4)
	assert.Equal(t, diag.Error, got[0].Severity)
	paths := map[string]string{}
	for _, d := range got {
		paths[d.Path] = d.Message
	}
	assert.Contains(t, paths["assertions[0]"], "windows is not a configured platform")
	assert.Contains(t, paths["assertions[1]"], "a gate-check ref is <gate>#<check>")
	assert.Contains(t, paths["assertions[2]"], "a gate-check ref is <gate>#<check>")
	assert.Contains(t, paths["amendments[0].assertions[0]"], "tvos is not a configured platform")
}

// An app carries no note.
func TestAssertionNoteOnlyInABase(t *testing.T) {
	a := assertionList("{kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}")
	res := lintWithSymbols(t, assertFS(assertConfig, assertRuling("ruled", bothCells, a)))
	assert.Empty(t, row(t, res, "assertion-unresolved").Note)
}

func TestInteractionUnassertedReportsShippedInteractionsNoRulingCites(t *testing.T) {
	m := starboard(clean())
	m["docs/flows/screens.yaml"] = []byte(`screens:
  cart.main:
    states: [empty, filled]
    layout:
      - region: items
        on:
          - {trigger: swipe-left, action: reveal, target: remove}
          - {trigger: long-press, action: open, to: item.menu}
        item:
          region: card
          on: [{trigger: "key:delete", action: set-state, state: empty}]
        children:
          - {region: remove, on: [{trigger: hover, action: toggle}]}
      - {region: beta, status: proposed, on: [{trigger: tap, action: toggle}]}
      - {region: plain}
    layouts:
      wide:
        - region: items
          on: [{trigger: swipe-left, action: reveal, target: remove}, {trigger: drag, action: toggle}]
  item.menu:
    status: proposed
    layout:
      - {region: x, on: [{trigger: tap, action: dismiss}]}
  cited.one:
    status: {web: shipped, ios: proposed}
    layout:
      - {region: go, on: [{trigger: "after:5s", action: back}]}
`)
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "Swipe @screen:cart.main~filled#remove and @screen:cited.one#go.\n"))
	m["docs/design/rulings/old.md"] = []byte(strings.Replace(withBody("old", "Was @screen:cart.main#card.\n"), "status: ruled", "status: retired", 1))
	m["docs/design/defects/D-1.md"] = defectFile("D-1", "rulings: [tab-bar]\n", "A defect citing @screen:cart.main#items is not a ruling.\n")
	got := only(lintFS(t, m), "interaction-unasserted")
	var msgs []string
	for _, d := range got {
		assert.Equal(t, "docs/flows/screens.yaml", d.File)
		assert.Equal(t, "screens.cart.main", d.Path)
		msgs = append(msgs, d.Subject+": "+d.Message)
	}
	assert.ElementsMatch(t, []string{
		"@screen:cart.main#items: screen cart.main region items has shipped interactions (swipe-left, long-press, drag) that no ruling cites; say how they behave in a ruling that cites @screen:cart.main#items, with an assertion that holds it",
		"@screen:cart.main#card: screen cart.main region card has shipped interactions (key:delete) that no ruling cites; say how they behave in a ruling that cites @screen:cart.main#card, with an assertion that holds it",
	}, msgs, "a proposed screen or region, and a region a live ruling cites in any state, are not reported")
}

func TestInteractionUnassertedExaminesNothingWithoutInteractions(t *testing.T) {
	r := lintFS(t, starboard(clean()))
	assert.Empty(t, only(r, "interaction-unasserted"))
}
