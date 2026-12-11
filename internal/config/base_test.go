// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

func TestLoadBase(t *testing.T) {
	c, ds := Load([]byte("version: 1\nbase: true\nplatforms: {web: {label: Web}, ios: {}}\n"))
	require.Empty(t, ds)
	assert.True(t, c.Base)

	c, ds = Load([]byte("version: 1\nplatforms: {web: {tests: [\"**/*.test.ts\"]}}\n"))
	require.Empty(t, ds)
	assert.False(t, c.Base, "an app is not a base")

	c, ds = Load([]byte("version: 1\nbase: false\nplatforms: {web: {tests: [\"**/*.test.ts\"]}}\ngates: {g: {run: ./g.sh, checks: [c]}}\n"))
	require.Empty(t, ds, "base: false asks nothing")
	assert.False(t, c.Base)
}

// A base has no tests, core or gates to resolve an assertion against, and
// extends nothing: base: true cannot silence assertion-unresolved in an
// app that has them.
func TestLoadBaseRefusesAnAppsKeys(t *testing.T) {
	c, ds := Load([]byte(`version: 1
base: true
platforms:
  web:
    tests: ["**/*.test.ts"]
  ios:
    label: iOS
    tests: []
core:
  tests: ["core/**/*_test.go"]
gates:
  chrome: {run: ./gate.sh, checks: [grey]}
extends: {name: suite, repo: ., commit: ` + sha + `}
`))
	assert.Nil(t, c)
	type got struct {
		Rule, Path string
		Line       int
	}
	var all []got
	for _, d := range ds {
		assert.Equal(t, diag.Error, d.Severity)
		assert.Contains(t, d.Message, d.Path+": base: true marks a base")
		all = append(all, got{d.Rule, d.Path, d.Line})
	}
	assert.ElementsMatch(t, []got{
		{"config-invalid", "platforms.web.tests", 5},
		{"config-invalid", "platforms.ios.tests", 8},
		{"config-invalid", "core", 9},
		{"config-invalid", "gates", 11},
		{ExtendsInvalid, "extends", 13},
	}, all)
}

func TestLoadBaseNotBoolean(t *testing.T) {
	_, ds := Load([]byte("version: 1\nbase: yes please\nplatforms: {web: {tests: [x]}}\n"))
	require.Len(t, ds, 1, "the schema's finding alone")
	assert.Equal(t, "config-invalid", ds[0].Rule)
	assert.Equal(t, "base", ds[0].Path)
}
