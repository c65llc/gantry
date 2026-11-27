// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// specRuling is the design spec's section 6.3 ruling, verbatim.
const specRuling = `---
id: mobile-tab-bar
noun: Mobile tab bar
status: ruled            # proposed (a stub a surface may build behind) | ruled | superseded | retired
# supersededBy: <ruling-id>   # required when superseded: a DIFFERENT pattern replaced this one.
#                             # A change to the same pattern is an amendment, never a supersession.
#                             # the reference suite "Upheld" = an amendment with ` + "`change: none`" + `.
apps: all                # or a list from config ` + "`apps:`" + `; app-specific rulings say so here
owner: split
cells:                   # every configured platform; "n/a: <reason>" is legal, blank is not
  ios: "iOS 26+: app-drawn GlassEffectContainer — capsule of destinations, accent glass circle for New to its right"
  android: "…"
  web: "n/a: phone-width PWA uses the bottom bar of @ruling:mobile-shell"
  macos: "n/a: no compact width"
  windows: "n/a: no compact width"
  # a cell may vary by app instead of a separate ruling:
  # windows: { default: "…", apps: { slides: "…" } }
box: { compact: 54, standard: 54, relaxed: 54 }   # profile field (reference pattern box)
touch: 44
assertions:              # ≥1 per ruling (error); a ruled cell with none of its own is ` + "`cell-unasserted`" + ` (warn)
  - kind: ui-test        # ui-test | unit-test | gate-check | geometry-fn
    ref: SourcesRailIOSTests.testPlacesLeadsAndTheDestinationsAreInOrder
    platform: ios        # a configured platform, or ` + "`core`" + `
  # - { kind: gate-check, ref: "chrome#pattern-has-row", platform: web }
  # manual checklists and "inspected on device" are not assertions (pattern box line 9)
refs: ["@component:tab-bar", "@screen:edit.places"]
amendments:              # newest last; this replaces the ledger's prose amendments
  - date: 2026-09-15
    pass: "037"
    by: the owner
    summary: "New is a prominent control right of the pill; translucent accentInk at 0.7"
    replaces: { ruling: mobile-tab-bar, pass: "034", section: "Rule 4" }   # or ` + "`replaces: none`" + `
    change: answer       # answer | none (an "Upheld" ruling) | scope
    assertions: [ { kind: ui-test, ref: SourcesRailIOSTests.testPlacesLeadsAndTheDestinationsAreInOrder, platform: ios } ]
    evidence: [ "037-ios-01-places" ]
---
Why the row is shaped this way, in a few paragraphs at most. The ADR carries the long argument.
`

var profile = []string{"noun", "owner", "cells", "assertion", "box", "touch"}

func TestParseRulingSpecExample(t *testing.T) {
	r, ds := ParseRuling("rulings/mobile-tab-bar.md", []byte(specRuling), profile)
	require.Empty(t, ds)
	require.NotNil(t, r)
	assert.Equal(t, "mobile-tab-bar", r.ID)
	assert.Equal(t, "Mobile tab bar", r.Noun)
	assert.Equal(t, "ruled", r.Status)
	assert.Equal(t, "split", r.Owner)
	assert.Nil(t, r.Apps)
	assert.Equal(t, "rulings/mobile-tab-bar.md", r.File)
	assert.True(t, strings.HasPrefix(r.Cells["web"].Default, "n/a:"))
	assert.Len(t, r.Cells, 5)
	assert.Equal(t, "…", r.Cells["android"].Default)

	require.Len(t, r.Amendments, 1)
	am := r.Amendments[0]
	assert.Equal(t, Replaces{Ruling: "mobile-tab-bar", Pass: "034", Section: "Rule 4"}, am.Replaces)
	assert.Equal(t, "2026-09-15", am.Date)
	assert.Equal(t, "037", am.Pass)
	assert.Equal(t, "the owner", am.By)
	assert.Equal(t, "answer", am.Change)
	assert.Equal(t, []string{"037-ios-01-places"}, am.Evidence)
	assert.Equal(t, "ios", am.Assertions[0].Platform)

	require.Len(t, r.Assertions, 1)
	assert.Equal(t, "ui-test", r.Assertions[0].Kind)
	assert.Equal(t, "SourcesRailIOSTests.testPlacesLeadsAndTheDestinationsAreInOrder", r.Assertions[0].Ref)
	assert.Equal(t, []string{"@component:tab-bar", "@screen:edit.places"}, r.Refs)

	assert.Equal(t, map[string]any{"compact": 54, "standard": 54, "relaxed": 54}, r.Fields["box"])
	assert.Equal(t, 44, r.Fields["touch"])
	assert.Len(t, r.Fields, 2)
	assert.True(t, strings.HasPrefix(string(r.Body), "Why the row is shaped"))

	assert.Greater(t, r.Lines["cells.ios"], 0)
	assert.Equal(t, 11, r.Lines["cells.ios"])
	assert.Equal(t, 2, r.Lines["id"])
	assert.Equal(t, r.Lines["amendments[0].replaces"], r.Lines["amendments[0].change"]-1)
}

