// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

func TestAnswerRulingRefusesWhatItCannotWrite(t *testing.T) {
	p := &project.Project{Rulings: map[string]*records.Ruling{"shared": {ID: "shared", Status: "proposed", Base: "studio"}}}
	_, _, err := AnswerRuling(p, "nope", Answer{})
	require.ErrorContains(t, err, "no ruling nope")
	_, _, err = AnswerRuling(p, "shared", Answer{})
	require.ErrorIs(t, err, ErrBaseRuling)
}

func TestAppendAmendmentRefusesAScalar(t *testing.T) {
	root := mapping("amendments", str("none yet"))
	require.ErrorContains(t, appendAmendment(root, &yaml.Node{}), "amendments is not a list")
}

const proposedFile = "---\nid: tab-bar\nnoun: Tab bar\nstatus: proposed\nowner: \"\"\ncells:\n  web: \"\"\n  ios: \"\"\n---\n"

func proposed(t *testing.T) *project.Project {
	t.Helper()
	return load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(proposedFile)})
}

func TestAnswerRulingDraftsAndSettles(t *testing.T) {
	text := func(s string) *string { return &s }

	file, data, err := AnswerRuling(proposed(t), "tab-bar", Answer{Body: text("At the bottom.")})
	require.NoError(t, err)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", file)
	assert.Contains(t, string(data), "status: proposed")
	assert.Contains(t, string(data), "At the bottom.")
	assert.NotContains(t, string(data), "amendments")

	_, data, err = AnswerRuling(proposed(t), "tab-bar", Answer{
		Fields: map[string]string{"box": "{compact: 54}"},
		Owner:  "split", Body: text("At the bottom."), Ruled: true, By: "Sam", Date: "2026-12-22",
		Assertions: []records.Assertion{{Kind: "ui-test", Platform: "ios", Ref: "TabBarTests.testOrder"}},
		Cells:      map[string]*CellUpdate{"web": {Default: text("Footer")}, "ios": {Default: text("UITabBar")}},
	})
	require.NoError(t, err)
	for _, want := range []string{"status: ruled", "owner: split", "Footer", "UITabBar", "by: Sam", "2026-12-22", "change: answer", "replaces: none"} {
		assert.Contains(t, string(data), want)
	}
}

func TestAnswerRulingListsWhatIsMissing(t *testing.T) {
	_, _, err := AnswerRuling(proposed(t), "tab-bar", Answer{Ruled: true, Date: "2026-12-22"})
	require.ErrorIs(t, err, ErrNotReady)
	require.ErrorContains(t, err, "it needs an answer, a rule for web, a rule for ios, an owner, a value for box, an assertion")
}

func TestAnswerRulingKeepsToProposedRulingsAndKnownCells(t *testing.T) {
	settled := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(rulingFile)})
	_, _, err := AnswerRuling(settled, "tab-bar", Answer{})
	require.ErrorIs(t, err, ErrSettled)
	_, _, err = AnswerRuling(proposed(t), "tab-bar", Answer{Cells: map[string]*CellUpdate{"watch": {}}})
	require.ErrorIs(t, err, ErrInvalidRulingChange)
}

func proposedWithFields(t *testing.T, more string) *project.Project {
	t.Helper()
	config := strings.Replace(cfgWidth3, "assertion, box]", "assertion, touch, states, note]", 1)
	file := strings.Replace(proposedFile, "---\n", "---\n"+more, 1)
	return load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": []byte(file)})
}

func TestAnswerRulingWritesTheProjectsFieldsAndAssertions(t *testing.T) {
	text := func(s string) *string { return &s }
	answer := Answer{
		Owner: "os", Body: text("At the bottom."), Ruled: true, Date: "2026-12-22",
		Cells:      map[string]*CellUpdate{"web": {Default: text("Footer")}, "ios": {Default: text("UITabBar")}},
		Fields:     map[string]string{"touch": "44", "states": "[rest, pressed]", "note": "Dark: a 1px edge"},
		Assertions: []records.Assertion{{Kind: "ui-test", Platform: "ios", Ref: "TabBarTests.testOrder"}},
	}
	_, data, err := AnswerRuling(proposedWithFields(t, "touch:\nassertions: []\n"), "tab-bar", answer)
	require.NoError(t, err)
	for _, want := range []string{"touch: 44\n", "states: [rest, pressed]\n", "note: 'Dark: a 1px edge'\n", "ref: TabBarTests.testOrder"} {
		assert.Contains(t, string(data), want)
	}

	// Values and assertions the ruling has already count.
	answer.Fields, answer.Assertions = nil, nil
	_, _, err = AnswerRuling(proposedWithFields(t, "touch: 44\nstates: [rest]\nnote: x\nassertions:\n  - {kind: ui-test, ref: T.a, platform: ios}\n"), "tab-bar", answer)
	require.NoError(t, err)
	_, _, err = AnswerRuling(proposedWithFields(t, "touch: 44\n"), "tab-bar", answer)
	require.ErrorIs(t, err, ErrNotReady)
	require.ErrorContains(t, err, "it needs a value for states, a value for note, an assertion")
}

