// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/project"
)

func outlinerRulingInputsFixture() project.MemFS {
	return project.MemFS{
		"gantry.yaml": []byte("version: 1\napps: [outliner]\nplatforms: {macos: {}, android: {}}\nrulings: {required: [noun, owner, cells]}\ndefects:\n  severities: [polish]\n  classes:\n    mistranslated:\n      owes: {anyOf: [primer]}\n"),
		rulings + "row.md": []byte(`---
id: row
noun: Outline row
status: proposed
apps: all
owner: split
cells:
  macos:
    default: Native keyboard row.
    apps: {outliner: Keyboard outline row.}
  android:
    default: Native touch row.
    apps: {outliner: Touch outline row.}
---
Native rows.
`),
	}
}

func formatOutlinerFixture(t *testing.T, files project.MemFS) {
	t.Helper()
	loaded, _, err := project.LoadWith(files, nil)
	require.NoError(t, err)
	require.NotNil(t, loaded)
	for _, name := range append([]string{"gantry.yaml"}, loaded.RecordFiles()...) {
		canonical, err := format.File(name, files[name], loaded.Config)
		require.NoError(t, err)
		files[name] = canonical
	}
}

func outlinerPlatformReads(t *testing.T, files project.MemFS) map[string]rulingForPlatform {
	t.Helper()
	formatOutlinerFixture(t, files)
	before := maps.Clone(files)
	linted := callTool(t, files, Options{ReadOnly: true}, "gantry_lint", nil)
	require.False(t, linted.IsError)
	var report struct {
		Errors []diag.Diagnostic `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(linted.Structured, &report))
	for _, finding := range report.Errors {
		require.Equal(t, "generated-stale", finding.Rule, "fixture records must be valid; generated pages are deliberately not rebuilt between states")
	}
	result := map[string]rulingForPlatform{}
	for _, platform := range []string{"macos", "android"} {
		args := map[string]any{"ruling": "row", "platform": platform, "app": "outliner", "includeInputs": true}
		response := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", args)
		require.False(t, response.IsError, response.Content[0].Text)
		assert.JSONEq(t, string(response.Structured), unfence(t, response, "json"))
		var decoded rulingForPlatform
		require.NoError(t, json.Unmarshal(response.Structured, &decoded))
		require.NotNil(t, decoded.ReadInputs)
		require.NotNil(t, decoded.ReadInputs.Context)
		assert.Equal(t, rulingReadContext{Ruling: "row", Platform: platform, App: "outliner"}, *decoded.ReadInputs.Context)
		assert.Equal(t, 1, decoded.ReadInputs.Version)
		assert.Equal(t, version(files[rulings+"row.md"]), decoded.RecordVersion)
		args["includeInputs"] = false
		legacy := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", args)
		require.False(t, legacy.IsError)
		answer := decoded
		answer.ReadInputs = nil
		var compact bytes.Buffer
		require.NoError(t, json.Compact(&compact, encodeJSON(answer)))
		assert.Equal(t, string(legacy.Structured), compact.String(), "compare the same compact JSON representation the actual transport returns")
		result[platform] = decoded
	}
	assert.Equal(t, before, files, "the formatter prepares owned inputs; read-only MCP calls must not change them")
	return result
}

func inputAnswer(value rulingForPlatform) string {
	value.ReadInputs = nil
	return string(encodeJSON(value))
}

func TestRulingInputsTrackSixMacOSAndAndroidReadCases(t *testing.T) {
	files := outlinerRulingInputsFixture()
	formatOutlinerFixture(t, files)
	original := maps.Clone(files)
	baseline := outlinerPlatformReads(t, files)
	assert.Equal(t, "Keyboard outline row.", baseline["macos"].Value)
	assert.Equal(t, "Touch outline row.", baseline["android"].Value)

	files[defects+"D-0001.md"] = []byte(`---
id: D-0001
title: Shared selection defect
rulings: [row]
platforms: [macos, android]
severity: polish
class: mistranslated
status: open
---
Selection needs its native owner.
`)
	discovered := outlinerPlatformReads(t, files)
	for name, data := range original {
		assert.Equal(t, data, files[name], "new discovery must not rely on editing an already observed file")
	}
	for _, platform := range []string{"macos", "android"} {
		require.Len(t, discovered[platform].OpenDefects, 1)
		assert.NotEqual(t, inputAnswer(baseline[platform]), inputAnswer(discovered[platform]))
		assert.Equal(t, baseline[platform].RecordVersion, discovered[platform].RecordVersion)
		assert.NotEqual(t, baseline[platform].ReadInputs.Sources, discovered[platform].ReadInputs.Sources)
	}

	for _, platform := range []string{"macos", "android"} {
		files["docs/design/primers/"+platform+".md"] = []byte("---\nplatform: " + platform + "\nlines:\n  - id: selection-owner\n    wrong: Draw custom selection.\n    right: Use the " + platform + " selection owner.\n    defect: D-0001\n---\n")
	}
	linkedDefect := defects + "D-0001.md"
	files[linkedDefect] = []byte(strings.Replace(string(files[linkedDefect]), "\n---\n", "\nowes:\n  - {kind: primer, ref: {platform: macos, line: selection-owner}}\n  - {kind: primer, ref: {platform: android, line: selection-owner}}\n---\n", 1))
	linked := outlinerPlatformReads(t, files)
	for _, platform := range []string{"macos", "android"} {
		require.Len(t, linked[platform].Primer.Lines, 1)
		assert.Equal(t, "Use the "+platform+" selection owner.", linked[platform].Primer.Lines[0].Right)
		assert.Equal(t, baseline[platform].RecordVersion, linked[platform].RecordVersion)
	}

	macPrimer := "docs/design/primers/macos.md"
	files[macPrimer] = []byte(strings.ReplaceAll(string(files[macPrimer]), "Use the macos selection owner.", "Use native selection Café 🐟 العربية."))
	onePlatform := outlinerPlatformReads(t, files)
	assert.Equal(t, "Use native selection Café 🐟 العربية.", onePlatform["macos"].Primer.Lines[0].Right)
	assert.NotEqual(t, inputAnswer(linked["macos"]), inputAnswer(onePlatform["macos"]))
	assert.Equal(t, inputAnswer(linked["android"]), inputAnswer(onePlatform["android"]))
	for _, platform := range []string{"macos", "android"} {
		assert.NotEqual(t, linked[platform].ReadInputs.Sources, onePlatform[platform].ReadInputs.Sources, "the loader conservatively observes both primers")
		assert.Equal(t, baseline[platform].RecordVersion, onePlatform[platform].RecordVersion)
	}

	defect := defects + "D-0001.md"
	files[defect] = []byte(strings.ReplaceAll(string(files[defect]), "Shared selection defect", "Updated selection defect"))
	edited := outlinerPlatformReads(t, files)
	for _, platform := range []string{"macos", "android"} {
		require.Len(t, edited[platform].OpenDefects, 1)
		assert.Equal(t, "Updated selection defect", edited[platform].OpenDefects[0].Title)
		assert.NotEqual(t, inputAnswer(onePlatform[platform]), inputAnswer(edited[platform]))
		assert.Equal(t, baseline[platform].RecordVersion, edited[platform].RecordVersion)
	}

	clear(files)
	for name, data := range original {
		files[name] = append([]byte{}, data...)
	}
	restored := outlinerPlatformReads(t, files)
	assert.Equal(t, original, files)
	assert.Equal(t, baseline, restored, "restoration must recover both exact answers and all source observations")
}
