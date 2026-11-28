// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

// git runs git in dir, with an identity so that commits work anywhere.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: a test runs git on its own temp repository
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// write writes data to dir/name, creating directories.
func write(t *testing.T, dir, name, data string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(data), 0o600))
}

// repo is a git repository with two commits: the first holds a.txt "old" and
// d/b.txt, the second changes a.txt to "new" and adds d/c.txt.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "a.txt", "old")
	write(t, dir, "d/b.txt", "b")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "one")
	write(t, dir, "a.txt", "new")
	write(t, dir, "d/c.txt", "c")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "two")
	return dir
}

func TestSnapshotReadsRef(t *testing.T) {
	dir := repo(t)
	snap, err := Snapshot(dir, "HEAD~1", []string{"a.txt", "d"})
	require.NoError(t, err)
	assert.Equal(t, "old", string(snap["a.txt"]))
	assert.Equal(t, "b", string(snap["d/b.txt"]))
	assert.NotContains(t, snap, "d/c.txt", "added after the ref")

	snap, err = Snapshot(dir, "HEAD", []string{"a.txt"})
	require.NoError(t, err)
	assert.Equal(t, "new", string(snap["a.txt"]))
}

func TestSnapshotMissingPathIsEmpty(t *testing.T) {
	dir := repo(t)
	snap, err := Snapshot(dir, "HEAD", []string{"nope", "a.txt"})
	require.NoError(t, err)
	assert.Equal(t, "new", string(snap["a.txt"]))
	assert.Len(t, snap, 1)

	snap, err = Snapshot(dir, "HEAD", nil)
	require.NoError(t, err)
	assert.Empty(t, snap)
}

func TestSnapshotFromSubdirectory(t *testing.T) {
	dir := repo(t)
	snap, err := Snapshot(filepath.Join(dir, "d"), "HEAD~1", []string{"b.txt"})
	require.NoError(t, err)
	assert.Equal(t, "b", string(snap["b.txt"]))
}

func TestSnapshotBadRef(t *testing.T) {
	dir := repo(t)
	_, err := Snapshot(dir, "origin/nope", []string{"a.txt"})
	require.ErrorIs(t, err, ErrRefUnavailable)
	assert.Contains(t, err.Error(), "fatal", "git's own message")
	assert.NotErrorIs(t, err, os.ErrNotExist)
}

func TestSnapshotNotARepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	_, err := Snapshot(t.TempDir(), "HEAD", []string{"a.txt"})
	require.ErrorIs(t, err, ErrRefUnavailable)
}

func TestSnapshotNoGit(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := Snapshot(t.TempDir(), "HEAD", nil)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRefUnavailable)
	assert.Contains(t, err.Error(), "git")
}

func TestSnapshotArchiveFailure(t *testing.T) {
	dir := repo(t)
	_, err := Snapshot(dir, "HEAD", []string{":(bogus)a.txt"})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRefUnavailable)
}

func TestUntarRejectsBadArchives(t *testing.T) {
	require.Error(t, untar([]byte("this is not a tar archive, not even close to one!"), project.MemFS{}))

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: `a\b`, Typeflag: tar.TypeReg, Mode: 0o600}))
	require.NoError(t, tw.Close())
	require.Error(t, untar(buf.Bytes(), project.MemFS{}), "a name WriteFile refuses")

	buf.Reset()
	tw = tar.NewWriter(&buf)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "x", Typeflag: tar.TypeReg, Mode: 0o600, Size: 5}))
	_, err := tw.Write([]byte("hello"))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	truncated := buf.Bytes()[:514]
	require.Error(t, untar(truncated, project.MemFS{}), "a body cut short")
}

func TestMergeBase(t *testing.T) {
	dir := repo(t)
	git(t, dir, "checkout", "-q", "-b", "side", "HEAD~1")
	write(t, dir, "s.txt", "s")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "side")
	want, err := MergeBase(dir, "main", "side")
	require.NoError(t, err)
	assert.Len(t, want, 40)
	first, err := MergeBase(dir, "HEAD~1", "side")
	require.NoError(t, err)
	assert.Equal(t, want, first)

	_, err = MergeBase(dir, "origin/nope", "side")
	require.ErrorIs(t, err, ErrRefUnavailable)
}

func TestMergeBaseUnrelated(t *testing.T) {
	dir := repo(t)
	git(t, dir, "checkout", "-q", "--orphan", "other")
	git(t, dir, "rm", "-rq", "--cached", ".")
	write(t, dir, "o.txt", "o")
	git(t, dir, "add", "o.txt")
	git(t, dir, "commit", "-q", "-m", "orphan")
	_, err := MergeBase(dir, "main", "other")
	require.ErrorIs(t, err, ErrNoMergeBase)
}

func TestMergeBaseNoGit(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := MergeBase(t.TempDir(), "a", "b")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRefUnavailable)
}

