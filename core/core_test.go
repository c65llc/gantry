// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

// readDir reads every file under dir into Files, keyed by slash path.
func readDir(t *testing.T, dir string) Files {
	t.Helper()
	f := Files{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // test helper reads fixture dirs
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		f[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	require.NoError(t, err)
	return f
}

func TestFilesRejectsBadPaths(t *testing.T) {
	for _, key := range []string{"/abs", "a/../b", `a\b`, "C:x", "./a", "a/", ""} {
		t.Run(key, func(t *testing.T) {
			_, _, _, err := load(Files{key: "x"})
			require.ErrorIs(t, err, ErrInvalidPath)
			assert.Contains(t, err.Error(), strconv.Quote(key))
		})
	}
}

func TestNoProject(t *testing.T) {
	_, _, _, err := load(Files{"README.md": "x"})
	require.ErrorIs(t, err, ErrNoProject)
}

func TestLoadMinimal(t *testing.T) {
	f := readDir(t, filepath.Join("..", "examples", "minimal"))
	fsys, p, ds, err := load(f)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.NotEmpty(t, fsys)
	assert.False(t, hasErrors(ds), "%v", ds)

	_, p, err = loadClean(f)
	require.NoError(t, err)
	assert.NotNil(t, p)
}

func TestLoadCleanRefusesLoadErrors(t *testing.T) {
	_, _, err := loadClean(Files{"gantry.yaml": ": : not yaml ["})
	require.ErrorIs(t, err, ErrNotLoaded)
	_, _, err = loadClean(Files{"bad\\name": "x"})
	require.ErrorIs(t, err, ErrInvalidPath)
}

func TestHasErrors(t *testing.T) {
	assert.False(t, hasErrors([]diag.Diagnostic{{Severity: diag.Warn}}))
	assert.True(t, hasErrors([]diag.Diagnostic{{Severity: diag.Error}}))
}
