// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

// specExample is the design spec's section 6.2 file, with each gate given
// the checks it reports.
const specExample = `version: 1
content: docs/design
platforms:
  web:     { label: Web,     tests: ["apps/**/*.test.ts", "apps/**/e2e/**/*.ts"] }
  macos:   { label: macOS,   tests: ["shells/apple/**/Tests/**/*.swift"] }
  ios:     { label: iOS,     tests: ["shells/apple/**/*IOSTests*.swift"] }
  android: { label: Android, tests: ["shells/android/**/src/*Test/**/*.kt"] }
  windows: { label: Windows, tests: ["shells/windows/**/*.Tests/**/*.cs"] }
core:
  tests: ["crates/**/*.rs", "packages/**/*.test.ts"]
appearances: [light, dark]
ids:
  defect: { prefix: "D-", width: 4 }
  pass:   { width: 3 }
rulings:
  owners: [os, system, split]
  required: [noun, owner, cells, assertion]
defects:
  severities: [blocking, polish, future]
  classes:
    unruled:       { owes: { anyOf: [amendment] } }
    unread:        { owes: { anyOf: [assertion] } }
    mistranslated: { owes: { anyOf: [primer] } }
    contested:     { owes: { anyOf: [amendment] } }
    unwired:       { owes: { anyOf: [assertion] } }
    unseen:        { owes: { anyOf: [gate, assertion], assertionKinds: [ui-test] } }
    residue:       { owes: { anyOf: [gate] } }
apps: [slides, tasks, wiki, edit, drafts, review]
gates:
  chrome:            { run: "node scripts/check-chrome-gate.mjs --json", checks: [pattern-has-row] }
  retired-treatments: { run: "node scripts/check-retired-treatments.mjs --json", checks: [css, native] }
evidence:
  store: { backend: lfs }
lint:
  rules: { evidence-unreferenced: warn, ruling-without-evidence: off }
`

// minimalYAML is the smallest valid file; tests append to it.
const minimalYAML = "version: 1\nplatforms:\n  web: {}\n"

func TestLoadSpecExample(t *testing.T) {
	cfg, ds := Load([]byte(specExample))
	require.Empty(t, ds)
	require.NotNil(t, cfg)

	assert.Equal(t, 1, cfg.Version)
	assert.Equal(t, "docs/design", cfg.Content)
	assert.Equal(t, []string{"web", "macos", "ios", "android", "windows"}, cfg.PlatformOrder)
	assert.Equal(t, Platform{Label: "macOS", Tests: []string{"shells/apple/**/Tests/**/*.swift"}}, cfg.Platforms["macos"])
	require.NotNil(t, cfg.Core)
	assert.Equal(t, []string{"crates/**/*.rs", "packages/**/*.test.ts"}, cfg.Core.Tests)
	assert.Equal(t, []string{"light", "dark"}, cfg.Appearances)
	assert.Equal(t, []string{"slides", "tasks", "wiki", "edit", "drafts", "review"}, cfg.Apps)
	assert.Equal(t, IDFormat{Prefix: "D-", Width: 4}, cfg.DefectID)
	assert.Equal(t, 3, cfg.PassWidth)
	assert.Equal(t, []string{"os", "system", "split"}, cfg.Owners)
	assert.Equal(t, []string{"noun", "owner", "cells", "assertion"}, cfg.RequiredRulingFields)
	assert.Equal(t, []string{"blocking", "polish", "future"}, cfg.Severities)
	assert.Equal(t, []string{"unruled", "unread", "mistranslated", "contested", "unwired", "unseen", "residue"}, cfg.ClassOrder)
	assert.Equal(t, []string{"gate", "assertion"}, cfg.Classes["unseen"].AnyOf)
	assert.Equal(t, []string{"ui-test"}, cfg.Classes["unseen"].AssertionKinds)
	assert.Empty(t, cfg.Classes["unseen"].AllOf)
	assert.Equal(t, "lfs", cfg.EvidenceBackend)
	assert.Equal(t, 300*time.Second, cfg.Gates["chrome"].Timeout)
	assert.Equal(t, []string{"css", "native"}, cfg.Gates["retired-treatments"].Checks)
	assert.Equal(t, "node scripts/check-chrome-gate.mjs --json", cfg.Gates["chrome"].Run)
	assert.Equal(t, map[string]diag.Severity{"evidence-unreferenced": diag.Warn, "ruling-without-evidence": diag.Off}, cfg.Rules)
}

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, ds := Load([]byte(minimalYAML))
	require.Empty(t, ds)
	assert.Equal(t, "docs/design", cfg.Content)
	assert.Equal(t, Platform{Label: "web"}, cfg.Platforms["web"], "label defaults to the key")
	assert.Nil(t, cfg.Core)
	assert.Equal(t, IDFormat{Prefix: "D-", Width: 4}, cfg.DefectID)
	assert.Equal(t, 3, cfg.PassWidth)
	assert.Equal(t, DefaultOwners, cfg.Owners)
	assert.Equal(t, DefaultRequired, cfg.RequiredRulingFields)
	assert.Equal(t, DefaultSeverities, cfg.Severities)
	assert.Equal(t, "lfs", cfg.EvidenceBackend)
	assert.Empty(t, cfg.Classes)
	assert.Empty(t, cfg.Gates)
	assert.Empty(t, cfg.Rules)

	// The default lists are copies: a caller cannot change the defaults.
	cfg.Owners[0] = "changed"
	assert.Equal(t, "os", DefaultOwners[0])
}

