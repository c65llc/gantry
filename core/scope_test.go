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

func TestScopeListsAirframe(t *testing.T) {
	listing := func(airframe string) Files {
		return Files{
			"gantry.yaml":                        "version: 1\n",
			"airframe.yaml":                      airframe,
			"design-system/base.tokens.json":     "",
			"design-system/a/b/c.tokens.json":    "",
			"design-system/tokens.json":          "",
			"design-system/components/card.yaml": "",
			"design-system/components/card.json": "",
			"design-system/components/x/y.yaml":  "",
			"design-system/components/.yaml":     "",
			"design-system/readme.yaml":          "",
			"other/base.tokens.json":             "",
			"ds2/base.tokens.json":               "",
			"ds2/components/pill.yaml":           "",
			"design-systemic/z.tokens.json":      "",
			"src/main.go":                        "",
			"airframe.lock.json":                 "",
		}
	}
	for name, tc := range map[string]struct {
		airframe string
		want     []string
	}{
		"default content": {"version: 1\n", []string{
			"airframe.lock.json", "airframe.yaml", "design-system/a/b/c.tokens.json", "design-system/base.tokens.json",
			"design-system/components/card.yaml", "gantry.yaml",
		}},
		"named content": {"content: ds2/\n", []string{
			"airframe.lock.json", "airframe.yaml", "ds2/base.tokens.json", "ds2/components/pill.yaml", "gantry.yaml",
		}},
		"unreadable config": {"content: [\n", []string{"airframe.yaml", "gantry.yaml"}},
		"escaping content":  {"content: ../x\n", []string{"airframe.yaml", "gantry.yaml"}},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Scope(listing(tc.airframe))
			require.NoError(t, err)
			assert.Equal(t, tc.want, res.Read)
		})
	}

	t.Run("the root as content", func(t *testing.T) {
		res, err := Scope(Files{
			"gantry.yaml": "version: 1\ncontent: docs\n", "airframe.yaml": "content: .\n",
			"a.tokens.json": "", "components/c.yaml": "", "src/b.tokens.json": "", "src/components/c.yaml": "",
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"a.tokens.json", "airframe.yaml", "components/c.yaml", "gantry.yaml", "src/b.tokens.json"}, res.Read)
	})
	t.Run("another Airframe project", func(t *testing.T) {
		files := Files{
			"gantry.yaml": "version: 1\nplatforms: {web: {}}\nairframe: [., web/app]\n", "airframe.yaml": "version: 1\n",
			"design-system/a.tokens.json": "", "web/app/airframe.yaml": "", "web/app/airframe.lock.json": "",
			"web/app/tokens/b.tokens.json": "", "web/app/x/components/c.yaml": "", "web/app/src/main.ts": "",
			"web/other/d.tokens.json": "",
		}
		res, err := Scope(files)
		require.NoError(t, err)
		assert.Equal(t, []string{
			"airframe.yaml", "design-system/a.tokens.json", "gantry.yaml", "web/app/airframe.lock.json",
			"web/app/airframe.yaml", "web/app/tokens/b.tokens.json", "web/app/x/components/c.yaml",
		}, res.Read, "with no contents for its airframe.yaml, every token and component file under the folder")

		files["web/app/airframe.yaml"] = "content: tokens\n"
		res, err = Scope(files)
		require.NoError(t, err)
		assert.NotContains(t, res.Read, "web/app/x/components/c.yaml", "with them, its content directory's")
		assert.Contains(t, res.Read, "web/app/tokens/b.tokens.json")
	})
	t.Run("airframe.yaml not listed", func(t *testing.T) {
		res, err := Scope(Files{"gantry.yaml": "version: 1\n", "design-system/a.tokens.json": ""})
		require.NoError(t, err)
		assert.Equal(t, []string{"gantry.yaml"}, res.Read)
	})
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