func TestParseRulingApps(t *testing.T) {
	r, ds := ParseRuling("r.md", []byte("---\nid: a\nstatus: ruled\napps: [slides, tasks]\n---\n"), nil)
	require.Empty(t, ds)
	assert.Equal(t, []string{"slides", "tasks"}, r.Apps)
	assert.Empty(t, r.Body)
}

func TestParseRulingPerAppCell(t *testing.T) {
	r, ds := ParseRuling("r.md", []byte(`---
id: a
status: ruled
cells:
  windows: { default: "x", apps: { slides: "y" } }
  web: plain
---
`), nil)
	require.Empty(t, ds)
	assert.Equal(t, "x", r.Cells["windows"].Default)
	assert.Equal(t, "y", r.Cells["windows"].Apps["slides"])
	assert.Equal(t, "plain", r.Cells["web"].Default)
	assert.Nil(t, r.Cells["web"].Apps)
}

func TestParseRulingReplacesNone(t *testing.T) {
	r, ds := ParseRuling("r.md", []byte(`---
id: a
status: ruled
amendments:
  - { date: 2026-01-02, summary: s, replaces: none, change: none }
  - { date: 2026-01-03, summary: t, change: scope }
---
`), nil)
	require.Empty(t, ds)
	assert.Equal(t, Replaces{None: true}, r.Amendments[0].Replaces)
	assert.Equal(t, Replaces{}, r.Amendments[1].Replaces)
}

func TestParseRulingSuperseded(t *testing.T) {
	r, ds := ParseRuling("r.md", []byte("---\nid: a\nstatus: superseded\nsupersededBy: b\n---\n"), nil)
	require.Empty(t, ds)
	assert.Equal(t, "b", r.SupersededBy)
}

func TestParseRulingBrokenFrontMatter(t *testing.T) {
	tests := []struct {
		name, src, rule string
	}{
		{"no fence", "id: a\nstatus: ruled\n", "frontmatter-invalid"},
		{"unclosed", "---\nid: a\nstatus: ruled\n", "frontmatter-invalid"},
		{"anchor and alias", "---\nid: &a x\nstatus: ruled\nnoun: *a\n---\n", "yaml-alias-not-allowed"},
	}
	for _, tt := range tests {
		r, ds := ParseRuling("r.md", []byte(tt.src), nil)
		assert.Nil(t, r, tt.name)
		require.Len(t, ds, 1, tt.name)
		assert.Equal(t, tt.rule, ds[0].Rule, tt.name)
		assert.Equal(t, "r.md", ds[0].File, tt.name)
		assert.Positive(t, ds[0].Line, tt.name)
	}
}

func TestParseRulingAliasReportsTheRest(t *testing.T) {
	_, ds := ParseRuling("r.md", []byte("---\nid: &a x\nstatus: ruled\nnoun: *a\n---\n"), nil)
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "anchors are not allowed (&a)")
	assert.Contains(t, ds[0].Message, "1 more")
}

