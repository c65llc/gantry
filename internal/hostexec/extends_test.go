// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// revParse is the commit ref names in dir.
func revParse(t *testing.T, dir, ref string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", ref).Output() //nolint:gosec // G204: a test's own repository
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

// suiteRepo is a base repository: app-design/gantry.yaml and one ruling in
// its first commit, a second ruling in its second, tagged v2.
func suiteRepo(t *testing.T) (dir, first, second string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir = t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "app-design/gantry.yaml", "version: 1\nplatforms: {web: {}}\n")
	write(t, dir, "app-design/docs/design/rulings/a.md", "---\nid: a\nnoun: A\nstatus: proposed\n---\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "one")
	first = revParse(t, dir, "HEAD")
	write(t, dir, "app-design/docs/design/rulings/b.md", "---\nid: b\nnoun: B\nstatus: proposed\n---\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "two")
	git(t, dir, "tag", "v2")
	return dir, first, revParse(t, dir, "HEAD")
}

// cache points GANTRY_CACHE at a fresh folder.
func cache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(CacheEnv, dir)
	t.Setenv(OfflineEnv, "")
	t.Setenv(ExtendsDirEnv, "")
	return dir
}

// rootFS is an app folder that knows its root, as osfs.Dir does.
type rootFS struct {
	fs.FS
	root string
}

func (r rootFS) Root() string { return r.root }

func ext(repo, commit string) *config.Extends {
	return &config.Extends{Name: "suite", Repo: repo, Commit: commit, Path: "app-design", Line: 2}
}

func TestFetchAndRead(t *testing.T) {
	suite, first, second := suiteRepo(t)
	c := cache(t)
	assert.False(t, Cached(suite, first))
	dir, err := Fetch(suite, first)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(dir, c))
	assert.True(t, Cached(suite, first))
	again, err := Fetch(suite, first) // cached: no fetch
	require.NoError(t, err)
	assert.Equal(t, dir, again)

	fsys, info, ds := ExtendsSource{}.Base(rootFS{nil, t.TempDir()}, ext(suite, second))
	require.Empty(t, ds)
	assert.Empty(t, info.Local)
	b, err := fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	require.NoError(t, err)
	assert.Contains(t, string(b), "id: b")
	entries, err := fs.ReadDir(fsys, "app-design/docs/design/rulings")
	require.NoError(t, err)
	assert.Len(t, entries, 2)
	_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/a.md") // served from what the folder read
	require.NoError(t, err)
	_, err = fs.ReadFile(fsys, "missing.md")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = fsys.Open("../x")
	assert.ErrorIs(t, err, fs.ErrInvalid)

	// The whole loader, through the source.
	app := project.MemFS{"gantry.yaml": []byte("version: 1\nextends: {name: suite, repo: " + suite + ", commit: " + second + ", path: app-design}\nplatforms: {web: {}}\n"), "docs/design/.keep": nil}
	p, ds, err := project.LoadWith(app, ExtendsSource{})
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Len(t, p.Rulings, 2)
}

func TestFetchErrors(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	_, err := Fetch(suite, "abc")
	assert.ErrorContains(t, err, "not a full lowercase commit SHA")
	_, err = Fetch("-x", first)
	assert.ErrorContains(t, err, "is not a repository URL")
	_, err = Fetch(suite, strings.Repeat("a", 40))
	assert.ErrorIs(t, err, ErrNoSuchCommit)
	_, err = Fetch(filepath.Join(t.TempDir(), "nowhere"), first)
	assert.ErrorContains(t, err, "git fetch")

	cache(t)
	t.Setenv(OfflineEnv, "1")
	_, err = Fetch(suite, first)
	assert.ErrorIs(t, err, ErrOffline)
	t.Setenv(OfflineEnv, "")
	_, err = fetch(suite, first, true)
	assert.ErrorIs(t, err, ErrOffline)

	// A cache folder that cannot be made.
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	t.Setenv(CacheEnv, filepath.Join(blocker, "sub"))
	_, err = Fetch(suite, first)
	assert.ErrorContains(t, err, "create cache")
}

func TestFetchTimesOut(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	old := netTimeout
	netTimeout = time.Nanosecond
	t.Cleanup(func() { netTimeout = old })
	_, err := Fetch(suite, first)
	assert.ErrorContains(t, err, "timed out")
}