// TestRefsAreNeverOptions: a ref that starts with a dash is a ref git cannot
// resolve, never an option git obeys.
func TestRefsAreNeverOptions(t *testing.T) {
	dir := repo(t)
	_, err := MergeBase(dir, "--independent", "main")
	require.ErrorIs(t, err, ErrRefUnavailable, "merge-base --independent main would print main")

	_, err = Snapshot(dir, "--list", []string{"a.txt"})
	require.ErrorIs(t, err, ErrRefUnavailable)
}

func TestHeadOutsideWorkTree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	_, _, err := Head(t.TempDir())
	require.ErrorIs(t, err, ErrNotWorkTree)
}

func TestHeadDirty(t *testing.T) {
	dir := repo(t)
	sha, dirty, err := Head(dir)
	require.NoError(t, err)
	assert.Regexp(t, `^[0-9a-f]{40}$`, sha)
	assert.False(t, dirty)

	write(t, dir, "untracked.txt", "x")
	_, dirty, err = Head(dir)
	require.NoError(t, err)
	assert.False(t, dirty, "an untracked file does not make the tree dirty")

	write(t, dir, "a.txt", "edited")
	same, dirty, err := Head(dir)
	require.NoError(t, err)
	assert.True(t, dirty)
	assert.Equal(t, sha, same)

	// From a subdirectory, too.
	_, dirty, err = Head(filepath.Join(dir, "d"))
	require.NoError(t, err)
	assert.True(t, dirty)
}

func TestHeadErrors(t *testing.T) {
	t.Setenv("PATH", "")
	_, _, err := Head(t.TempDir())
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNotWorkTree)

	boom := errors.New("boom")
	_, _, err = head(".", func(_ string, args ...string) ([]byte, error) {
		if args[0] == "status" {
			return nil, boom
		}
		return []byte("abc\n"), nil
	})
	assert.ErrorIs(t, err, boom)
}

func TestHeadBeforeTheFirstCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	_, _, err := Head(dir)
	require.ErrorIs(t, err, ErrNoCommits)
	assert.NotErrorIs(t, err, ErrNotWorkTree)
}

func TestLFSPullBatchesAndMapsErrors(t *testing.T) {
	var calls [][]string
	run := func(_ string, args ...string) ([]byte, error) { calls = append(calls, args); return nil, nil }
	var inc []string
	for i := 0; i < 250; i++ {
		inc = append(inc, "p/"+strconv.Itoa(i))
	}
	require.NoError(t, lfsPull("d", inc, run))
	require.Len(t, calls, 3)
	var sizes []int
	for _, c := range calls {
		sizes = append(sizes, len(strings.Split(strings.TrimPrefix(c[2], "--include="), ",")))
	}
	assert.Equal(t, []int{100, 100, 50}, sizes)
	assert.Equal(t, []string{"lfs", "pull"}, calls[0][:2])
	for _, c := range calls {
		assert.Equal(t, "--exclude=", c[3], "an inherited lfs.fetchexclude is cleared")
	}

	// A failure in the last batch says how many paths had come down.
	n := 0
	failThird := func(string, ...string) ([]byte, error) {
		if n++; n == 3 {
			return nil, &gitError{args: "lfs", stderr: "smudge error\n"}
		}
		return nil, nil
	}
	assert.ErrorContains(t, lfsPull("d", inc, failThird), "200 of 250 paths were pulled")
	require.NoError(t, lfsPull("d", nil, run))
	assert.Len(t, calls, 3)

	nolfs := func(string, ...string) ([]byte, error) {
		return nil, &gitError{args: "lfs", stderr: "git: 'lfs' is not a git command.\n"}
	}
	assert.ErrorIs(t, lfsPull("d", []string{"a"}, nolfs), ErrNoLFS)
	bad := func(string, ...string) ([]byte, error) { return nil, &gitError{args: "lfs", stderr: "smudge error\n"} }
	assert.ErrorContains(t, lfsPull("d", []string{"a"}, bad), "smudge error")
}

func TestPrefix(t *testing.T) {
	ok := func(string, ...string) ([]byte, error) { return []byte("sub/dir/\n"), nil }
	got, err := prefix("d", ok)
	require.NoError(t, err)
	assert.Equal(t, "sub/dir/", got)
	no := func(string, ...string) ([]byte, error) {
		return nil, &gitError{args: "rev-parse", stderr: "fatal: not a git repository\n"}
	}
	_, err = prefix("d", no)
	assert.ErrorIs(t, err, ErrNotWorkTree)
	other := func(string, ...string) ([]byte, error) { return nil, errors.New("x") }
	_, err = prefix("d", other)
	assert.EqualError(t, err, "x")
	root, err := Prefix(t.TempDir())
	assert.Equal(t, "", root)
	assert.Error(t, err) // not a work tree, or no git
}