func TestParseRulingSchemaViolations(t *testing.T) {
	tests := []struct {
		name, fm, path, contains string
		line                     int
	}{
		{"missing id", "status: ruled", "", "id", 0},
		{"missing status", "id: a", "", "status", 0},
		{"bad status", "id: a\nstatus: maybe", "status", "must be one of", 3},
		{"unknown key", "id: a\nstatus: ruled\ncolour: red", "colour", "unknown key colour", 4},
		{"apps scalar", "id: a\nstatus: ruled\napps: some", "apps", "all", 4},
		{"empty app", "id: a\nstatus: ruled\napps: [\"\"]", "apps[0]", "minLength", 4},
		{"cell wrong shape", "id: a\nstatus: ruled\ncells: {ios: 3}", "cells.ios", "string", 4},
		{"cell unknown key", "id: a\nstatus: ruled\ncells: {ios: {default: x, colour: y}}", "cells.ios.colour", "unknown key", 4},
		{"cell object needs default", "id: a\nstatus: ruled\ncells: {ios: {apps: {a: b}}}", "cells.ios", "default", 4},
		{"cell bad name", "id: a\nstatus: ruled\ncells: {iOS: x}", "cells.iOS", "kebab", 4},
		{"assertion kind", "id: a\nstatus: ruled\nassertions: [{kind: vibes, ref: x, platform: ios}]", "assertions[0].kind", "must be one of", 4},
		{"assertion no ref", "id: a\nstatus: ruled\nassertions: [{kind: ui-test, platform: ios}]", "assertions[0]", "ref", 4},
		{"assertion no platform", "id: a\nstatus: ruled\nassertions: [{kind: ui-test, ref: x}]", "assertions[0]", "platform", 4},
		{"amendment change", "id: a\nstatus: ruled\namendments: [{date: 2026-01-01, summary: s, change: big}]", "amendments[0].change", "must be one of", 4},
		{"amendment date", "id: a\nstatus: ruled\namendments: [{date: yesterday, summary: s}]", "amendments[0].date", "does not match", 4},
		{"replaces", "id: a\nstatus: ruled\namendments: [{date: 2026-01-01, summary: s, replaces: some}]", "amendments[0].replaces", "none", 4},
		{"replaces unknown key", "id: a\nstatus: ruled\namendments: [{date: 2026-01-01, summary: s, replaces: {ruling: a, pass: \"1\", x: y}}]", "amendments[0].replaces.x", "unknown key", 4},
		{"pass as number", "id: a\nstatus: ruled\namendments: [{date: 2026-01-01, summary: s, pass: 037}]", "amendments[0].pass", "string", 4},
		{"bad id", "id: Not Kebab\nstatus: ruled", "id", "does not match", 2},
		{"refs not list", "id: a\nstatus: ruled\nrefs: x", "refs", "array", 4},
	}
	for _, tt := range tests {
		r, ds := ParseRuling("r.md", []byte("---\n"+tt.fm+"\n---\n"), nil)
		assert.Nil(t, r, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, "schema-invalid", ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
		if tt.line > 0 {
			assert.Equal(t, tt.line, ds[0].Line, tt.name)
		} else {
			assert.Positive(t, ds[0].Line, tt.name)
		}
	}
}

func TestParseRulingProfileFieldsComeFromTheConfig(t *testing.T) {
	src := []byte("---\nid: a\nstatus: ruled\nbox: 1\ntokens: [a]\nsurprise: 2\n---\n")

	r, ds := ParseRuling("r.md", src, []string{"noun", "box", "tokens"})
	require.Len(t, ds, 1)
	assert.Nil(t, r)
	assert.Equal(t, "schema-invalid", ds[0].Rule)
	assert.Equal(t, "surprise", ds[0].Path)
	assert.Equal(t, 6, ds[0].Line)
	assert.Equal(t, "surprise: unknown key surprise (a ruling's own fields are the fixed ones and rulings.required)", ds[0].Message)

	r, ds = ParseRuling("r.md", src, []string{"box", "tokens", "surprise"})
	require.Empty(t, ds)
	assert.Equal(t, map[string]any{"box": 1, "tokens": []any{"a"}, "surprise": 2}, r.Fields)

	// "assertion" names assertions; it is not a free-form field.
	_, ds = ParseRuling("r.md", []byte("---\nid: a\nstatus: ruled\nassertion: x\n---\n"), []string{"assertion"})
	require.Len(t, ds, 1)
	assert.Equal(t, "assertion", ds[0].Path)
}

func TestParseRulingReportsEveryProblemSorted(t *testing.T) {
	_, ds := ParseRuling("r.md", []byte("---\nid: a\nstatus: maybe\nzzz: 1\naaa: 2\n---\n"), nil)
	require.Len(t, ds, 3)
	assert.Equal(t, []int{3, 4, 5}, []int{ds[0].Line, ds[1].Line, ds[2].Line})
}

func TestParseRulingDuplicateKey(t *testing.T) {
	_, ds := ParseRuling("r.md", []byte("---\nid: a\nid: b\nstatus: ruled\n---\n"), nil)
	require.Len(t, ds, 1)
	assert.Equal(t, "schema-invalid", ds[0].Rule)
	assert.Equal(t, 3, ds[0].Line)
	assert.Contains(t, ds[0].Message, "already defined")
}

func TestParseRulingSyntaxError(t *testing.T) {
	_, ds := ParseRuling("r.md", []byte("---\nid: [a\n---\n"), nil)
	require.Len(t, ds, 1)
	assert.Equal(t, "yaml-syntax", ds[0].Rule)
}