func TestCacheDir(t *testing.T) {
	t.Setenv(CacheEnv, "/c")
	a, err := CacheDir("https://example.com/suite.git")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/c", "https-example.com-suite.git-"), a[:len(a)-len("0123456789ab.git")])
	b, _ := CacheDir("https://example.com/suite.git/")
	assert.NotEqual(t, a, b, "two URLs never share a cache")
	long, _ := CacheDir(strings.Repeat("x", 100) + "..y")
	assert.Less(t, len(filepath.Base(long)), 64+18)
	dots, _ := CacheDir("..")
	assert.Equal(t, 16, len(filepath.Base(dots)), "nothing safe is left of the name, so it is the hash alone")
	t.Setenv(CacheEnv, "")
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if _, err := os.UserCacheDir(); err != nil {
		_, err = CacheDir("x")
		assert.ErrorContains(t, err, "no cache directory")
	}
}

func TestRepoLocation(t *testing.T) {
	abs := t.TempDir() // absolute on every OS ("/abs/r" is not on Windows)
	for _, r := range []string{"https://h/r.git", "git@host:r.git", abs} {
		got, err := RepoLocation(r, "")
		require.NoError(t, err)
		assert.Equal(t, r, got)
	}
	got, err := RepoLocation("../suite", filepath.Join(abs, "app"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(abs, "suite"), got)
	_, err = RepoLocation("../suite", "")
	assert.ErrorContains(t, err, "relative path")
	assert.False(t, scpLike("a/b:c"))
	assert.False(t, scpLike(":x"))
	assert.True(t, scpLike("host:x"))

	dir := repo(t)
	got, err = RepoLocation(".", filepath.Join(dir, "d"))
	require.NoError(t, err)
	assert.Equal(t, revParseTop(t, dir), got)
}

func revParseTop(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output() //nolint:gosec // G204: a test's own repository
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func TestResolve(t *testing.T) {
	suite, first, second := suiteRepo(t)
	cache(t)
	for ref, want := range map[string]string{"": second, "main": second, "v2": second, "refs/tags/v2": second, first: first} {
		got, err := Resolve(suite, ref, false)
		require.NoError(t, err, ref)
		assert.Equal(t, want, got, ref)
	}
	_, err := Resolve(suite, "nope", false)
	assert.ErrorContains(t, err, `no ref "nope"`)
	_, err = Resolve(suite, "-x", false)
	assert.ErrorContains(t, err, "is not a ref")
	git(t, suite, "branch", "v2x", first)
	git(t, suite, "tag", "v2x")
	_, err = Resolve(suite, "v2x", false)
	assert.ErrorContains(t, err, "ambiguous")
	_, err = Resolve(filepath.Join(t.TempDir(), "nowhere"), "main", false)
	assert.ErrorContains(t, err, "git ls-remote")
	// Locally, any ref git resolves.
	got, err := Resolve(suite, "HEAD~1", true)
	require.NoError(t, err)
	assert.Equal(t, first, got)
	_, err = Resolve(suite, "nope", true)
	assert.ErrorContains(t, err, "resolve nope")

	t.Setenv(OfflineEnv, "1")
	_, err = Resolve(suite, "main", false)
	assert.ErrorIs(t, err, ErrOffline)
	t.Setenv(OfflineEnv, "")
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	t.Setenv(CacheEnv, filepath.Join(blocker, "sub"))
	_, err = Resolve(suite, "main", false)
	assert.ErrorContains(t, err, "create cache")
}

func TestThisRepo(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	write(t, suite, "apps/one/gantry.yaml", "version: 1\n")
	app := rootFS{nil, filepath.Join(suite, "apps", "one")}
	e := ext(".", first)
	fsys, info, ds := ExtendsSource{}.Base(app, e)
	require.Empty(t, ds)
	assert.Empty(t, info.Local)
	_, err := fs.ReadFile(fsys, "app-design/docs/design/rulings/a.md")
	require.NoError(t, err)
	_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	assert.ErrorIs(t, err, fs.ErrNotExist, "the pin's tree, not the working tree")

	// A commit the clone lacks: the working tree, with a warning.
	fsys, info, ds = ExtendsSource{}.Base(app, ext(".", strings.Repeat("a", 40)))
	require.Len(t, ds, 1)
	assert.Equal(t, project.ExtendsLocal, ds[0].Rule)
	assert.Equal(t, diag.Warn, ds[0].Severity)
	assert.Equal(t, revParseTop(t, suite), info.Local)
	_, err = fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	require.NoError(t, err)

	// The project itself.
	self := ext(".", first)
	self.Path = "apps/one"
	_, _, ds = ExtendsSource{}.Base(app, self)
	require.Len(t, ds, 1)
	assert.Equal(t, config.ExtendsInvalid, ds[0].Rule)
	assert.Contains(t, ds[0].Message, "a project cannot extend itself")

	// No folder to find the repository from, or not a repository.
	_, _, ds = ExtendsSource{}.Base(project.MemFS{}, e)
	require.Len(t, ds, 1)
	assert.Equal(t, project.ExtendsUnavailable, ds[0].Rule)
	_, _, ds = ExtendsSource{}.Base(rootFS{nil, t.TempDir()}, e)
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "repo . names the git repository the project is in")
}

func TestExtendsSourceErrors(t *testing.T) {
	_, first, _ := suiteRepo(t)
	cache(t)
	// A relative repo with no folder to resolve it against.
	_, _, ds := ExtendsSource{}.Base(project.MemFS{}, ext("../suite", first))
	require.Len(t, ds, 1)
	assert.Equal(t, project.ExtendsUnavailable, ds[0].Rule)
	assert.Contains(t, ds[0].Message, `base "suite" (../suite at commit `+first+", path app-design) is unavailable")
	// A repository with no such commit, offline.
	_, _, ds = ExtendsSource{Offline: true}.Base(project.MemFS{}, ext("https://example.invalid/x.git", first))
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "forbids fetching")
	e := ext("https://example.invalid/x.git", first)
	e.Path = ""
	assert.NotContains(t, Unavailable(e, os.ErrClosed).Message, "path")
}

