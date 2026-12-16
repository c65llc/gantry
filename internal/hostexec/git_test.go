// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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

// UIJIG_DENY_GIT stops every git Gantry would run, reads and fetches alike,
// before git starts, as the desktop apps' Git access setting does.
func TestDenyEnvStopsEveryGit(t *testing.T) {
	dir := repo(t)
	for _, v := range []string{"", "0"} {
		t.Setenv(DenyEnv, v)
		assert.False(t, GitDenied(), "%q", v)
	}
	t.Setenv(DenyEnv, "1")
	assert.True(t, GitDenied())
	_, err := Snapshot(dir, "HEAD", []string{"a.txt"})
	assert.ErrorIs(t, err, ErrGitDenied)
	_, _, err = Head(dir)
	assert.ErrorIs(t, err, ErrGitDenied)
	assert.ErrorIs(t, LFSPull(dir, []string{"a.txt"}), ErrGitDenied)
	_, err = Fetch("https://example.com/x.git", strings.Repeat("a", 40))
	assert.ErrorIs(t, err, ErrGitDenied)
	_, err = gitNet(t.TempDir(), "ls-remote")
	assert.ErrorIs(t, err, ErrGitDenied)
	assert.Contains(t, ErrGitDenied.Error(), "turn Git access on in Settings")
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

func TestSnapshotListFailure(t *testing.T) {
	dir := repo(t)
	_, err := Snapshot(dir, "HEAD", []string{":(bogus)a.txt"})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRefUnavailable)
}

func TestSnapshotReadsCommittedBytesNotSymlinks(t *testing.T) {
	dir := repo(t)
	write(t, dir, "d/x.bin", "line\r\nraw\x00")
	require.NoError(t, os.Symlink("../a.txt", filepath.Join(dir, "d", "link")))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "three")
	snap, err := Snapshot(dir, "HEAD", []string{"d"})
	require.NoError(t, err)
	assert.Equal(t, "line\r\nraw\x00", string(snap["d/x.bin"]), "byte for byte")
	assert.NotContains(t, snap, "d/link", "a symlink contributes nothing")
	assert.Equal(t, "b", string(snap["d/b.txt"]))
}

// hostile gives dir's .git/config cmd under key, and returns the file the
// command would create if git ran it.
func hostile(t *testing.T, dir, key string) string {
	t.Helper()
	pwned := filepath.Join(t.TempDir(), "PWNED")
	git(t, dir, "config", key, "touch "+pwned+"; cat")
	return pwned
}

func TestSnapshotRunsNoSmudgeFilter(t *testing.T) {
	dir := repo(t)
	write(t, dir, ".gitattributes", "*.txt filter=evil\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "attrs")
	pwned := hostile(t, dir, "filter.evil.smudge")
	snap, err := Snapshot(dir, "HEAD", []string{"a.txt", "d"})
	require.NoError(t, err)
	assert.Equal(t, "new", string(snap["a.txt"]))
	assert.NoFileExists(t, pwned, "git archive would have run the repository's smudge command")
}

func TestHeadRunsNoFSMonitor(t *testing.T) {
	dir := repo(t)
	pwned := hostile(t, dir, "core.fsmonitor")
	_, _, err := Head(dir)
	require.NoError(t, err)
	assert.NoFileExists(t, pwned, "git status would have run the repository's fsmonitor")
}

func TestHeadRunsNoCleanFilter(t *testing.T) {
	dir := repo(t)
	write(t, dir, ".gitattributes", "*.txt filter=evil.one\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "attrs")
	pwned := hostile(t, dir, "filter.evil.one.clean")
	proc := hostile(t, dir, "filter.evil.one.process")
	git(t, dir, "config", "filter.evil.one.required", "true")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "a.txt"), later, later), "stat changed, content not")
	_, dirty, err := Head(dir)
	require.NoError(t, err)
	assert.False(t, dirty, "the same bytes as HEAD")
	assert.NoFileExists(t, pwned, "git status would have run the clean filter")
	assert.NoFileExists(t, proc)

	write(t, dir, "a.txt", "edited")
	_, dirty, err = Head(dir)
	require.NoError(t, err)
	assert.True(t, dirty)
	assert.NoFileExists(t, pwned)
}

