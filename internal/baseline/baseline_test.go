// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package baseline

import (
	"encoding/json"
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

func finding(rule, file, path, msg string, line int) diag.Diagnostic {
	return diag.Diagnostic{Rule: rule, File: file, Path: path, Message: msg, Line: line, Severity: diag.Error}
}

func TestApplyIgnoresLineAndMessage(t *testing.T) {
	ds := []diag.Diagnostic{
		finding("r", "a.md", "p", "m", 3),
		finding("r", "a.md", "p", "reworded", 9),
	}
	kept, n := Apply(ds, []Entry{{Rule: "r", File: "a.md", Path: "p", Message: "m"}})
	assert.Empty(t, kept)
	assert.Equal(t, 2, n)
}

func TestApplyKeepsNewFinding(t *testing.T) {
	b := []Entry{{Rule: "r", File: "a.md", Path: "p", Message: "m"}}
	for _, d := range []diag.Diagnostic{
		finding("other", "a.md", "p", "m", 1),
		finding("r", "b.md", "p", "m", 1),
		finding("r", "a.md", "q", "m", 1),
	} {
		kept, n := Apply([]diag.Diagnostic{d}, b)
		assert.Equal(t, []diag.Diagnostic{d}, kept)
		assert.Zero(t, n)
	}
	kept, n := Apply([]diag.Diagnostic{finding("r", "a.md", "p", "m", 1)}, nil)
	assert.Len(t, kept, 1)
	assert.Zero(t, n)
}

func TestLegacySubjects(t *testing.T) {
	for _, tc := range []struct{ rule, path, message, subject string }{
		{"ref-unresolved", "", "@screen:home#banner does not resolve: old explanation", "@screen:home#banner"},
		{"ruling-retired-referenced", "", "cites ruling tabs, which is retired", "tabs"},
		{"ruling-cell-blank", "cells", "no cell for ios; write the answer, or n/a: <reason>", "cells.ios"},
		{"sibling-unchecked", "", "1 @screen refs unchecked (no starboard.yaml)", "starboard"},
		{"sibling-unchecked", "", "2 @screen/@widget refs unchecked (no starboard.yaml)", "starboard"},
		{"sibling-unchecked", "", "2 @component/@token refs unchecked (no airframe.yaml)", "airframe"},
	} {
		t.Run(tc.rule+"/"+tc.subject, func(t *testing.T) {
			legacy := Entry{Rule: tc.rule, File: "a.md", Path: tc.path, Message: tc.message}
			old := finding(tc.rule, "a.md", tc.path, "rewritten", 1)
			old.Subject = tc.subject
			newFinding := old
			newFinding.Subject = "other"
			legacyJSON, err := json.Marshal(document{Version: version, Entries: []Entry{legacy}})
			require.NoError(t, err)
			entries, err := Load(project.MemFS{File: legacyJSON})
			require.NoError(t, err)
			kept, n := Apply([]diag.Diagnostic{old, newFinding}, entries)
			assert.Equal(t, []diag.Diagnostic{newFinding}, kept)
			assert.Equal(t, 1, n)
			encoded, err := Load(project.MemFS{File: Encode([]diag.Diagnostic{old, newFinding})})
			require.NoError(t, err)
			require.Len(t, encoded, 2)
			assert.Contains(t, encoded, entryOf(old))
			assert.Contains(t, encoded, entryOf(newFinding))
		})
	}
}

func TestEncodeStable(t *testing.T) {
	a := finding("z", "b.md", "p", "m", 4)
	b := finding("a", "b.md", "p", "m", 2)
	c := finding("a", "a.md", "p", "m <&>", 1)
	reworded := b
	reworded.Message = "reworded"
	one := Encode([]diag.Diagnostic{a, b, c, reworded})
	two := Encode([]diag.Diagnostic{c, b, a})
	assert.Equal(t, string(one), string(two), "order and duplicates do not matter")
	assert.Equal(t, `{
  "version": 1,
  "entries": [
    {
      "rule": "a",
      "file": "a.md",
      "path": "p",
      "message": "m <&>"
    },
    {
      "rule": "a",
      "file": "b.md",
      "path": "p",
      "message": "m"
    },
    {
      "rule": "z",
      "file": "b.md",
      "path": "p",
      "message": "m"
    }
  ]
}
`, string(one))
	assert.Equal(t, "{\n  \"version\": 1,\n  \"entries\": []\n}\n", string(Encode(nil)))
}

func TestLoad(t *testing.T) {
	got, err := Load(project.MemFS{})
	require.NoError(t, err)
	assert.Empty(t, got, "a missing file is an empty baseline")

	fsys := project.MemFS{File: Encode([]diag.Diagnostic{finding("r", "a.md", "p", "m", 1)})}
	got, err = Load(fsys)
	require.NoError(t, err)
	assert.Equal(t, []Entry{{Rule: "r", File: "a.md", Path: "p", Message: "m"}}, got)

	_, err = Load(project.MemFS{File: []byte("{")})
	assert.ErrorContains(t, err, File)
	_, err = Load(project.MemFS{File: []byte(`{"version":2,"entries":[]}`)})
	assert.ErrorContains(t, err, "version 2")
}

func TestLoadReadError(t *testing.T) {
	_, err := Load(errFS{})
	assert.ErrorContains(t, err, "boom")
}

// errFS fails every open with an error that is not "does not exist".
type errFS struct{}

func (errFS) Open(string) (fs.File, error) { return nil, errors.New("boom") }
