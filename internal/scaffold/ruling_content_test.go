// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const contentRuling = "---\n# keep me\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\nbox: Profile metadata\ncells:\n  web: Browser\n  ios:\n    default: Original\n    apps: {slides: Slides, tasks: Tasks}\n---\nOriginal body.\n\n## Notes\nKeep body notes.\n"

func contentProject(t *testing.T, source string) *project.Project {
	t.Helper()
	config := strings.Replace(strings.Replace(cfgWidth3, "apps: [slides, tasks]", "apps: [slides, tasks, mail]", 1), "platforms:\n", "platforms:\n  macos: {}\n", 1)
	p := load(t, project.MemFS{"gantry.yaml": []byte(config), "docs/design/rulings/tab-bar.md": []byte(source)})
	require.Contains(t, p.Rulings, "tab-bar")
	return p
}

func answerPointer(answer string) *string { return &answer }

func contentAmendment() records.Amendment {
	return records.Amendment{Date: "2026-12-12", Summary: "Author native answers", Change: "answer", Replaces: records.Replaces{None: true}}
}

func TestAmendContentPreservesSourceAndUpdatesNamedAnswers(t *testing.T) {
	p := contentProject(t, contentRuling)
	body := "Native Café 漢字 🐟.\n\n## Notes\nKeep body notes.\n"
	file, data, err := AmendContent(p, "tab-bar", contentAmendment(), &body, map[string]*CellUpdate{
		"ios":   {Default: answerPointer("Native iOS"), Apps: map[string]*string{"tasks": answerPointer("Tasks العربية")}},
		"web":   {Default: answerPointer("Native browser")},
		"macos": {Default: answerPointer("Native desktop"), Apps: map[string]*string{"tasks": answerPointer("Desktop tasks")}},
	})
	require.NoError(t, err)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", file)
	assert.Equal(t, contentRuling, string(p.Sources[file]))
	assert.Equal(t, "Original", p.Rulings["tab-bar"].Cells["ios"].Default)
	assert.Contains(t, string(data), "# keep me")
	updated := contentProject(t, string(data)).Rulings["tab-bar"]
	assert.Equal(t, body, string(updated.Body))
	assert.Equal(t, "Profile metadata", updated.Fields["box"])
	assert.Equal(t, "Native iOS", updated.Cells["ios"].Default)
	assert.Equal(t, map[string]string{"slides": "Slides", "tasks": "Tasks العربية"}, updated.Cells["ios"].Apps)
	assert.Equal(t, "Native browser", updated.Cells["web"].Default)
	assert.Equal(t, "Desktop tasks", updated.Cells["macos"].Apps["tasks"])
	require.Len(t, updated.Amendments, 1)
	assert.Equal(t, "Author native answers", updated.Amendments[0].Summary)
}

func TestAmendContentResetsOverridesAndPreservesOmittedValues(t *testing.T) {
	for name, test := range map[string]struct {
		apps map[string]*string
		want map[string]string
	}{
		"first":             {map[string]*string{"slides": nil}, map[string]string{"tasks": "Tasks"}},
		"last":              {map[string]*string{"tasks": nil}, map[string]string{"slides": "Slides"}},
		"all":               {map[string]*string{"slides": nil, "tasks": nil}, map[string]string{}},
		"unchanged":         {nil, map[string]string{"slides": "Slides", "tasks": "Tasks"}},
		"already inherited": {map[string]*string{"mail": nil}, map[string]string{"slides": "Slides", "tasks": "Tasks"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := contentProject(t, contentRuling)
			_, data, err := AmendContent(p, "tab-bar", contentAmendment(), nil, map[string]*CellUpdate{
				"ios": {Apps: test.apps}, "web": {},
			})
			require.NoError(t, err)
			updated := contentProject(t, string(data)).Rulings["tab-bar"]
			assert.Equal(t, "Original", updated.Cells["ios"].Default)
			if len(test.want) == 0 {
				assert.Empty(t, updated.Cells["ios"].Apps)
				assert.NotContains(t, string(data), "apps:")
			} else {
				assert.Equal(t, test.want, updated.Cells["ios"].Apps)
			}
			assert.Equal(t, p.Rulings["tab-bar"].Body, updated.Body)
			assert.Equal(t, "Browser", updated.Cells["web"].Default)
		})
	}
}

func TestAmendContentAuthorsMissingCellsAndClearsBody(t *testing.T) {
	source := strings.Replace(contentRuling, "cells:\n  web: Browser\n  ios:\n    default: Original\n    apps: {slides: Slides, tasks: Tasks}\n", "", 1)
	p := contentProject(t, source)
	_, data, err := AmendContent(p, "tab-bar", contentAmendment(), answerPointer(""), map[string]*CellUpdate{
		"web": {Default: answerPointer("New browser answer")},
	})
	require.NoError(t, err)
	updated := contentProject(t, string(data)).Rulings["tab-bar"]
	assert.Empty(t, updated.Body)
	assert.Equal(t, "New browser answer", updated.Cells["web"].Default)
}

func TestAmendContentRejectsInvalidChangesWithoutLeakingBodyOrHistory(t *testing.T) {
	for name, changes := range map[string]map[string]*CellUpdate{
		"platform":        {"missing": {Default: answerPointer("Native")}},
		"null cell":       {"ios": nil},
		"blank default":   {"ios": {Default: answerPointer(" ")}},
		"missing default": {"macos": {Apps: map[string]*string{"tasks": answerPointer("Native")}}},
		"unknown app":     {"ios": {Apps: map[string]*string{"missing": answerPointer("Native")}}},
		"unknown reset":   {"ios": {Apps: map[string]*string{"missing": nil}}},
		"blank app":       {"ios": {Apps: map[string]*string{"tasks": answerPointer(" ")}}},
	} {
		t.Run(name, func(t *testing.T) {
			p := contentProject(t, contentRuling)
			_, data, err := AmendContent(p, "tab-bar", contentAmendment(), answerPointer("Must not leak"), changes)
			require.ErrorIs(t, err, ErrInvalidRulingChange)
			assert.Nil(t, data)
			assert.Equal(t, contentRuling, string(p.Sources["docs/design/rulings/tab-bar.md"]))
			assert.Empty(t, p.Rulings["tab-bar"].Amendments)
		})
	}
}

func TestAmendContentResetOfInheritedAppPreservesScalarCell(t *testing.T) {
	p := contentProject(t, contentRuling)
	_, data, err := AmendContent(p, "tab-bar", contentAmendment(), nil, map[string]*CellUpdate{
		"web": {Apps: map[string]*string{"tasks": nil}},
	})
	require.NoError(t, err)
	assert.Contains(t, string(data), "  web: Browser\n")
}
