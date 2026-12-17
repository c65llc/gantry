// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestEvidenceAddRefusesBackslashPaths(t *testing.T) {
	dir, root := diskProject(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[core]\n"), 0o600))
	for _, p := range []string{`.git\config`, `sub\.GIT\config`} {
		assert.Contains(t, refused(t, root, writeOpts, "gantry_evidence_add", addArgs(p)), "is not a file inside the project", p)
	}
	assert.True(t, inGitDir(`a\.git\b`))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifest)))
}

func TestEvidenceAddRefusesWindowsGitSpellings(t *testing.T) {
	dir, root := diskProject(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o750))
	for _, p := range []string{".git.", ".git ", "GIT~1/config", "x.png:stream", ".git::$DATA", "a/.git./config", "a/git~12"} {
		assert.Equal(t, "a file under .git cannot be recorded as evidence",
			refused(t, root, writeOpts, "gantry_evidence_add", addArgs(p)), p)
	}
	assert.False(t, inGitDir("gitx/gist.png"))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifest)))
}

func TestEvidenceAddRefusesLinkIntoGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, root := diskProject(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[core]\n"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "shots"), 0o750))
	require.NoError(t, os.Symlink("../.git/config", filepath.Join(dir, "shots", "x.png")))
	require.NoError(t, os.Symlink("../.git", filepath.Join(dir, "shots", "g")))
	require.NoError(t, os.Symlink("x.png", filepath.Join(dir, "shots", "chain.png")))
	require.NoError(t, os.Symlink("loop", filepath.Join(dir, "loop")))
	require.NoError(t, os.Symlink("/etc/hosts", filepath.Join(dir, "abs.png")))
	for _, p := range []string{"shots/x.png", "shots/g/config", "shots/chain.png"} {
		assert.Equal(t, "a file under .git cannot be recorded as evidence",
			refused(t, root, writeOpts, "gantry_evidence_add", addArgs(p)), p)
	}
	for _, p := range []string{"loop", "abs.png", "missing.png"} {
		assert.Contains(t, refused(t, root, writeOpts, "gantry_evidence_add", addArgs(p)), "cannot read", p)
	}
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifest)))
}

func TestResolvePathBadName(t *testing.T) {
	_, root := diskProject(t)
	_, err := root.ResolvePath("../x")
	assert.Error(t, err)
	_, err = root.OpenRegular("../x")
	assert.Error(t, err)
}

func TestEvidenceAddShouldRecordAndRefuseKinds(t *testing.T) {
	dir, root := diskProject(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "t.json"), []byte(`{"version": 1}`), 0o600))
	args := addArgs("t.json")
	args["kind"] = "trace"
	assert.Equal(t, "t.json is not a valid trace: animations is missing (a list, empty when nothing animated)",
		refused(t, root, writeOpts, "gantry_evidence_add", args))
	args["kind"] = "film"
	assert.Equal(t, "kind film is not one of frame, clip, trace",
		refused(t, root, writeOpts, "gantry_evidence_add", args))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "t.json"), []byte(`{"version": 1, "animations": []}`), 0o600))
	args["kind"] = "trace"
	w := write(t, root, writeOpts, "gantry_evidence_add", args)
	assert.Equal(t, []string{"ios-dark-t"}, w.Created)
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(manifest))) //nolint:gosec // G304: a test reads its own temp directory
	require.NoError(t, err)
	assert.Contains(t, string(got), "kind: trace")
}