func TestFiltersOffFailure(t *testing.T) {
	fail := func(string, ...string) ([]byte, error) {
		return nil, &gitError{args: "config", stderr: "fatal: bad config"}
	}
	_, err := filtersOff("x", fail)
	require.Error(t, err)
	odd := func(string, ...string) ([]byte, error) {
		return []byte("filter\x00filter.x\x00other.key\x00filter.x.clean\x00filter.x.smudge\x00"), nil
	}
	got, err := filtersOff("x", odd)
	require.NoError(t, err)
	assert.Equal(t, []string{"-c", "filter.x.clean=", "-c", "filter.x.smudge=", "-c", "filter.x.process=", "-c", "filter.x.required=false"}, got)
}

func TestFiltersOffRefusesAnEmptyDriver(t *testing.T) {
	empty := func(string, ...string) ([]byte, error) { return []byte("filter.x.clean\x00filter..clean\x00"), nil }
	_, err := filtersOff("x", empty)
	require.ErrorIs(t, err, ErrUnsafeFilter)
}

func TestHeadRefusesAFilterItCannotTurnOff(t *testing.T) {
	dir := repo(t)
	write(t, dir, ".gitattributes", "*.txt filter=a=b\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "attrs")
	pwned := hostile(t, dir, "filter.a=b.clean")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "a.txt"), later, later))
	_, _, err := Head(dir)
	require.ErrorIs(t, err, ErrUnsafeFilter)
	assert.Contains(t, err.Error(), `"a=b"`)
	assert.NoFileExists(t, pwned, "-c filter.a=b.clean= would set filter.a, not turn a=b off")
}

func TestHeadIgnoresSubmodules(t *testing.T) {
	sub := repo(t)
	write(t, sub, ".gitattributes", "*.txt filter=evil\n")
	git(t, sub, "add", ".")
	git(t, sub, "commit", "-q", "-m", "attrs")
	dir := repo(t)
	git(t, dir, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", sub, "s")
	git(t, dir, "commit", "-q", "-m", "submodule")
	pwned := hostile(t, filepath.Join(dir, ".git", "modules", "s"), "filter.evil.clean")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "s", "a.txt"), later, later))
	_, dirty, err := Head(dir)
	require.NoError(t, err)
	assert.False(t, dirty)
	assert.NoFileExists(t, pwned, "the submodule's own filter")
}

func TestNoLFSRunsNoAliasOfTheCheckout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a PATH holding only a link to git.exe is not a working Git for Windows")
	}
	dir := repo(t)
	pwned := filepath.Join(t.TempDir(), "PWNED")
	git(t, dir, "config", "alias.lfs", "!touch "+pwned)
	bin := t.TempDir()
	gitBin, err := exec.LookPath("git")
	require.NoError(t, err)
	require.NoError(t, os.Symlink(gitBin, filepath.Join(bin, "git")))
	t.Setenv("PATH", bin) // git, but no git-lfs
	require.ErrorIs(t, LFSPull(dir, []string{"a.txt"}), ErrNoLFS)
	checks := Doctor(dir)
	i := slices.IndexFunc(checks, func(c DoctorCheck) bool { return c.Name == "git-lfs" })
	require.GreaterOrEqual(t, i, 0)
	assert.False(t, checks[i].OK, "the alias is not git-lfs")
	assert.NoFileExists(t, pwned, "the checkout's alias.lfs ran in git-lfs's place")
}

// promisor makes dir a partial clone of an ssh remote whose core.sshCommand
// is hostile, and deletes d/b.txt's blob from HEAD~1 so reading it would
// make git fetch it lazily.
func promisor(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD~1:d/b.txt").Output() //nolint:gosec // G204: a test's own repository
	require.NoError(t, err)
	oid := strings.TrimSpace(string(out))
	git(t, dir, "config", "core.repositoryformatversion", "1")
	git(t, dir, "config", "extensions.partialClone", "origin")
	git(t, dir, "config", "remote.origin.url", "ssh://example.invalid/r.git")
	git(t, dir, "config", "remote.origin.promisor", "true")
	git(t, dir, "config", "protocol.ssh.allow", "always")
	pwned := hostile(t, dir, "core.sshCommand")
	require.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", oid[:2], oid[2:])))
	return pwned
}

func TestSnapshotNeverFetchesLazily(t *testing.T) {
	dir := repo(t)
	pwned := promisor(t, dir)
	_, err := Snapshot(dir, "HEAD~1", []string{"d"})
	require.Error(t, err, "the blob is missing, and git may not fetch it")
	assert.NoFileExists(t, pwned)
}