func TestLoadGateTimeoutAndAllOf(t *testing.T) {
	cfg, ds := Load([]byte(minimalYAML + `defects:
  classes:
    c: { owes: { allOf: [primer, gate] } }
gates:
  slow: { run: "x", timeout: 5m }
  quick: { run: "y", timeout: 90s }
`))
	require.Empty(t, ds)
	assert.Equal(t, []string{"primer", "gate"}, cfg.Classes["c"].AllOf)
	assert.Empty(t, cfg.Classes["c"].AnyOf)
	assert.Equal(t, 5*time.Minute, cfg.Gates["slow"].Timeout)
	assert.Equal(t, 90*time.Second, cfg.Gates["quick"].Timeout)
}

func TestLoadRejectsUnknownBackend(t *testing.T) {
	_, ds := Load([]byte(minimalYAML + "evidence:\n  store: {backend: s3}\n"))
	require.Len(t, ds, 1)
	d := ds[0]
	assert.Equal(t, "config-invalid", d.Rule)
	assert.Equal(t, diag.Error, d.Severity)
	assert.Equal(t, "gantry.yaml", d.File)
	assert.Equal(t, "evidence.store.backend", d.Path)
	assert.Equal(t, 5, d.Line)
	assert.Contains(t, d.Message, "lfs")
	assert.Equal(t, "https://gantry.uijig.com/rules/config-invalid/", d.Docs)
}

func TestLoadRejectsCoreAsCellPlatform(t *testing.T) {
	cfg, ds := Load([]byte("version: 1\nplatforms:\n  web: {}\n  core: {}\n"))
	assert.Nil(t, cfg)
	require.Len(t, ds, 1)
	assert.Equal(t, "config-invalid", ds[0].Rule)
	assert.Equal(t, "platforms.core", ds[0].Path)
	assert.Equal(t, 4, ds[0].Line)
	assert.Contains(t, ds[0].Message, "reserved")
}

func TestLoadRejectsAlias(t *testing.T) {
	for name, src := range map[string]string{
		"alias":  "version: 1\nplatforms:\n  web: &w {}\n  ios: *w\n",
		"anchor": "version: 1\nplatforms:\n  web: &w {}\n",
		"merge":  "version: 1\nplatforms:\n  web: {<<: {label: x}}\n",
	} {
		cfg, ds := Load([]byte(src))
		assert.Nil(t, cfg, name)
		require.NotEmpty(t, ds, name)
		for _, d := range ds {
			assert.Equal(t, "yaml-alias-not-allowed", d.Rule, name)
		}
	}
	_, ds := Load([]byte("version: 1\nplatforms:\n  web: &w {}\n  ios: *w\n"))
	require.Len(t, ds, 2)
	assert.Contains(t, ds[0].Message, "anchors are not allowed (&w)")
	assert.Contains(t, ds[1].Message, "aliases are not allowed (*w)")
}

func TestLoadYAMLSyntax(t *testing.T) {
	for name, src := range map[string]string{
		"broken":    "version: [1\n",
		"two docs":  minimalYAML + "---\nversion: 1\n",
		"bad doc 2": minimalYAML + "---\nversion: [\n",
	} {
		cfg, ds := Load([]byte(src))
		assert.Nil(t, cfg, name)
		require.Len(t, ds, 1, name)
		assert.Equal(t, "yaml-syntax", ds[0].Rule, name)
	}
	_, ds := Load([]byte(minimalYAML + "---\nversion: 1\n"))
	assert.Equal(t, 4, ds[0].Line)
	assert.Contains(t, ds[0].Message, "one YAML document")
}

