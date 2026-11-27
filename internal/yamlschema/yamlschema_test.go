// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package yamlschema

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
)

func TestLocateAndChild(t *testing.T) {
	root, ds := Decode("f.yaml", []byte("a:\n  b: [x, y]\n"))
	require.Empty(t, ds)
	path, line := Locate(root, []string{"a", "b", "1"})
	assert.Equal(t, "a.b[1]", path)
	assert.Equal(t, 2, line)

	// A location the tree does not hold stops at the deepest node found.
	path, line = Locate(root, []string{"a", "zzz"})
	assert.Equal(t, "a", path)
	assert.Equal(t, 2, line)
	assert.Nil(t, Child(root, "zzz"))
	assert.Nil(t, Child(Child(Child(root, "a"), "b"), "9"))
	assert.Nil(t, Child(Child(Child(root, "a"), "b"), "x"))
	assert.Nil(t, Child(Child(Child(root, "a"), "b").Content[0], "k"))
	assert.Nil(t, Keys(root, "a", "zzz"))
	assert.Equal(t, []string{"b"}, Keys(root, "a"))
}

func TestDecodeDiagnostics(t *testing.T) {
	tests := []struct {
		name, src, rule, contains string
		line                      int
	}{
		{"syntax", "a: [1\n", "yaml-syntax", "", 0},
		{"two documents", "a: 1\n---\na: 2\n", "yaml-syntax", "f.yaml must hold one YAML document", 2},
		{"bad second", "a: 1\n---\na: [\n", "yaml-syntax", "", 0},
		{"anchor", "a: &x 1\n", "yaml-alias-not-allowed", "anchors are not allowed (&x)", 1},
		{"alias", "a: &x 1\nb: *x\n", "yaml-alias-not-allowed", "", 1},
		{"merge", "a: {<<: {b: 1}}\n", "yaml-alias-not-allowed", "merge keys", 1},
	}
	for _, tt := range tests {
		root, ds := Decode("f.yaml", []byte(tt.src))
		assert.Nil(t, root, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, tt.rule, ds[0].Rule, tt.name)
		assert.Equal(t, "f.yaml", ds[0].File, tt.name)
		assert.Equal(t, diag.Error, ds[0].Severity, tt.name)
		assert.Equal(t, diag.DocsURL(tt.rule), ds[0].Docs, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
		if tt.line > 0 {
			assert.Equal(t, tt.line, ds[0].Line, tt.name)
		}
	}
}

func TestDecodeEmpty(t *testing.T) {
	root, ds := Decode("f.yaml", nil)
	require.Empty(t, ds)
	require.NotNil(t, root)
	assert.Zero(t, root.Kind)
}

func TestGenericTurnsTimestampsIntoStrings(t *testing.T) {
	root, ds := Decode("f.yaml", []byte("date: 2026-09-15\nn: 3\ns: x\n"))
	require.Empty(t, ds)
	g, err := Generic(root)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"date": "2026-09-15", "n": 3, "s": "x"}, g)
	// The tree itself is left alone.
	assert.Equal(t, "!!timestamp", Child(root, "date").Tag)
}

func TestGenericDuplicateKey(t *testing.T) {
	root, ds := Decode("f.yaml", []byte("a: 1\na: 2\n"))
	require.Empty(t, ds)
	_, err := Generic(root)
	require.Error(t, err)
	assert.Equal(t, 2, Line(err))
	assert.Contains(t, Message(err), "already defined")
}

func TestLineAndMessageWithoutALine(t *testing.T) {
	assert.Zero(t, Line(errors.New("boom")))
	assert.Equal(t, "boom", Message(errors.New("boom")))
}

func TestValidateConfigSchema(t *testing.T) {
	src := []byte("version: 2\nplatforms:\n  Web: {}\n  web: {colour: red}\n")
	root, ds := Decode("g.yaml", src)
	require.Empty(t, ds)
	g, err := Generic(root)
	require.NoError(t, err)
	ds = Validate(Options{File: "g.yaml", Rule: "x-invalid"}, schema.Config(), root, g)
	require.Len(t, ds, 3)
	for _, d := range ds {
		assert.Equal(t, "x-invalid", d.Rule)
		assert.Equal(t, "g.yaml", d.File)
	}
	byPath := map[string]diag.Diagnostic{}
	for _, d := range ds {
		byPath[d.Path] = d
	}
	assert.Contains(t, byPath["version"].Message, "version:")
	assert.Equal(t, 1, byPath["version"].Line)
	assert.Contains(t, byPath["platforms.Web"].Message, "kebab-case")
	assert.Contains(t, byPath["platforms.web.colour"].Message, "unknown key colour")
	assert.Equal(t, 4, byPath["platforms.web.colour"].Line)
}

func TestValidateUnionMessage(t *testing.T) {
	src := []byte("version: 1\nplatforms: {web: {}}\ndefects:\n  classes:\n    c: { owes: { anyOf: [gate], allOf: [gate] } }\n")
	root, _ := Decode("g.yaml", src)
	g, err := Generic(root)
	require.NoError(t, err)

	ds := Validate(Options{File: "g.yaml", Rule: "x"}, schema.Config(), root, g)
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "does not match exactly one of the allowed forms")

	ds = Validate(Options{File: "g.yaml", Rule: "x", Union: func(p string) string { return "custom " + p }}, schema.Config(), root, g)
	require.Len(t, ds, 1)
	assert.Equal(t, "defects.classes.c.owes: custom defects.classes.c.owes", ds[0].Message)
}

func TestValidatePasses(t *testing.T) {
	root, _ := Decode("g.yaml", []byte("version: 1\nplatforms: {web: {}}\n"))
	g, err := Generic(root)
	require.NoError(t, err)
	assert.Empty(t, Validate(Options{File: "g.yaml", Rule: "x"}, schema.Config(), root, g))
}

func TestLines(t *testing.T) {
	root, _ := Decode("f.yaml", []byte("a:\n  b: [x, y]\n  c:\n    d: 1\nz: 2\n"))
	assert.Equal(t, map[string]int{
		"a": 1, "a.b": 2, "a.b[0]": 2, "a.b[1]": 2, "a.c": 3, "a.c.d": 4, "z": 5,
	}, Lines(root))
	assert.Empty(t, Lines(&yaml.Node{}))
}

func TestShift(t *testing.T) {
	root, _ := Decode("f.yaml", []byte("a:\n  b: 1\n"))
	Shift(root, 10)
	assert.Equal(t, 11, root.Line)
	assert.Equal(t, 12, Child(root, "a").Line)
}