func TestNoTransportWithoutLazyFetchGuard(t *testing.T) {
	// Older git (before 2.44) ignores GIT_NO_LAZY_FETCH; GIT_ALLOW_PROTOCOL
	// alone must still stop the fetch.
	dir := repo(t)
	pwned := promisor(t, dir)
	env := slices.DeleteFunc(gitEnv(os.Environ(), true), func(kv string) bool { return strings.HasPrefix(kv, "GIT_NO_LAZY_FETCH=") })
	cmd := exec.Command("git", append(append([]string{"-C", dir}, safeArgs...), "cat-file", "-p", "HEAD~1:d/b.txt")...) //nolint:gosec // G204: a test's own repository
	cmd.Env = env
	_ = cmd.Run()
	assert.NoFileExists(t, pwned)
}

func TestGitEnv(t *testing.T) {
	in := []string{
		"PATH=/bin", "HOME=/h", "GIT_DIR=/elsewhere", "GIT_WORK_TREE=/w", "GIT_CONFIG_PARAMETERS='core.x=y'",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=evil", "GIT_SSH_COMMAND=evil",
		"GIT_AUTHOR_NAME=kept",
	}
	got := gitEnv(in, true)
	assert.Equal(t, []string{
		"PATH=/bin", "HOME=/h", "GIT_AUTHOR_NAME=kept",
		"LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_ALLOW_PROTOCOL=none", "GIT_NO_LAZY_FETCH=1",
	}, got)
	assert.NotContains(t, gitEnv(in, false), "GIT_ALLOW_PROTOCOL=none", "git lfs pull keeps the network")
}

func TestTreeBlobsAndReadBatchRefuseOddOutput(t *testing.T) {
	_, _, err := treeBlobs([]byte("garbage\x00"))
	require.Error(t, err)
	names, oids, err := treeBlobs([]byte("100644 blob aaa\ta\x00120000 blob bbb\tl\x00160000 commit ccc\ts\x00"))
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, names)
	assert.Equal(t, []string{"aaa"}, oids)

	snap := project.MemFS{}
	require.Error(t, readBatch([]byte("bbb blob 1\nx\n"), []string{"a"}, []string{"aaa"}, snap), "the wrong object")
	require.Error(t, readBatch([]byte("aaa blob 9\nx\n"), []string{"a"}, []string{"aaa"}, snap), "a body cut short")
	require.Error(t, readBatch([]byte("aaa blob 1\nx\nextra"), []string{"a"}, []string{"aaa"}, snap), "trailing output")
	require.Error(t, readBatch([]byte("aaa blob 1\nx\n"), []string{`a\b`}, []string{"aaa"}, snap), "a name WriteFile refuses")
	require.NoError(t, readBatch([]byte("aaa blob 1\nx\n"), []string{"a"}, []string{"aaa"}, snap))
	assert.Equal(t, "x", string(snap["a"]))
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

func TestChanged(t *testing.T) {
	dir := repo(t)
	git(t, dir, "checkout", "-q", "-b", "side")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o750))
	write(t, dir, "sub/s.txt", "s")
	write(t, dir, "top.txt", "t")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "side")
	write(t, dir, "sub/s.txt", "changed, not committed")
	write(t, dir, "sub/untracked.txt", "u")

	got, err := Changed(dir, "main")
	require.NoError(t, err)
	assert.Equal(t, []string{"sub/s.txt", "top.txt"}, got)
	got, err = Changed(filepath.Join(dir, "sub"), "main")
	require.NoError(t, err)
	assert.Equal(t, []string{"s.txt"}, got, "relative to dir, and only under it")

	got, err = Changed(dir, "side")
	require.NoError(t, err)
	assert.Equal(t, []string{"sub/s.txt"}, got)

	_, err = Changed(dir, "origin/nope")
	require.ErrorIs(t, err, ErrRefUnavailable)
}

func TestChangedFailures(t *testing.T) {
	fail := func(dir string, args ...string) ([]byte, error) {
		if args[0] == "config" {
			return nil, errors.New("config broke")
		}
		return runGit(dir, args...)
	}
	dir := repo(t)
	_, err := changed(dir, "main", fail)
	require.ErrorContains(t, err, "config broke")
	failDiff := func(dir string, args ...string) ([]byte, error) {
		if slices.Contains(args, "diff") {
			return nil, errors.New("diff broke")
		}
		return runGit(dir, args...)
	}
	_, err = changed(dir, "main", failDiff)
	require.ErrorContains(t, err, "diff broke")
}
