// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sha = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6"

func TestLoadExtends(t *testing.T) {
	c, ds := Load([]byte(`version: 1
platforms: {web: {}, ios: {}}
extends:
  name: suite
  repo: https://example.com/suite.git
  commit: ` + sha + `
  path: app-design
  overrides:
    - {ruling: no-accent, reason: The kiosk is branded.}
  exempt:
    - ruling: no-footer
      platforms: [ios]
      reason: iOS has a toolbar.
    - {ruling: whole, reason: Not here.}
`))
	require.Empty(t, ds)
	require.NotNil(t, c.Extends)
	e := c.Extends
	assert.Equal(t, "suite", e.Name)
	assert.Equal(t, "https://example.com/suite.git", e.Repo)
	assert.Equal(t, sha, e.Commit)
	assert.Equal(t, "app-design", e.Path)
	assert.Equal(t, 3, e.Line)
	assert.Equal(t, []Override{{Ruling: "no-accent", Reason: "The kiosk is branded.", Line: 9}}, e.Overrides)
	assert.Equal(t, []Exempt{
		{Ruling: "no-footer", Platforms: []string{"ios"}, Reason: "iOS has a toolbar.", Line: 11},
		{Ruling: "whole", Reason: "Not here.", Line: 14},
	}, e.Exempt)
	assert.Equal(t, `base "suite" (path app-design)`, e.Label())
	e.Path = ""
	assert.Equal(t, `base "suite"`, e.Label())

	c, ds = Load([]byte("version: 1\nplatforms: {web: {}}\n"))
	require.Empty(t, ds)
	assert.Nil(t, c.Extends)
}

func TestLoadExtendsInvalid(t *testing.T) {
	block := func(s string) string { return "version: 1\nplatforms: {web: {}}\nextends:\n" + s }
	for _, tc := range []struct{ name, src, path, msg string }{
		{"short commit", block("  name: suite\n  repo: r\n  commit: abc123\n"), "extends.commit", "does not match pattern"},
		{"no repo", block("  name: suite\n  commit: " + sha + "\n"), "extends", "missing property 'repo'"},
		{"bad name", block("  name: Suite\n  repo: r\n  commit: " + sha + "\n"), "extends.name", "does not match pattern"},
		{"unknown key", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  branch: main\n"), "extends.branch", "unknown key branch"},
		{"root path", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  path: .\n"), "extends.path", "names the repository's root"},
		{"unclean path", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  path: a/../b\n"), "extends.path", "must be a clean folder"},
		{"escaping path", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  path: ../b\n"), "extends.path", "must be a clean folder"},
		{"backslash path", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  path: a\\b\n"), "extends.path", "must be a clean folder"},
		{"blank reason", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  exempt:\n    - {ruling: x, reason: \" \"}\n"), "extends.exempt[0].reason", "the reason is blank"},
		{"no reason", block("  name: suite\n  repo: r\n  commit: " + sha + "\n  overrides:\n    - {ruling: x}\n"), "extends.overrides[0]", "missing property 'reason'"},
		{"content in vendor", "version: 1\ncontent: .gantry/base/x\nplatforms: {web: {}}\n", "content", "inside .gantry/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, ds := Load([]byte(tc.src))
			assert.Nil(t, c)
			require.NotEmpty(t, ds)
			assert.Equal(t, ExtendsInvalid, ds[0].Rule)
			assert.Equal(t, tc.path, ds[0].Path)
			assert.Contains(t, ds[0].Message, tc.msg)
		})
	}
	// Another key's problem stays config-invalid.
	_, ds := Load([]byte("version: 1\nplatforms: {web: {}}\nextends: {name: suite, repo: r, commit: " + sha + "}\nbogus: 1\n"))
	require.Len(t, ds, 1)
	assert.Equal(t, "config-invalid", ds[0].Rule)
	// A non-mapping extends is the schema's to report.
	_, ds = Load([]byte("version: 1\nplatforms: {web: {}}\nextends: [x]\n"))
	require.NotEmpty(t, ds)
	assert.Equal(t, ExtendsInvalid, ds[0].Rule)
}
