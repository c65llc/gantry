// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scopeConfig = `version: 1
platforms:
  ios:
    label: iOS
    tests: ["tests/ios/**/*.swift"]
core:
  tests: ["core/**/*_test.rs"]
`

func TestScope(t *testing.T) {
	res, err := Scope(Files{
		"gantry.yaml":                      scopeConfig,
		"docs/design/rulings/a.md":         "",
		"docs/design/evidence/blobs/x.png": "",
		"tests/ios/A.swift":                "",
		"src/unrelated.go":                 "",
	})
	require.NoError(t, err)
	assert.Equal(t, "docs/design", res.Content)
	assert.Equal(t, []string{"docs/design/rulings/a.md", "gantry.yaml", "tests/ios/A.swift"}, res.Read)
}

func TestScopeOptionalFiles(t *testing.T) {
	res, err := Scope(Files{
		"gantry.yaml":                 scopeConfig + "content: design\n",
		".gantry/lint.baseline.json":  "",
		".gitattributes":              "",
		"airframe.yaml":               "",
		"starboard.yaml":              "content: ui/flows\n",
		"ui/flows/screens.yaml":       "",
		"ui/flows/other.yaml":         "",
		"docs/flows/screens.yaml":     "",
		"design/evidence/blobsy/a.md": "",
		"design/evidence/blobs/a/b":   "",
		"core/x/a_test.rs":            "",
		"core/x/a.rs":                 "",
		"tests/ios/deep/B.swift":      "",
		"tests/ios/B.kt":              "",
	})
	require.NoError(t, err)
	assert.Equal(t, "design", res.Content)
	assert.Equal(t, []string{
		".gantry/lint.baseline.json", ".gitattributes", "airframe.yaml",
		"core/x/a_test.rs", "design/evidence/blobsy/a.md", "gantry.yaml",
		"starboard.yaml", "tests/ios/deep/B.swift", "ui/flows/screens.yaml",
	}, res.Read)
}

func TestScopeStarboardDefaultContent(t *testing.T) {
	for _, sb := range []string{"", "content: [\n", "content: ../out\n"} {
		res, err := Scope(Files{"gantry.yaml": "version: 1\n", "starboard.yaml": sb, "docs/flows/screens.yaml": ""})
		require.NoError(t, err)
		want := []string{"gantry.yaml", "starboard.yaml"}
		if sb == "" {
			want = []string{"docs/flows/screens.yaml", "gantry.yaml", "starboard.yaml"}
		}
		assert.Equal(t, want, res.Read, "starboard.yaml %q", sb)
	}
}

func TestScopeUnparseableConfig(t *testing.T) {
	res, err := Scope(Files{"gantry.yaml": "version: [", "docs/design/rulings/a.md": "", ".gantry/lint.baseline.json": ""})
	require.NoError(t, err)
	assert.Equal(t, "docs/design", res.Content)
	assert.Equal(t, []string{".gantry/lint.baseline.json", "gantry.yaml"}, res.Read)
}

func TestScopeContentRoots(t *testing.T) {
	// A content root of "." is the whole project.
	res, err := Scope(Files{"gantry.yaml": scopeConfig + "content: .\n", "a.md": "", "evidence/blobs/x": "", "evidence/y": ""})
	require.NoError(t, err)
	assert.Equal(t, ".", res.Content)
	assert.Equal(t, []string{"a.md", "evidence/y", "gantry.yaml"}, res.Read)

	// An invalid one reads no content, and Content is the default, but the
	// test files are still read.
	res, err = Scope(Files{"gantry.yaml": scopeConfig + "content: ../x\n", "docs/design/a.md": "", "tests/ios/A.swift": ""})
	require.NoError(t, err)
	assert.Equal(t, "docs/design", res.Content)
	assert.Equal(t, []string{"gantry.yaml", "tests/ios/A.swift"}, res.Read)
}

func TestScopeErrors(t *testing.T) {
	_, err := Scope(Files{"a": ""})
	require.ErrorIs(t, err, ErrNoProject)
}

// A host lists the whole folder, so Scope ignores a name it would never
// read (legal on POSIX, like a timestamped capture); the functions given
// the scoped files still refuse one.
func TestScopeIgnoresInvalidNames(t *testing.T) {
	f := minimal(t)
	for _, bad := range []string{"captures/a:b.png", "../a", "/abs", `a\b`, "a\x00b"} {
		f[bad] = ""
	}
	res, err := Scope(f)
	require.NoError(t, err)
	assert.Contains(t, res.Read, "docs/design/rulings/safe-area.md")
	for _, name := range res.Read {
		assert.True(t, validName(name), name)
	}

	_, err = Lint(Files{"gantry.yaml": f["gantry.yaml"], "captures/a:b.png": ""}, LintOptions{})
	require.ErrorIs(t, err, ErrInvalidPath)
}

func TestScopeBadGlobMatchesNothing(t *testing.T) {
	res, err := Scope(Files{"gantry.yaml": "version: 1\nplatforms:\n  ios:\n    label: iOS\n    tests: [\"[bad\"]\n", "[bad": ""})
	require.NoError(t, err)
	assert.Equal(t, []string{"gantry.yaml"}, res.Read)
}

func TestScopeNeverReadsABlob(t *testing.T) {
	res, err := Scope(Files{
		"gantry.yaml":                        "version: 1\nplatforms:\n  ios:\n    label: iOS\n    tests: [\"**/*.swift\"]\n",
		"docs/design/evidence/blobs/a.swift": "",
		"tests/A.swift":                      "",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"gantry.yaml", "tests/A.swift"}, res.Read)
}
