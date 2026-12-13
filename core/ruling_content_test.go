// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	. "github.com/c65llc/gantry/core" //nolint:revive // public consumer tests
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const authoredRuling = "docs/design/rulings/safe-area.md"

func rulingContentFiles(t *testing.T) Files {
	t.Helper()
	files := minimalFiles(t)
	files["gantry.yaml"] = strings.Replace(files["gantry.yaml"], "required: [noun, owner, cells, assertion]", "required: [noun, owner, cells, assertion, box]", 1) + "\napps: [slides, tasks, mail]\n"
	source := strings.Replace(files[authoredRuling], "id: safe-area", "id: safe-area # keep this comment\nbox: Profile metadata", 1)
	source = strings.Replace(source, `  ios: "Pin bars to the safe area, never to the screen edge."`, "  ios:\n    default: Original default\n    apps: {slides: Keep slides, mail: Keep mail}", 1)
	files[authoredRuling] = source + "\n## Notes\nKeep unrelated details.\n"
	return files
}

func rulingContentOperation(t *testing.T, changes map[string]any) EditOp {
	t.Helper()
	payload := map[string]any{"op": "amend", "ruling": "safe-area", "summary": "Author native answers", "replaces": "none", "change": "answer", "date": "2026-12-12"}
	maps.Copy(payload, changes)
	data, err := json.Marshal(payload)
	require.NoError(t, err)
	var operation EditOp
	require.NoError(t, json.Unmarshal(data, &operation))
	return operation
}

func authoredRulingModel(t *testing.T, files Files) Ruling {
	t.Helper()
	model, err := Model(files)
	require.NoError(t, err)
	require.Zero(t, model.LoadErrors)
	for _, ruling := range model.Rulings {
		if ruling.ID == "safe-area" {
			return ruling
		}
	}
	t.Fatal("authored ruling missing from public model")
	return Ruling{}
}

func TestAmendAuthorsBodyAndPlatformCellsTogether(t *testing.T) {
	files := rulingContentFiles(t)
	original := maps.Clone(files)
	before := authoredRulingModel(t, files)
	body := "Native Café 漢字 🐟 input.\n\n## Notes\nKeep unrelated details.\n"
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"body":  body,
		"cells": map[string]any{"ios": map[string]any{"default": "Native focus", "apps": map[string]any{"tasks": "Tasks العربية"}}},
	})})
	require.NoError(t, err)
	require.Len(t, result.Files, 1)
	assert.Equal(t, original, files)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	after := authoredRulingModel(t, next)
	assert.Equal(t, body, after.Body)
	assert.Equal(t, "Native focus", after.Cells["ios"].Default)
	assert.Equal(t, map[string]string{"slides": "Keep slides", "mail": "Keep mail", "tasks": "Tasks العربية"}, after.Cells["ios"].Apps)
	assert.Equal(t, before.Cells["android"], after.Cells["android"])
	assert.Equal(t, before.Cells["web"], after.Cells["web"])
	assert.Equal(t, before.Fields, after.Fields)
	assert.Contains(t, result.Files[authoredRuling], "# keep this comment")
	require.Len(t, after.Amendments, 1)
	assert.Equal(t, "Author native answers", after.Amendments[0].Summary)
}

func TestAmendResetsOneAppOverrideWithoutChangingDefaultOrBody(t *testing.T) {
	files := rulingContentFiles(t)
	before := authoredRulingModel(t, files)
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"cells": map[string]any{"ios": map[string]any{"apps": map[string]any{"slides": nil}}},
	})})
	require.NoError(t, err)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	after := authoredRulingModel(t, next)
	assert.Equal(t, before.Body, after.Body)
	assert.Equal(t, "Original default", after.Cells["ios"].Default)
	assert.Equal(t, map[string]string{"mail": "Keep mail"}, after.Cells["ios"].Apps)
}

func TestAmendRejectsInvalidCellChangesAtomically(t *testing.T) {
	for name, cells := range map[string]any{
		"unknown platform": map[string]any{"missing": map[string]any{"default": "Native"}},
		"unknown app":      map[string]any{"ios": map[string]any{"apps": map[string]any{"missing": "Native"}}},
		"blank default":    map[string]any{"ios": map[string]any{"default": "  "}},
		"blank override":   map[string]any{"ios": map[string]any{"apps": map[string]any{"tasks": " "}}},
	} {
		t.Run(name, func(t *testing.T) {
			files := rulingContentFiles(t)
			original := maps.Clone(files)
			operation := rulingContentOperation(t, map[string]any{"body": "Must not leak", "cells": cells})
			result, err := Edit(files, []EditOp{{Op: "new-ruling", ID: "new-rule", Noun: "New rule"}, operation})
			require.ErrorIs(t, err, ErrInvalidRulingChange)
			assert.Equal(t, EditResult{}, result)
			assert.Equal(t, original, files)
		})
	}
}

