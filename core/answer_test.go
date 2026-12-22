// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // public consumer tests
)

const hintRuling = "docs/design/rulings/hint-button.md"

// proposedFiles is the minimal example with the proposed ruling hint-button.
func proposedFiles(t *testing.T) Files {
	t.Helper()
	files := minimalFiles(t)
	res, err := Edit(files, []EditOp{{Op: "new-ruling", ID: "hint-button", Noun: "Hint button"}})
	require.NoError(t, err)
	maps.Copy(files, res.Files)
	return files
}

// everyCell gives every platform of files the rule text.
func everyCell(t *testing.T, files Files, text string) map[string]*CellUpdate {
	t.Helper()
	m, err := Model(files)
	require.NoError(t, err)
	cells := map[string]*CellUpdate{}
	for _, p := range m.Config.Platforms {
		cells[p] = &CellUpdate{Default: &text}
	}
	return cells
}

func TestAnswerDraftsAProposedRuling(t *testing.T) {
	files := proposedFiles(t)
	body := "One tap shows the next forced cell.\n"
	res, err := Edit(files, []EditOp{{Op: "answer", Ruling: "hint-button", Body: &body, Owner: "design"}})
	require.NoError(t, err)
	got := res.Files[hintRuling]
	assert.Contains(t, got, "status: proposed")
	assert.Contains(t, got, "owner: design")
	assert.Contains(t, got, body)
	assert.NotContains(t, got, "amendments")
}

func TestAnswerMarksAProposedRulingAsRuled(t *testing.T) {
	files := proposedFiles(t)
	body := "One tap shows the next forced cell.\n"
	res, err := Edit(files, []EditOp{{
		Op: "answer", Ruling: "hint-button", Body: &body, Owner: "design", By: "design",
		Cells: everyCell(t, files, "A quiet action."), Status: "ruled", Date: "2026-12-22",
		Assertions: []string{"ui-test:ios:HintTests.testNext"},
	}})
	require.NoError(t, err)
	maps.Copy(files, res.Files)
	m, err := Model(files)
	require.NoError(t, err)
	for _, r := range m.Rulings {
		if r.ID != "hint-button" {
			continue
		}
		assert.Equal(t, "ruled", r.Status)
		require.Len(t, r.Amendments, 1)
		assert.Equal(t, "2026-12-22", r.Amendments[0].Date)
		assert.Equal(t, "design", r.Amendments[0].By)
		assert.True(t, r.Amendments[0].Replaces.None)
	}
	// Settled, its answer changes by amendment only.
	_, err = Edit(files, []EditOp{{Op: "answer", Ruling: "hint-button", Body: &body}})
	require.ErrorIs(t, err, ErrRulingSettled)
}

func TestAnswerSaysWhatARulingStillNeeds(t *testing.T) {
	files := proposedFiles(t)
	_, err := Edit(files, []EditOp{{Op: "answer", Ruling: "hint-button", Status: "ruled", Date: "2026-12-22"}})
	require.ErrorIs(t, err, ErrRulingNotReady)
	assert.ErrorContains(t, err, "an answer")
	assert.ErrorContains(t, err, "a rule for ios")
	assert.ErrorContains(t, err, "an owner")
}

func TestAnswerRefusals(t *testing.T) {
	files := proposedFiles(t)
	blank := " "
	for name, tc := range map[string]struct {
		op   EditOp
		want string
	}{
		"unknown ruling": {EditOp{Op: "answer", Ruling: "nope"}, "unknown record"},
		"other status":   {EditOp{Op: "answer", Ruling: "hint-button", Status: "retired"}, "status must be ruled"},
		"no date":        {EditOp{Op: "answer", Ruling: "hint-button", Status: "ruled"}, "date is required"},
		"bad assertion":  {EditOp{Op: "answer", Ruling: "hint-button", Assertions: []string{"HintTests"}}, "an assertion is <kind>:<platform>:<symbol>"},
		"unknown field":  {EditOp{Op: "answer", Ruling: "hint-button", Fields: map[string]string{"colour": "red"}}, "colour is not a field"},
		"blank cell":     {EditOp{Op: "answer", Ruling: "hint-button", Cells: map[string]*CellUpdate{"ios": {Default: &blank}}}, "is blank"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Edit(files, []EditOp{tc.op})
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestGenerateOpLeavesNoStalePage(t *testing.T) {
	files := minimalFiles(t)
	res, err := Edit(files, []EditOp{{Op: "new-ruling", ID: "hint-button", Noun: "Hint button"}, {Op: "generate"}})
	require.NoError(t, err)
	assert.Greater(t, len(res.Files), 1)
	maps.Copy(files, res.Files)
	lint, err := Lint(files, LintOptions{})
	require.NoError(t, err)
	for _, d := range lint.Diagnostics {
		assert.NotEqual(t, "generated-stale", d.Rule)
	}
	// Nothing is stale now, so generate alone writes nothing.
	res, err = Edit(files, []EditOp{{Op: "generate"}})
	require.NoError(t, err)
	assert.Empty(t, res.Files)
}

func TestGenerateOpSkipsAProjectWithLoadErrors(t *testing.T) {
	files := minimalFiles(t)
	files["docs/design/rulings/broken.md"] = "---\nid: [\n---\n"
	res, err := Edit(files, []EditOp{{Op: "generate"}})
	require.NoError(t, err)
	assert.Empty(t, res.Files)

	_, err = Edit(Files{"../x": ""}, []EditOp{{Op: "generate"}})
	require.ErrorIs(t, err, ErrInvalidPath)
}

func TestNewDefectWritesItsAccount(t *testing.T) {
	account := "The label is cut off at large text sizes.\n"
	op := EditOp{Op: "new-defect", Title: "Bar clips", Class: "unseen", Severity: "polish", Body: &account}
	res, err := Edit(minimalFiles(t), []EditOp{op})
	require.NoError(t, err)
	for _, text := range res.Files {
		assert.True(t, strings.HasSuffix(text, "---\n\n"+account) || strings.HasSuffix(text, "---\n"+account), text)
	}
}