func TestLoadDuplicateKey(t *testing.T) {
	cfg, ds := Load([]byte("version: 1\nplatforms:\n  web: {}\n  web: {}\n"))
	assert.Nil(t, cfg)
	require.Len(t, ds, 1)
	assert.Equal(t, "config-invalid", ds[0].Rule)
	assert.Equal(t, 4, ds[0].Line)
	assert.Contains(t, ds[0].Message, "already defined")
}

func TestLoadEmptyAndWrongShape(t *testing.T) {
	for name, src := range map[string]string{"empty": "", "list": "- a\n", "comment": "# nothing\n"} {
		cfg, ds := Load([]byte(src))
		assert.Nil(t, cfg, name)
		require.NotEmpty(t, ds, name)
		assert.Equal(t, "config-invalid", ds[0].Rule, name)
	}
}

func TestLoadSchemaViolations(t *testing.T) {
	tests := []struct {
		name, src, path, contains string
	}{
		{"unknown top key", minimalYAML + "colour: red\n", "colour", "unknown key colour"},
		{"unknown platform key", "version: 1\nplatforms:\n  web: {colour: red}\n", "platforms.web.colour", "unknown key colour"},
		{"missing platforms", "version: 1\n", "", "platforms"},
		{"no platforms", "version: 1\nplatforms: {}\n", "platforms", "minProperties"},
		{"wrong version", "version: 2\nplatforms:\n  web: {}\n", "version", "1"},
		{"bad platform key", "version: 1\nplatforms:\n  Web: {}\n", "platforms.Web", "kebab-case"},
		{"empty app", minimalYAML + "apps: [\"\"]\n", "apps[0]", "minLength"},
		{"duplicate app", minimalYAML + "apps: [a, a]\n", "apps", "are equal"},
		{"zero width", minimalYAML + "ids:\n  pass: {width: 0}\n", "ids.pass.width", "minimum"},
		{"unknown owed kind", minimalYAML + "defects:\n  classes:\n    c: { owes: { anyOf: [nap] } }\n", "defects.classes.c.owes.anyOf[0]", "must be one of"},
		{"empty owed list", minimalYAML + "defects:\n  classes:\n    c: { owes: { anyOf: [] } }\n", "defects.classes.c.owes.anyOf", "minItems"},
		{"unknown assertion kind", minimalYAML + "defects:\n  classes:\n    c: { owes: { anyOf: [gate], assertionKinds: [vibes] } }\n", "defects.classes.c.owes.assertionKinds[0]", "must be one of"},
		{"class without owes", minimalYAML + "defects:\n  classes:\n    c: {}\n", "defects.classes.c", "owes"},
		{"gate without run", minimalYAML + "gates:\n  g: {}\n", "gates.g", "run"},
		{"bad timeout", minimalYAML + "gates:\n  g: {run: x, timeout: 0s}\n", "gates.g.timeout", "does not match"},
		{"bad check id", minimalYAML + "gates:\n  g: {run: x, checks: [Bad_Id]}\n", "gates.g.checks[0]", "does not match"},
		{"rule severity", minimalYAML + "lint:\n  rules: {some-rule: loud}\n", "lint.rules.some-rule", "must be one of"},
		{"rule key", minimalYAML + "lint:\n  rules: {Some_Rule: warn}\n", "lint.rules.Some_Rule", "kebab-case"},
	}
	for _, tt := range tests {
		cfg, ds := Load([]byte(tt.src))
		assert.Nil(t, cfg, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, "config-invalid", ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
		assert.Positive(t, ds[0].Line, tt.name)
	}
}

func TestLoadOwesNeedsExactlyOneOf(t *testing.T) {
	for name, owes := range map[string]string{
		"neither": "{ assertionKinds: [ui-test] }",
		"both":    "{ anyOf: [gate], allOf: [gate] }",
	} {
		cfg, ds := Load([]byte(minimalYAML + "defects:\n  classes:\n    c: { owes: " + owes + " }\n"))
		assert.Nil(t, cfg, name)
		require.Len(t, ds, 1, name)
		assert.Equal(t, "config-invalid", ds[0].Rule, name)
		assert.Equal(t, "defects.classes.c.owes", ds[0].Path, name)
		assert.Equal(t, 6, ds[0].Line, name)
		assert.Contains(t, ds[0].Message, "exactly one of anyOf or allOf", name)
	}
}

func TestLoadReportsEveryProblemSorted(t *testing.T) {
	_, ds := Load([]byte("version: 1\nplatforms:\n  web: {}\n  core: {}\nbogus: 1\nevidence: {store: {backend: s3}}\n"))
	require.Len(t, ds, 3)
	lines := []int{ds[0].Line, ds[1].Line, ds[2].Line}
	assert.Equal(t, []int{4, 5, 6}, lines)
}

func TestLoadAirframeRoots(t *testing.T) {
	cfg, ds := Load([]byte("version: 1\nplatforms: {web: {}}\n"))
	require.Empty(t, ds)
	assert.Nil(t, cfg.Airframe)
	assert.Equal(t, []string{"."}, cfg.AirframeRoots(), "the root's airframe.yaml by default")

	cfg, ds = Load([]byte("version: 1\nplatforms: {web: {}}\nairframe: [., web/app/]\n"))
	require.Empty(t, ds)
	assert.Equal(t, []string{".", "web/app"}, cfg.Airframe, "cleaned")
	assert.Equal(t, []string{".", "web/app"}, cfg.AirframeRoots())

	for name, src := range map[string]string{
		"escaping":  "version: 1\nplatforms: {web: {}}\nairframe: [../other]\n",
		"absolute":  "version: 1\nplatforms: {web: {}}\nairframe: [/srv/app]\n",
		"backslash": "version: 1\nplatforms: {web: {}}\nairframe: ['web\\app']\n",
		"empty":     "version: 1\nplatforms: {web: {}}\nairframe: []\n",
		"not list":  "version: 1\nplatforms: {web: {}}\nairframe: web/app\n",
	} {
		cfg, ds := Load([]byte(src))
		assert.Nil(t, cfg, name)
		require.NotEmpty(t, ds, name)
		assert.Equal(t, "config-invalid", ds[0].Rule, name)
	}
}

func TestFigmaFilesConfig(t *testing.T) {
	cfg, ds := Load([]byte(minimalYAML + "figma:\n  files: [ExampleKey, Another123]\n"))
	require.Empty(t, ds)
	assert.Equal(t, []string{"ExampleKey", "Another123"}, cfg.FigmaFiles)
	for _, value := range []string{"[bad-key]", "[ExampleKey, ExampleKey]", "[\"example/key\"]"} {
		_, ds := Load([]byte(minimalYAML + "figma:\n  files: " + value + "\n"))
		require.NotEmpty(t, ds, value)
		assert.Equal(t, "config-invalid", ds[0].Rule)
	}
}

func TestFigmaCommentTagConfig(t *testing.T) {
	cfg, findings := Load([]byte(minimalYAML + "figma: {commentTag: '#design-review'}\n"))
	require.Empty(t, findings)
	assert.Equal(t, "#design-review", cfg.FigmaCommentTag)
	cfg, findings = Load([]byte(minimalYAML + "figma: {commentTag: 'two tags'}\n"))
	require.Nil(t, cfg)
	require.NotEmpty(t, findings)
	assert.Equal(t, "config-invalid", findings[0].Rule)
}

func TestPenpotInstanceAndKnownFilesConfig(t *testing.T) {
	config, findings := Load([]byte(minimalYAML + "penpot:\n  baseUrl: https://DESIGN.example.test:443/\n  files: [12345678-1234-1234-1234-123456789ABC]\n"))
	require.Empty(t, findings)
	assert.Equal(t, "https://design.example.test", config.PenpotBaseURL)
	assert.Equal(t, []string{"12345678-1234-1234-1234-123456789abc"}, config.PenpotFiles)
	for _, fragment := range []string{
		"baseUrl: https://user:fixture-private@design.example.test",
		"baseUrl: http://design.example.test",
		"files: [bad]",
		"files: [12345678-1234-1234-1234-123456789ABC, 12345678-1234-1234-1234-123456789abc]",
		"token: fixture-private",
	} {
		_, findings := Load([]byte(minimalYAML + "penpot:\n  " + fragment + "\n"))
		require.NotEmpty(t, findings, fragment)
		for _, finding := range findings {
			assert.Equal(t, "config-invalid", finding.Rule)
			assert.NotContains(t, finding.Message, "fixture-private")
		}
	}
}