func TestAmendAddsAConfiguredPlatformAndConvertsScalarOverrides(t *testing.T) {
	files := rulingContentFiles(t)
	files["gantry.yaml"] = strings.Replace(files["gantry.yaml"], "platforms:\n", "platforms:\n  macos: {}\n", 1)
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"cells": map[string]any{
			"macos":   map[string]any{"default": "Native desktop focus", "apps": map[string]any{"tasks": "Desktop tasks"}},
			"android": map[string]any{"apps": map[string]any{"tasks": "Android tasks"}},
			"web":     map[string]any{"default": "Native browser focus"},
		},
	})})
	require.NoError(t, err)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	after := authoredRulingModel(t, next)
	assert.Equal(t, "Native desktop focus", after.Cells["macos"].Default)
	assert.Equal(t, "Desktop tasks", after.Cells["macos"].Apps["tasks"])
	assert.Equal(t, "n/a: the system insets the window", after.Cells["android"].Default)
	assert.Equal(t, "Android tasks", after.Cells["android"].Apps["tasks"])
	assert.Equal(t, "Native browser focus", after.Cells["web"].Default)
}

func TestAmendClearsBodyAndLastAppOverrideExplicitly(t *testing.T) {
	files := rulingContentFiles(t)
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"body": "", "cells": map[string]any{"ios": map[string]any{"apps": map[string]any{"slides": nil, "mail": nil, "tasks": nil}}},
	})})
	require.NoError(t, err)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	after := authoredRulingModel(t, next)
	assert.Empty(t, after.Body)
	assert.Equal(t, "Original default", after.Cells["ios"].Default)
	assert.Empty(t, after.Cells["ios"].Apps)
}

func TestAmendRequiresTheDefaultForAMissingCell(t *testing.T) {
	files := rulingContentFiles(t)
	files["gantry.yaml"] = strings.Replace(files["gantry.yaml"], "platforms:\n", "platforms:\n  macos: {}\n", 1)
	for name, changes := range map[string]any{
		"missing default":    map[string]any{"macos": map[string]any{"apps": map[string]any{"tasks": "Native tasks"}}},
		"null platform cell": map[string]any{"ios": nil},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{"cells": changes})})
			require.ErrorIs(t, err, ErrInvalidRulingChange)
			assert.Equal(t, EditResult{}, result)
		})
	}
}

func TestAmendJSONBoundaryRejectsIncorrectAnswerTypes(t *testing.T) {
	for _, payload := range []string{
		`{"op":"amend","body":42}`,
		`{"op":"amend","cells":{"ios":{"default":42}}}`,
		`{"op":"amend","cells":{"ios":{"apps":{"tasks":42}}}}`,
	} {
		var operation EditOp
		require.Error(t, json.Unmarshal([]byte(payload), &operation))
	}
}

func TestAmendCanAuthorInitiallyMissingCells(t *testing.T) {
	files := rulingContentFiles(t)
	source := files[authoredRuling]
	start, end := strings.Index(source, "cells:\n"), strings.Index(source, "assertions:\n")
	require.GreaterOrEqual(t, start, 0)
	require.Greater(t, end, start)
	files[authoredRuling] = source[:start] + source[end:]
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"cells": map[string]any{"ios": map[string]any{"default": "Native answer"}},
	})})
	require.NoError(t, err)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	assert.Equal(t, "Native answer", authoredRulingModel(t, next).Cells["ios"].Default)
}

func TestAmendPlatformDefaultPreservesEveryAppAndBody(t *testing.T) {
	files := rulingContentFiles(t)
	before := authoredRulingModel(t, files)
	result, err := Edit(files, []EditOp{rulingContentOperation(t, map[string]any{
		"cells": map[string]any{"ios": map[string]any{"default": "New default"}, "android": map[string]any{}},
	})})
	require.NoError(t, err)
	next := maps.Clone(files)
	maps.Copy(next, result.Files)
	after := authoredRulingModel(t, next)
	assert.Equal(t, "New default", after.Cells["ios"].Default)
	assert.Equal(t, before.Cells["ios"].Apps, after.Cells["ios"].Apps)
	assert.Equal(t, before.Cells["android"], after.Cells["android"])
	assert.Equal(t, before.Body, after.Body)
}

func TestAmendContentRefusesInheritedRulingsAtomically(t *testing.T) {
	files := vendored()
	original := maps.Clone(files)
	body := "Must not change the base"
	result, err := Edit(files, []EditOp{{Op: "amend", Ruling: "no-accent", Summary: "Change answer", Replaces: "none", Date: "2026-12-12", Body: &body}})
	require.ErrorIs(t, err, ErrReadOnly)
	assert.Equal(t, EditResult{}, result)
	assert.Equal(t, original, files)
}