func TestScopeIncludesCitationFiles(t *testing.T) {
	res, err := Scope(Files{
		"gantry.yaml":        scopeConfig + "lint:\n  citations: ['src/**/*.go', '.git/**']\n",
		"src/nested/read.go": "// primer:ios:missing",
		"src/other.txt":      "ruling:missing",
		".git/config":        "",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"gantry.yaml", "src/nested/read.go"}, res.Read)
}

func TestScopeDefaultCitationInventory(t *testing.T) {
	f := Files{
		"gantry.yaml":              "version: 1\nplatforms: {web: {}}\nlint:\n  retiredPaths: {old.md: new.md}\n",
		".gitignore":               "private/\n.gitignore\n",
		"src/.gitignore":           "[[:digit:]]-scratch/\n",
		"src/live.go":              "",
		"src/7-scratch/copy.go":    "",
		"private/copy.go":          "",
		"node_modules/pkg/copy.go": "",
		"packages/p/dist/copy.go":  "",
	}
	got, err := Scope(f)
	require.NoError(t, err)
	assert.Equal(t, []string{".gitignore", "src/.gitignore"}, got.Ignore)
	assert.Equal(t, []string{".gitignore", "gantry.yaml", "src/.gitignore", "src/live.go"}, got.Read)
	f["gantry.yaml"] += "  citations: ['packages/**/copy.go']\n"
	got, err = Scope(f)
	require.NoError(t, err)
	assert.Empty(t, got.Ignore)
	assert.Contains(t, got.Read, "packages/p/dist/copy.go")
}

const unlistedConfig = "version: 1\nplatforms:\n  web: {}\n"

func TestScopeKeepsUnlistedAirframeConfigs(t *testing.T) {
	listing := Files{
		"gantry.yaml":                     unlistedConfig,
		"website/airframe.yaml":           "",
		"web/app/x/airframe.yaml":         "",
		"a/b/c/d/airframe.yaml":           "",
		"node_modules/pkg/airframe.yaml":  "",
		".gantry/base/site/airframe.yaml": "",
		"website/src/page.astro":          "",
	}
	res, err := Scope(listing)
	require.NoError(t, err)
	assert.Contains(t, res.Read, "website/airframe.yaml", "sibling-unlisted looks for it")
	assert.Contains(t, res.Read, "web/app/x/airframe.yaml")
	assert.NotContains(t, res.Read, "a/b/c/d/airframe.yaml", "deeper than the rule looks")
	assert.NotContains(t, res.Read, "node_modules/pkg/airframe.yaml")
	assert.NotContains(t, res.Read, ".gantry/base/site/airframe.yaml")
	assert.NotContains(t, res.Read, "website/src/page.astro")

	// Listed, or a root project: nothing to look for.
	listing["gantry.yaml"] = unlistedConfig + "airframe: [web/app/x]\n"
	res, err = Scope(listing)
	require.NoError(t, err)
	assert.NotContains(t, res.Read, "website/airframe.yaml")
	listing["gantry.yaml"] = unlistedConfig
	listing["airframe.yaml"] = "version: 1\n"
	res, err = Scope(listing)
	require.NoError(t, err)
	assert.NotContains(t, res.Read, "website/airframe.yaml")
}

func TestScopedLintWarnsOfAnUnlistedAirframeProject(t *testing.T) {
	listing := Files{
		"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n  ios: {}\n",
		"docs/design/rulings/tab-bar.md": "---\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\ncells:\n" +
			"  web: \"n/a: web has no tab bar\"\n  ios: i\nassertions:\n  - {kind: ui-test, ref: T.a, platform: ios}\n---\n@component:site-button\n",
		"website/airframe.yaml":  "version: 1\n",
		"website/src/page.astro": "",
	}
	res, err := Scope(listing)
	require.NoError(t, err)
	scoped := Files{}
	for _, name := range res.Read {
		scoped[name] = listing[name]
	}
	lint, err := Lint(scoped, LintOptions{})
	require.NoError(t, err)
	var found bool
	for _, d := range lint.Diagnostics {
		found = found || d.Rule == "sibling-unlisted"
	}
	assert.True(t, found, "a host that lints only the scoped files still warns: %v", lint.Diagnostics)
}
