// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package baseline

import (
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

func TestApplySuppressesExactMatch(t *testing.T) {
	ds := []diag.Diagnostic{
		finding("r", "a.md", "p", "m", 3),
		finding("r", "a.md", "p", "m", 9), // a moved line is the same finding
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
		finding("r", "a.md", "p", "changed", 1),
	} {
		kept, n := Apply([]diag.Diagnostic{d}, b)
		assert.Equal(t, []diag.Diagnostic{d}, kept)
		assert.Zero(t, n)
	}
	kept, n := Apply([]diag.Diagnostic{finding("r", "a.md", "p", "m", 1)}, nil)
	assert.Len(t, kept, 1)
	assert.Zero(t, n)
}

func TestEncodeStable(t *testing.T) {
	a := finding("z", "b.md", "p", "m", 4)
	b := finding("a", "b.md", "p", "m", 2)
	c := finding("a", "a.md", "p", "m <&>", 1)
	one := Encode([]diag.Diagnostic{a, b, c, b})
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
