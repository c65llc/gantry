// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package osfs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

// sandbox returns a root directory and a sibling directory outside it.
func sandbox(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "root")
	outside = filepath.Join(base, "outside")
	require.NoError(t, os.Mkdir(root, 0o750))
	require.NoError(t, os.Mkdir(outside, 0o750))
	return root, outside
}

// open opens root as a Dir closed at the end of the test.
func open(t *testing.T, root string) *Dir {
	t.Helper()
	d, err := Open(root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, d.Close()) })
	return d
}

// symlink makes newname a link to oldname, skipping the test on Windows when
// the account lacks the privilege to create links.
func symlink(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("creating symlinks needs a privilege on Windows: %v", err)
		}
		t.Fatal(err)
	}
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	}))
	return out
}

var escapes = []string{"../x", "/abs", "a/../../x"}

func TestOpenMissingRoot(t *testing.T) {
	_, err := Open(filepath.Join(t.TempDir(), "nope"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestDirReads(t *testing.T) {
	root, _ := sandbox(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, "gantry.yaml"), []byte("version: 1\n"), 0o600))
	got, err := fs.ReadFile(open(t, root), "gantry.yaml")
	require.NoError(t, err)
	assert.Equal(t, "version: 1\n", string(got))
}

func TestDirStat(t *testing.T) {
	root, _ := sandbox(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("abc"), 0o600))
	d := open(t, root)
	info, err := d.Stat("a.txt")
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular())
	assert.EqualValues(t, 3, info.Size())
	_, err = d.Stat("../a.txt")
	assert.Error(t, err)
}

func TestOpenRefusesSymlinkOutside(t *testing.T) {
	root, outside := sandbox(t)
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600))
	symlink(t, filepath.Join(outside, "secret"), filepath.Join(root, "x.md"))
	symlink(t, outside, filepath.Join(root, "docs"))
	d := open(t, root)
	_, err := fs.ReadFile(d, "x.md")
	require.Error(t, err, "a symlinked file pointing outside the root is not read")
	_, err = fs.ReadFile(d, "docs/secret")
	require.Error(t, err, "a symlinked directory pointing outside the root is not read")
	_, err = fs.ReadDir(d, "docs")
	require.Error(t, err, "a symlinked directory pointing outside the root is not listed")
	for _, name := range escapes {
		_, err := d.Open(name)
		require.ErrorIs(t, err, fs.ErrInvalid, name)
	}
}

func TestWriteFileRefusesEscape(t *testing.T) {
	root, outside := sandbox(t)
	d := open(t, root)
	for _, name := range append(escapes, ".", `a\b`, "") {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, d.WriteFile(name, []byte("x")), fs.ErrInvalid)
		})
	}
	assert.Equal(t, []string{"."}, entries(t, root), "nothing written inside")
	assert.Equal(t, []string{"."}, entries(t, outside), "nothing written outside")
	_, err := os.Stat(filepath.Join(filepath.Dir(root), "x"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestWriteFileRefusesWindowsColon(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("a colon is an ordinary file name character outside Windows")
	}
	root, _ := sandbox(t)
	d := open(t, root)
	require.ErrorIs(t, d.WriteFile("C:x", []byte("x")), fs.ErrInvalid)
	require.ErrorIs(t, d.WriteFile("a.md:stream", []byte("x")), fs.ErrInvalid)
}

func TestWriteFileRefusesSymlinkedParent(t *testing.T) {
	root, outside := sandbox(t)
	symlink(t, outside, filepath.Join(root, "link"))
	d := open(t, root)
	for _, name := range []string{"link/x", "link/new/deeper/x"} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, d.WriteFile(name, []byte("x")))
		})
	}
	assert.Equal(t, []string{"."}, entries(t, outside))
}

