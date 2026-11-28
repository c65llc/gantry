// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/osfs"
)

// diskProject writes minimal to a temp directory and opens it.
func diskProject(t *testing.T) (string, *osfs.Dir) {
	t.Helper()
	dir := t.TempDir()
	for name, data := range minimal(t) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, data, 0o600))
	}
	root, err := osfs.Open(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	return dir, root
}

func addArgs(p string) map[string]any {
	return map[string]any{"path": p, "platform": "ios", "appearance": "dark"}
}

func TestEvidenceAddRefusesOversizeAndGit(t *testing.T) {
	dir, root := diskProject(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[core]\n"), 0o600))
	big := filepath.Join(dir, "big.png")
	f, err := os.Create(big) //nolint:gosec // a test file in a temp directory
	require.NoError(t, err)
	require.NoError(t, f.Truncate(64<<20+1))
	require.NoError(t, f.Close())
	require.NoError(t, os.Mkdir(filepath.Join(dir, "shots"), 0o750))

	assert.Equal(t, "the file is larger than 64 MiB, the most gantry_evidence_add records",
		refused(t, root, writeOpts, "gantry_evidence_add", addArgs("big.png")))
	assert.Equal(t, "a file under .git cannot be recorded as evidence",
		refused(t, root, writeOpts, "gantry_evidence_add", addArgs(".git/config")))
	assert.Equal(t, "a file under .git cannot be recorded as evidence",
		refused(t, root, writeOpts, "gantry_evidence_add", addArgs("sub/.GIT/config")))
	assert.Equal(t, "the path is not a regular file; give a file, not a directory, pipe or device",
		refused(t, root, writeOpts, "gantry_evidence_add", addArgs("shots")))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifest)))
}

func TestReadLimitedCatchesGrowth(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a"), []byte("abcdef"), 0o600))
	got, err := readLimited(os.DirFS(dir), "a", 3)
	require.NoError(t, err)
	assert.Equal(t, "abcd", string(got), "one byte over the limit, so the caller can tell")
	_, err = readLimited(os.DirFS(dir), "missing", 3)
	assert.Error(t, err)
}