func TestExtendsDir(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	t.Setenv(ExtendsDirEnv, suite)
	assert.Equal(t, suite, ExtendsDir())
	fsys, info, ds := ExtendsSource{}.Base(project.MemFS{}, ext("https://example.invalid/x.git", first))
	require.Len(t, ds, 1)
	assert.Equal(t, project.ExtendsLocal, ds[0].Rule)
	assert.Contains(t, ds[0].Message, "GANTRY_EXTENDS_DIR")
	assert.Equal(t, suite, info.Local)
	_, err := fs.ReadFile(fsys, "app-design/docs/design/rulings/b.md")
	require.NoError(t, err)

	file := filepath.Join(suite, "app-design", "gantry.yaml")
	t.Setenv(ExtendsDirEnv, file)
	_, _, ds = ExtendsSource{}.Base(project.MemFS{}, ext("x", first))
	require.Len(t, ds, 1)
	assert.Equal(t, project.ExtendsUnavailable, ds[0].Rule)
	assert.Contains(t, ds[0].Message, "is not a directory")
	t.Setenv(ExtendsDirEnv, filepath.Join(suite, "missing"))
	_, _, ds = ExtendsSource{}.Base(project.MemFS{}, ext("x", first))
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "cannot be read")
}

func TestTreeFSSnapshotError(t *testing.T) {
	tf := &treeFS{dir: t.TempDir(), commit: strings.Repeat("a", 40)}
	_, err := tf.Open("x")
	require.Error(t, err)
}

func TestFetchUnshallows(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	c := cache(t)
	_, err := Fetch(suite, first) // a shallow fetch of one commit
	require.NoError(t, err)
	dir, _ := CacheDir(suite)
	_, err = os.Stat(filepath.Join(dir, "shallow"))
	require.NoError(t, err, "the cache in %s is shallow", c)
	_, err = Fetch(suite, strings.Repeat("b", 40))
	assert.ErrorIs(t, err, ErrNoSuchCommit)
}

func TestFetchWithoutGit(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	t.Setenv("PATH", "")
	_, err := Fetch(suite, first)
	assert.ErrorContains(t, err, "git init --bare")
}

func TestDefaultCache(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	home := t.TempDir()
	t.Setenv(CacheEnv, "")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	dir, err := CacheDir(suite)
	require.NoError(t, err)
	user, err := os.UserCacheDir()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(dir, filepath.Join(user, "gantry", "extends")))

	// With no cache folder at all, nothing is cached and nothing fetches.
	t.Setenv("HOME", "")
	if _, err := os.UserCacheDir(); err == nil {
		t.Skip("this OS has a cache folder without HOME")
	}
	assert.False(t, Cached(suite, first))
	_, err = Fetch(suite, first)
	assert.ErrorContains(t, err, "no cache directory")
	_, err = Resolve(suite, "main", false)
	assert.ErrorContains(t, err, "no cache directory")
}

func TestResolveAnnotatedTag(t *testing.T) {
	suite, first, _ := suiteRepo(t)
	cache(t)
	git(t, suite, "tag", "-a", "-m", "release", "v1", first)
	got, err := Resolve(suite, "v1", false)
	require.NoError(t, err)
	assert.Equal(t, first, got, "an annotated tag names the commit it tags")
}