func TestWriteFileRefusesDanglingSymlinkedParent(t *testing.T) {
	root, outside := sandbox(t)
	missing := filepath.Join(outside, "missing")
	symlink(t, missing, filepath.Join(root, "link"))
	d := open(t, root)
	require.Error(t, d.WriteFile("link/x", []byte("x")))
	require.Error(t, d.WriteFile("link/new/x", []byte("x")))
	assert.Equal(t, []string{"."}, entries(t, outside), "nothing created outside")
	_, err := os.Lstat(missing)
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestWriteFileReplacesSymlinkToOutside(t *testing.T) {
	root, outside := sandbox(t)
	secret := filepath.Join(outside, "secret")
	require.NoError(t, os.WriteFile(secret, []byte("keep"), 0o600))
	symlink(t, secret, filepath.Join(root, "x.md"))
	d := open(t, root)
	require.NoError(t, d.WriteFile("x.md", []byte("new")))

	fi, err := os.Lstat(filepath.Join(root, "x.md"))
	require.NoError(t, err)
	assert.True(t, fi.Mode().IsRegular(), "the link is replaced by a regular file")
	got, err := fs.ReadFile(d, "x.md")
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
	got, err = os.ReadFile(secret) //nolint:gosec // G304: a path the test built
	require.NoError(t, err)
	assert.Equal(t, "keep", string(got), "the outside file is untouched")
}

func TestWriteFileThroughInnerSymlink(t *testing.T) {
	root, _ := sandbox(t)
	require.NoError(t, os.Mkdir(filepath.Join(root, "real"), 0o750))
	symlink(t, "real", filepath.Join(root, "alias"))
	symlink(t, filepath.Join(root, "real"), filepath.Join(root, "absolute"))
	d := open(t, root)
	require.NoError(t, d.WriteFile("alias/x.md", []byte("ok")), "a relative link inside the root is followed")
	got, err := fs.ReadFile(d, "real/x.md")
	require.NoError(t, err)
	assert.Equal(t, "ok", string(got))
	require.Error(t, d.WriteFile("absolute/y.md", []byte("x")), "os.Root refuses absolute links, even to inside")
}

func TestWriteFileAtomic(t *testing.T) {
	root, _ := sandbox(t)
	d := open(t, root)
	require.NoError(t, d.WriteFile("docs/design/ledger.md", []byte("one\n")))
	require.NoError(t, d.WriteFile("docs/design/ledger.md", []byte("two\n")))
	require.NoError(t, d.WriteFile("top.md", []byte("top\n")))

	got, err := fs.ReadFile(d, "docs/design/ledger.md")
	require.NoError(t, err)
	assert.Equal(t, "two\n", string(got))
	// The temp file was renamed into place: no strays are left beside it.
	assert.Equal(t, []string{".", "docs", "docs/design", "docs/design/ledger.md", "top.md"}, entries(t, root))
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(root, "docs", "design", "ledger.md"))
		require.NoError(t, err)
		assert.Equal(t, fs.FileMode(0o644), fi.Mode().Perm())
	}
}

func TestWriteFileOntoDirectoryFails(t *testing.T) {
	root, _ := sandbox(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "docs", "design"), 0o750))
	d := open(t, root)
	require.Error(t, d.WriteFile("docs/design", []byte("x")))
	require.NoError(t, d.WriteFile("docs/design/x/y", nil))
	require.NoError(t, os.WriteFile(filepath.Join(root, "file"), nil, 0o600))
	require.Error(t, d.WriteFile("file/x", []byte("x")), "a parent that is a file")
	require.Error(t, d.WriteFile("file/x/y", []byte("x")), "an ancestor that is a file")
	require.NoError(t, d.Remove("file/x"), "under a file nothing exists to remove, on every OS")
	require.NoError(t, d.Remove("file/x/y"), "under a file nothing exists to remove, on every OS")
	assert.Equal(t, []string{".", "docs", "docs/design", "docs/design/x", "docs/design/x/y", "file"}, entries(t, root))
}

func TestWriteFileReadOnlyDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores POSIX directory permission bits")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root, _ := sandbox(t)
	ro := filepath.Join(root, "ro")
	require.NoError(t, os.Mkdir(ro, 0o500))
	d := open(t, root)
	require.ErrorIs(t, d.WriteFile("ro/x", []byte("x")), fs.ErrPermission, "the temp file cannot be created")
	require.ErrorIs(t, d.WriteFile("ro/new/x", []byte("x")), fs.ErrPermission, "the parent cannot be created")
	assert.Equal(t, []string{".", "ro"}, entries(t, root))
}

func TestRemoveRefusesEscape(t *testing.T) {
	root, outside := sandbox(t)
	sentinel := filepath.Join(outside, "x")
	require.NoError(t, os.WriteFile(sentinel, []byte("keep"), 0o600))
	symlink(t, outside, filepath.Join(root, "link"))
	d := open(t, root)
	for _, name := range append(escapes, "../outside/x", ".", `a\b`) {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, d.Remove(name), fs.ErrInvalid)
		})
	}
	require.Error(t, d.Remove("link/x"))
	_, err := os.Stat(sentinel)
	require.NoError(t, err, "the sentinel outside the root still exists")
}