func TestAnswerRulingRefusesFieldsItCannotWrite(t *testing.T) {
	_, _, err := AnswerRuling(proposedWithFields(t, ""), "tab-bar", Answer{Fields: map[string]string{"colour": "red"}})
	require.ErrorIs(t, err, ErrInvalidRulingChange)
	_, _, err = AnswerRuling(proposedWithFields(t, ""), "tab-bar", Answer{Fields: map[string]string{"states": "[rest"}})
	require.ErrorIs(t, err, ErrInvalidRulingChange)
	_, data, err := AnswerRuling(proposedWithFields(t, "note: x\n"), "tab-bar", Answer{Fields: map[string]string{"note": " "}})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "note: x")
	require.ErrorContains(t, appendAssertions(mapping("assertions", str("none")), make([]records.Assertion, 1)), "assertions is not a list")
}

func TestAnswerRulingAsksForARequiredNounAndDesign(t *testing.T) {
	config := strings.Replace(cfgWidth3, "assertion, box]", "assertion, design]", 1)
	file := strings.Replace(proposedFile, "noun: Tab bar", "noun: \"\"", 1)
	p := load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": []byte(file)})
	_, _, err := AnswerRuling(p, "tab-bar", Answer{Ruled: true, Date: "2026-12-22"})
	require.ErrorContains(t, err, "a value for noun, a value for design")
	_, data, err := AnswerRuling(p, "tab-bar", Answer{Fields: map[string]string{"noun": "Tab bar", "design": "@screen:home"}})
	require.NoError(t, err)
	assert.Contains(t, string(data), "noun: Tab bar\n")
	assert.Contains(t, string(data), "design: ['@screen:home']\n")
}

// A cleared field leaves a ruling that still loads: an empty value would not
// be the list or text the schema asks for, and the ruling would drop out.
func TestAnswerRulingRemovesAClearedField(t *testing.T) {
	config := strings.Replace(cfgWidth3, "assertion, box]", "assertion, design]", 1)
	file := strings.Replace(proposedFile, "noun: Tab bar", "noun: Tab bar\ndesign: ['@screen:home']", 1)
	p := load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": []byte(file)})
	_, data, err := AnswerRuling(p, "tab-bar", Answer{Fields: map[string]string{"noun": "2048", "design": ""}})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "design:")
	assert.Contains(t, string(data), "noun: \"2048\"\n")
	saved := load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": data})
	assert.NotNil(t, saved.Rulings["tab-bar"])
}

func TestNewDefectWritesTheAccount(t *testing.T) {
	account := "  The bar covers the last row.\n"
	_, _, data, err := NewDefect(load(t, defectFS(cfgWidth3)), DefectOpts{Title: "Bar clips", Body: &account})
	require.NoError(t, err)
	assert.Contains(t, string(data), "---\n\nThe bar covers the last row.\n")
}

func TestAnswerRulingTakesOnlyAListOfNamesForAListField(t *testing.T) {
	config := strings.Replace(cfgWidth3, "assertion, box]", "assertion, design]", 1)
	p := load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": []byte(proposedFile)})
	for _, text := range []string{"{screen: home}", "[{screen: home}]", "[[a]]", "[null]", "['']", "[]"} {
		_, _, err := AnswerRuling(p, "tab-bar", Answer{Fields: map[string]string{"design": text}})
		require.ErrorIs(t, err, ErrInvalidRulingChange, text)
		require.ErrorContains(t, err, "design must be a list of names", text)
	}
	_, data, err := AnswerRuling(p, "tab-bar", Answer{Fields: map[string]string{"design": "['@screen:home', 12]"}})
	require.NoError(t, err)
	assert.Contains(t, string(data), "design: ['@screen:home', \"12\"]\n")
}
