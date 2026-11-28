// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lintrun

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

func TestOptionsMatchesTheCLIsAssembly(t *testing.T) {
	fsys := os.DirFS("../../examples/reference-slice")
	p, ds, err := project.Load(fsys)
	require.NoError(t, err)
	require.NotNil(t, p)

	opts, err := Options(p, ds, fsys, true)
	require.NoError(t, err)
	assert.True(t, opts.Strict)
	assert.Len(t, opts.Generated, 7)
	assert.True(t, opts.Symbols["ios"]["TabBarIOSTests.testFiveDestinationsInOrder"])
	assert.False(t, opts.BaseRequested)
	assert.Nil(t, opts.Base)

	opts, err = Options(p, ds, fsys, false)
	require.NoError(t, err)
	assert.False(t, opts.Strict)
}

func TestOptionsWithoutAProject(t *testing.T) {
	opts, err := Options(nil, nil, project.MemFS{}, false)
	require.NoError(t, err)
	assert.Nil(t, opts.Generated)
	assert.Nil(t, opts.Symbols)
}

func TestOptionsBadBaseline(t *testing.T) {
	fsys := project.MemFS{".gantry/lint.baseline.json": []byte("{")}
	_, err := Options(nil, nil, fsys, false)
	assert.Error(t, err)
}

func TestOptionsBadSymbols(t *testing.T) {
	p := &project.Project{Config: &config.Config{Platforms: map[string]config.Platform{
		"ios": {Tests: []string{"[bad"}},
	}}}
	_, err := Options(p, nil, project.MemFS{}, false)
	assert.Error(t, err)
}

func TestTestGlobs(t *testing.T) {
	cfg := &config.Config{Platforms: map[string]config.Platform{"ios": {Tests: []string{"a"}}}}
	assert.Equal(t, map[string][]string{"ios": {"a"}}, TestGlobs(cfg))
	cfg.Core = &config.Platform{Tests: []string{"c"}}
	assert.Equal(t, map[string][]string{"ios": {"a"}, "core": {"c"}}, TestGlobs(cfg))
}

func TestEmptyProject(t *testing.T) {
	head := &project.Project{Config: &config.Config{Content: "docs/design"}}
	p := EmptyProject(head)
	assert.Same(t, head.Config, p.Config)
	assert.Empty(t, p.Rulings)
	assert.NotNil(t, p.Defects)
	assert.NotNil(t, p.Manifest)
	assert.Nil(t, p.FS, "an empty base has no files, so no baseline")
}

func TestOptionsWithLoadErrors(t *testing.T) {
	fsys := os.DirFS("../../examples/minimal")
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	opts, err := Options(p, []diag.Diagnostic{{Severity: diag.Warn}}, fsys, false)
	require.NoError(t, err)
	assert.NotNil(t, opts.Generated, "a warning is no load error")
	assert.False(t, opts.LoadErrors)
	opts, err = Options(p, []diag.Diagnostic{{Severity: diag.Error}}, fsys, false)
	require.NoError(t, err)
	assert.Nil(t, opts.Generated)
	assert.True(t, opts.LoadErrors)
	assert.NotNil(t, opts.Symbols, "the index is still built")
}

func TestHasErrors(t *testing.T) {
	assert.False(t, HasErrors(nil))
	assert.False(t, HasErrors([]diag.Diagnostic{{Severity: diag.Warn}}))
	assert.True(t, HasErrors([]diag.Diagnostic{{Severity: diag.Info}, {Severity: diag.Error}}))
}