func TestRemove(t *testing.T) {
	root, _ := sandbox(t)
	d := open(t, root)
	require.NoError(t, d.WriteFile("docs/a.md", []byte("x")))
	require.NoError(t, d.Remove("docs/a.md"))
	require.NoError(t, d.Remove("docs/a.md"), "a missing file is not an error")
	require.NoError(t, d.Remove("missing/dir/a.md"), "a missing parent is not an error")
	require.Error(t, d.Remove("docs"), "never a directory")
	assert.Equal(t, []string{".", "docs"}, entries(t, root))

	// A symlink is removed as itself, not followed.
	symlink(t, "docs", filepath.Join(root, "ln"))
	require.NoError(t, d.Remove("ln"))
	assert.Equal(t, []string{".", "docs"}, entries(t, root))
}

func TestRemoveEmptyDir(t *testing.T) {
	root, outside := sandbox(t)
	d := open(t, root)
	require.NoError(t, d.WriteFile("full/a.md", []byte("x")))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "empty"), 0o750))

	require.NoError(t, d.RemoveEmptyDir("empty"))
	for _, name := range []string{"full", "full/a.md", "missing", "missing/x", "full/a.md/x"} {
		require.NoError(t, d.RemoveEmptyDir(name), "%s is left, and is not an error", name)
	}
	assert.Equal(t, []string{".", "full", "full/a.md"}, entries(t, root))
	for _, name := range append(escapes, ".", `a\b`) {
		require.ErrorIs(t, d.RemoveEmptyDir(name), fs.ErrInvalid, name)
	}

	// A link to an empty directory is not a directory: both stay. A link
	// out of the root is refused.
	require.NoError(t, os.Mkdir(filepath.Join(root, "target"), 0o750))
	symlink(t, "target", filepath.Join(root, "ln"))
	symlink(t, outside, filepath.Join(root, "out"))
	require.NoError(t, d.RemoveEmptyDir("ln"))
	assert.Equal(t, []string{".", "full", "full/a.md", "ln", "out", "target"}, entries(t, root))
	require.Error(t, d.RemoveEmptyDir("out/x"))
}

func TestFindRoot(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	deep := filepath.Join(proj, "a", "b")
	require.NoError(t, os.MkdirAll(deep, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(proj, "gantry.yaml"), []byte("version: 1\n"), 0o600))
	// A directory named gantry.yaml does not count.
	require.NoError(t, os.Mkdir(filepath.Join(proj, "a", "gantry.yaml"), 0o750))

	got, err := FindRoot(deep)
	require.NoError(t, err)
	assert.Equal(t, proj, got)

	got, err = FindRoot(proj)
	require.NoError(t, err)
	assert.Equal(t, proj, got)

	require.NoError(t, os.Mkdir(filepath.Join(base, "elsewhere"), 0o750))
	_, err = FindRoot(filepath.Join(base, "elsewhere"))
	require.ErrorIs(t, err, project.ErrNoProject)

	t.Chdir(deep)
	got, err = FindRoot(".")
	require.NoError(t, err)
	gotReal, err := filepath.EvalSymlinks(got)
	require.NoError(t, err)
	projReal, err := filepath.EvalSymlinks(proj)
	require.NoError(t, err)
	assert.Equal(t, projReal, gotReal)
}

func TestFindRootStatError(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := FindRoot(file)
	require.EqualError(t, err, file+" is not a directory")
	require.NotErrorIs(t, err, project.ErrNoProject)

	_, err = FindRoot(filepath.Join(base, "missing"))
	require.ErrorIs(t, err, fs.ErrNotExist, "a missing start is an error, not ErrNoProject")
	require.NotErrorIs(t, err, project.ErrNoProject)
}

