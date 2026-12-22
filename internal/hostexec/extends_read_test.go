// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/c65llc/gantry/internal/project"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadBaseRefusesAnUncachedPinWithoutCreatingACache(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cacheRoot := filepath.Join(t.TempDir(), "absent-cache")
	t.Setenv(CacheEnv, cacheRoot)
	t.Setenv(ExtendsDirEnv, "")
	t.Setenv(OfflineEnv, "")
	read, err := (ExtendsSource{}).ReadBase(rootFS{root: t.TempDir()}, ext(suite, first))
	require.ErrorIs(t, err, ErrOffline)
	assert.Nil(t, read.FS)
	_, err = os.Stat(cacheRoot)
	require.ErrorIs(t, err, fs.ErrNotExist, "the provenance read cannot initialize or fetch a cache")
}

func TestReadBaseUsesTheActualCachedPinWithoutFetching(t *testing.T) {
	suite, first, second := suiteRepo(t)
	cache(t)
	_, err := Fetch(suite, first)
	require.NoError(t, err)
	read, err := (ExtendsSource{}).ReadBase(rootFS{root: t.TempDir()}, ext(suite, first))
	fsys, info, diagnostics := read.FS, read.Info, read.Diagnostics
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	assert.Empty(t, info.Local)
	data, err := fs.ReadFile(fsys, "app-design/docs/design/rulings/a.md")
	require.NoError(t, err)
	assert.Contains(t, string(data), "id: a")
	_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	require.ErrorIs(t, err, fs.ErrNotExist, "the newer working tree is not the requested pin")
	assert.False(t, Cached(suite, second))
}

func TestReadBasePreservesTheExplicitLocalProvider(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	t.Setenv(ExtendsDirEnv, suite)
	read, err := (ExtendsSource{}).ReadBase(rootFS{root: t.TempDir()}, ext("https://example.invalid/base.git", first))
	fsys, info, diagnostics := read.FS, read.Info, read.Diagnostics
	require.NoError(t, err)
	assert.Equal(t, suite, info.Local)
	require.Len(t, diagnostics, 1)
	assert.Equal(t, "extends-local", diagnostics[0].Rule)
	_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	require.NoError(t, err, "explicit local mode keeps its actual working tree semantics")
}

func TestReadBasePreservesThisRepositoryAndItsFallback(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	for _, pin := range []string{first, "0000000000000000000000000000000000000000"} {
		read, err := (ExtendsSource{}).ReadBase(rootFS{root: suite}, ext(".", pin))
		fsys, info := read.FS, read.Info
		require.NoError(t, err)
		_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/a.md")
		require.NoError(t, err)
		if pin == first {
			assert.Empty(t, info.Local)
		} else {
			expected, err := os.Stat(suite)
			require.NoError(t, err)
			actual, err := os.Stat(info.Local)
			require.NoError(t, err)
			assert.True(t, os.SameFile(expected, actual), "fallback must use the exact owning repository despite host path aliases")
		}
	}
}

func TestReadBaseRetainsUnderlyingProviderFailures(t *testing.T) {
	cache(t)
	const pin = "0000000000000000000000000000000000000000"
	t.Setenv(ExtendsDirEnv, filepath.Join(t.TempDir(), "absent"))
	_, err := (ExtendsSource{}).ReadBase(rootFS{}, ext(".", pin))
	require.ErrorIs(t, err, fs.ErrNotExist)
	t.Setenv(ExtendsDirEnv, "")
	_, err = (ExtendsSource{}).ReadBase(rootFS{}, ext(".", pin))
	require.ErrorContains(t, err, "project's folder is unknown")
}

func TestReadBaseRevalidatesItsActualSelectionSettings(t *testing.T) {
	t.Setenv(ExtendsDirEnv, t.TempDir())
	read, err := (ExtendsSource{}).ReadBase(rootFS{}, ext(".", "0000000000000000000000000000000000000000"))
	require.NoError(t, err)
	require.NotNil(t, read.Revalidate)
	require.NoError(t, read.Revalidate())
	t.Setenv(ExtendsDirEnv, t.TempDir())
	require.ErrorIs(t, read.Revalidate(), project.ErrBaseReadChanged)
}

func TestReadBaseRevalidatesTheResolvedProviderForRelativeSettings(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		require.NoError(t, os.Mkdir(filepath.Join(dir, "base"), 0o750))
	}
	t.Setenv(ExtendsDirEnv, "base")
	t.Chdir(first)
	read, err := (ExtendsSource{}).ReadBase(rootFS{}, ext(".", "0000000000000000000000000000000000000000"))
	require.NoError(t, err)
	require.NoError(t, read.Revalidate())
	t.Chdir(second)
	require.ErrorIs(t, read.Revalidate(), project.ErrBaseReadChanged, "the same relative setting now selects a different provider root")
}

func TestReadBaseRetainsTheCauseWhenItsLocalProviderDisappears(t *testing.T) {
	directory := t.TempDir()
	t.Setenv(ExtendsDirEnv, directory)
	read, err := (ExtendsSource{}).ReadBase(rootFS{}, ext(".", "0000000000000000000000000000000000000000"))
	require.NoError(t, err)
	require.NoError(t, os.Remove(directory))
	require.ErrorIs(t, read.Revalidate(), fs.ErrNotExist)
}