func TestProjectFile(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	require.NoError(t, os.MkdirAll(filepath.Join(proj, "docs", "design"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(proj, "gantry.yaml"), []byte("version: 1\n"), 0o600))
	other := filepath.Join(base, "other")
	require.NoError(t, os.MkdirAll(other, 0o750))
	wantRoot, err := FindRoot(proj)
	require.NoError(t, err)

	root, rel, ok := ProjectFile(other, filepath.Join(proj, "docs", "design", "a.md"))
	assert.True(t, ok)
	assert.Equal(t, wantRoot, root)
	assert.Equal(t, "docs/design/a.md", rel)

	root, rel, ok = ProjectFile(proj, "docs/design/a.md")
	assert.True(t, ok)
	assert.Equal(t, wantRoot, root)
	assert.Equal(t, "docs/design/a.md", rel)

	// A file whose directory is gone falls back to cwd's project.
	_, rel, ok = ProjectFile(proj, "gone/x.md")
	assert.True(t, ok)
	assert.Equal(t, "gone/x.md", rel)

	_, _, ok = ProjectFile(other, filepath.Join(other, "x.md"))
	assert.False(t, ok, "no project")

	_, _, ok = ProjectFile(proj, ".")
	assert.False(t, ok, "the root itself is not a file in it")

	_, _, ok = ProjectFile(proj, filepath.Join(base, "missing", "x.md"))
	assert.False(t, ok, "cwd's project does not hold a file elsewhere")
}

func TestProjectFileThroughSymlink(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	require.NoError(t, os.MkdirAll(proj, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(proj, "gantry.yaml"), []byte("version: 1\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(proj, "a.md"), []byte("a\n"), 0o600))
	link := filepath.Join(base, "link")
	if err := os.Symlink(proj, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, rel, ok := ProjectFile(base, filepath.Join(link, "a.md"))
	assert.True(t, ok)
	assert.Equal(t, "a.md", rel)

	r, err := FindRoot(proj)
	require.NoError(t, err)
	rel, ok = within(r, filepath.Join(link, "a.md"))
	assert.True(t, ok)
	assert.Equal(t, "a.md", rel)
	_, ok = within(r, filepath.Join(link, "nope.md"))
	assert.False(t, ok, "a missing file cannot be resolved")
	_, ok = within(filepath.Join(base, "nope"), filepath.Join(link, "a.md"))
	assert.False(t, ok, "a missing root cannot be resolved")
}

// TestWithinFoldsCaseOnCaseInsensitiveSystems: where case folds, a root and a
// file that differ only in case are the same directory.
func TestWithinFoldsCaseOnCaseInsensitiveSystems(t *testing.T) {
	assert.Equal(t, runtime.GOOS == "windows" || runtime.GOOS == "darwin", foldCase)
	t.Cleanup(func(old bool) func() { return func() { foldCase = old } }(foldCase))

	root := filepath.Join(t.TempDir(), "Proj")
	file := filepath.Join(strings.ToLower(root), "Flows", "a.md")
	for _, fold := range []bool{true, false} {
		foldCase = fold
		rel, ok := within(root, file)
		// filepath.Rel itself ignores case on Windows.
		want := fold || runtime.GOOS == "windows"
		assert.Equal(t, want, ok, "fold %v", fold)
		if want {
			assert.Equal(t, "Flows/a.md", rel)
		}
	}

	foldCase = true
	for name, tc := range map[string]struct{ root, file string }{
		"the root itself":         {root, strings.ToUpper(root)},
		"a sibling with a prefix": {root, strings.ToLower(root) + "x" + string(filepath.Separator) + "a.md"},
		"outside":                 {root, filepath.Join(filepath.Dir(root), "a.md")},
	} {
		_, ok := within(tc.root, tc.file)
		assert.False(t, ok, name)
	}
	top := filepath.VolumeName(file) + string(filepath.Separator)
	rel, ok := within(top, strings.ToUpper(file))
	assert.True(t, ok)
	assert.Equal(t, filepath.ToSlash(strings.ToUpper(file)[len(top):]), rel)
}

// TestAbsFailure: filepath.Abs fails only when the working directory cannot
// be read, which a test cannot arrange; abs stands in for it.
func TestAbsFailure(t *testing.T) {
	t.Cleanup(func(old func(string) (string, error)) func() { return func() { abs = old } }(abs))
	errGone := errors.New("working directory is gone")
	abs = func(string) (string, error) { return "", errGone }
	dir := t.TempDir()
	_, err := FindRoot(dir)
	assert.ErrorIs(t, err, errGone)
	_, _, ok := ProjectFile(dir, "a.md")
	assert.False(t, ok)
}

func TestResolvePathAndOpenRegular(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root, _ := sandbox(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "a", "b"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a", "b", "f"), []byte("hi"), 0o600))
	require.NoError(t, os.Symlink("b", filepath.Join(root, "a", "dir")))
	require.NoError(t, os.Symlink("dir/f", filepath.Join(root, "a", "link")))
	require.NoError(t, os.Symlink("loop", filepath.Join(root, "loop")))
	require.NoError(t, os.Symlink("/etc/hosts", filepath.Join(root, "abs")))
	require.NoError(t, os.Symlink("../../x", filepath.Join(root, "a", "out")))
	d := open(t, root)

	got, err := d.ResolvePath("a/link")
	require.NoError(t, err)
	assert.Equal(t, "a/b/f", got)
	got, err = d.ResolvePath("a/b/f")
	require.NoError(t, err)
	assert.Equal(t, "a/b/f", got)
	for _, p := range []string{"loop", "abs", "a/out", "missing"} {
		_, err = d.ResolvePath(p)
		assert.Error(t, err, p)
	}

	f, err := d.OpenRegular("a/link")
	require.NoError(t, err)
	data, err := io.ReadAll(f)
	require.NoError(t, err)
	assert.Equal(t, "hi", string(data))
	require.NoError(t, f.Close())
}

func TestInGitDirByIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	base := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(base, ".git", "hooks"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(base, "proj", "shots"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(base, "proj", "a.png"), nil, 0o600))
	require.NoError(t, os.Symlink("../../.git", filepath.Join(base, "proj", "shots", "alias")))
	require.NoError(t, os.Symlink("../../.git/hooks", filepath.Join(base, "proj", "shots", "h")))
	d, err := Open(filepath.Join(base, "proj"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = d.Close() })

	// The .git is an ancestor's: an alias of it, and of what is under it, is caught.
	// (os.Root refuses links that leave the project, so these error.)
	_, err = d.InGitDir("shots/alias")
	assert.Error(t, err)
	got, err := d.InGitDir("a.png")
	require.NoError(t, err)
	assert.False(t, got)
	_, err = d.InGitDir("../x")
	assert.Error(t, err)

	// A .git in the project itself, as a directory and as a work tree's file.
	require.NoError(t, os.MkdirAll(filepath.Join(base, "proj", ".git"), 0o750))
	require.NoError(t, os.Symlink("../.git", filepath.Join(base, "proj", "shots", "g")))
	got, err = d.InGitDir("shots/g")
	require.NoError(t, err)
	assert.True(t, got)
	got, err = d.InGitDir(".git")
	require.NoError(t, err)
	assert.True(t, got)

	require.NoError(t, os.RemoveAll(filepath.Join(base, "proj", ".git")))
	require.NoError(t, os.WriteFile(filepath.Join(base, "proj", ".git"), []byte("gitdir: x\n"), 0o600))
	got, err = d.InGitDir(".git")
	require.NoError(t, err)
	assert.True(t, got, "a work tree's .git file")

	// No .git anywhere above: nothing is one.
	require.NoError(t, os.Remove(filepath.Join(base, "proj", ".git")))
	require.NoError(t, os.RemoveAll(filepath.Join(base, ".git")))
	got, err = d.InGitDir("a.png")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestDirRoot(t *testing.T) {
	root, _ := sandbox(t)
	assert.Equal(t, root, open(t, root).Root())
}

func TestCreateFileNeverReplacesExistingFile(t *testing.T) {
	root, _ := sandbox(t)
	d := open(t, root)
	require.NoError(t, d.CreateFile("new/path.md", []byte("first")))
	require.ErrorIs(t, d.CreateFile("new/path.md", []byte("second")), fs.ErrExist)
	data, err := fs.ReadFile(d, "new/path.md")
	require.NoError(t, err)
	require.Equal(t, "first", string(data))
	entries, err := os.ReadDir(filepath.Join(root, "new"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "path.md", entries[0].Name())
	require.ErrorIs(t, d.CreateFile("../escape", nil), fs.ErrInvalid)
	require.Error(t, d.CreateFile("new", nil))
}

func TestCreateFileRefusesSymlinkAndConcurrentOverwrite(t *testing.T) {
	root, outside := sandbox(t)
	d := open(t, root)
	sentinel := filepath.Join(outside, "sentinel")
	require.NoError(t, os.WriteFile(sentinel, []byte("keep"), 0o600))
	symlink(t, sentinel, filepath.Join(root, "record.md"))
	require.ErrorIs(t, d.CreateFile("record.md", []byte("new")), fs.ErrExist)
	kept, err := os.ReadFile(sentinel) // #nosec G304 -- Sentinel is created inside the test-owned temporary directory.
	require.NoError(t, err)
	require.Equal(t, "keep", string(kept))
	require.NoError(t, d.Remove("record.md"))
	writes := make(chan error, 2)
	for _, candidate := range []string{"first", "second"} {
		go func() { writes <- d.CreateFile("record.md", []byte(candidate)) }()
	}
	first, second := <-writes, <-writes
	if first == nil {
		require.ErrorIs(t, second, fs.ErrExist)
	} else {
		require.ErrorIs(t, first, fs.ErrExist)
		require.NoError(t, second)
	}
	data, err := fs.ReadFile(d, "record.md")
	require.NoError(t, err)
	require.Contains(t, []string{"first", "second"}, string(data))
	require.Equal(t, []string{".", "record.md"}, entries(t, root))
}
