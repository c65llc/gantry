// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

// headOf is the commit ref names in dir.
func headOf(t *testing.T, dir, ref string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", ref).Output() //nolint:gosec // G204: a test's own repository
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
}

func proposed(id string) string {
	return "---\nid: " + id + "\nnoun: " + strings.ToUpper(id) + "\nstatus: proposed\n---\n"
}

// suite is a base repository with three commits: a; a and b; a changed
// and c, b gone. It points the cache at a fresh folder.
func suite(t *testing.T) (dir string, commits []string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv(hostexec.CacheEnv, t.TempDir())
	t.Setenv(hostexec.OfflineEnv, "")
	t.Setenv(hostexec.ExtendsDirEnv, "")
	dir = t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	step := func(files map[string]string, gone ...string) {
		write(t, dir, files)
		for _, g := range gone {
			require.NoError(t, os.Remove(filepath.Join(dir, filepath.FromSlash(g))))
		}
		gitIn(t, dir, "add", "-A")
		gitIn(t, dir, "commit", "-q", "-m", "step")
		commits = append(commits, headOf(t, dir, "HEAD"))
	}
	step(map[string]string{"app-design/gantry.yaml": "version: 1\nplatforms: {web: {}}\n", "app-design/docs/design/rulings/a.md": proposed("a")})
	step(map[string]string{"app-design/docs/design/rulings/b.md": proposed("b")})
	step(map[string]string{
		"app-design/docs/design/rulings/a.md": proposed("a") + "\nChanged.\n",
		"app-design/docs/design/rulings/c.md": proposed("c"),
	}, "app-design/docs/design/rulings/b.md")
	return dir, commits
}

// app is a project that extends the suite at commit.
func app(t *testing.T, repo, commit string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"gantry.yaml":       "version: 1\nextends:\n  name: suite\n  repo: " + repo + "\n  commit: " + commit + " # the pin\n  path: app-design\nplatforms: {web: {}}\n",
		"docs/design/.keep": "",
	})
	return dir
}

func TestExtendsStatusFetchVendor(t *testing.T) {
	repo, commits := suite(t)
	dir := app(t, repo, commits[1])

	code, out, errOut := run("--dir", dir, "extends", "status")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "name: suite\n")
	assert.Contains(t, out, "path: app-design\n")
	assert.Contains(t, out, "cached: no\n")
	assert.Contains(t, out, "vendored: no")
	assert.Contains(t, out, "local: none\n")

	code, out, errOut = run("--dir", dir, "extends", "fetch")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "fetched suite "+commits[1])
	code, out, _ = run("--dir", dir, "extends", "fetch")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "already cached")

	code, out, errOut = run("--dir", dir, "extends", "vendor")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "wrote "+project.LockFile)
	assert.Contains(t, out, "vendored suite at "+commits[1])
	assert.Equal(t, proposed("b"), read(t, dir, ".gantry/base/suite/docs/design/rulings/b.md"))
	assert.Contains(t, read(t, dir, project.LockFile), commits[1])

	code, out, _ = run("--dir", dir, "extends", "vendor")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "already holds suite")

	// A stray file in the copy is removed, with its emptied folder.
	write(t, dir, map[string]string{".gantry/base/suite/stray/deep/x.md": "x"})
	code, out, _ = run("--dir", dir, "extends", "vendor")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "vendored suite")
	assert.NoDirExists(t, filepath.Join(dir, ".gantry/base/suite/stray"))

	code, out, _ = run("--dir", dir, "extends", "status")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "cached: yes\n")
	assert.Contains(t, out, "vendored: .gantry/base/suite/ (")

	for _, cmd := range []string{"fmt", "generate"} {
		code, _, errOut = run("--dir", dir, cmd)
		require.Equal(t, ExitOK, code, errOut)
	}
	assert.Contains(t, read(t, dir, "docs/design/generated/ledger.md"), "(base suite)")
	code, out, errOut = run("--dir", dir, "lint")
	assert.Equal(t, ExitOK, code, out+errOut)
}

func TestExtendsUpdate(t *testing.T) {
	repo, commits := suite(t)
	dir := app(t, repo, commits[1])

	code, out, _ := run("--dir", dir, "extends", "update", "--to", commits[1])
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "already at")

	code, out, errOut := run("--dir", dir, "extends", "update", "--dry-run")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "added: c\nremoved: b\nchanged: a\n")
	assert.Contains(t, out, "dry run")
	assert.Contains(t, read(t, dir, "gantry.yaml"), commits[1])

	code, _, errOut = run("--dir", dir, "extends", "vendor")
	require.Equal(t, ExitOK, code, errOut)
	code, out, errOut = run("--dir", dir, "extends", "update", "--to", "main")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "gantry.yaml: extends.commit "+commits[2])
	assert.Contains(t, read(t, dir, "gantry.yaml"), "commit: "+commits[2]+" # the pin\n")
	assert.Contains(t, read(t, dir, project.LockFile), commits[2])
	assert.NoFileExists(t, filepath.Join(dir, ".gantry/base/suite/docs/design/rulings/b.md"))

	// Back to the first commit, with no copy: only a ruling removed.
	require.NoError(t, os.RemoveAll(filepath.Join(dir, ".gantry")))
	code, out, errOut = run("--dir", dir, "extends", "update", "--to", commits[0])
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "removed: c\nchanged: a\n")
	assert.NoDirExists(t, filepath.Join(dir, ".gantry"))

	// The same files at another commit: nothing changes.
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "empty")
	gitIn(t, repo, "checkout", "-q", "-b", "same", commits[0])
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "same")
	code, out, errOut = run("--dir", dir, "extends", "update", "--to", "same", "--dry-run")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "no base ruling changes")
}

func TestExtendsErrors(t *testing.T) {
	repo, commits := suite(t)

	plain := t.TempDir()
	write(t, plain, map[string]string{"gantry.yaml": "version: 1\nplatforms: {web: {}}\n", "docs/design/.keep": ""})
	code, _, errOut := run("--dir", plain, "extends", "status")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errOut, "no extends block")

	bad := t.TempDir()
	write(t, bad, map[string]string{"gantry.yaml": "version: 1\nextends: {name: suite}\n"})
	code, _, _ = run("--dir", bad, "extends", "status")
	assert.Equal(t, ExitFindings, code)

	code, _, _ = run("--dir", t.TempDir(), "extends", "status")
	assert.Equal(t, ExitUsage, code)

	dir := app(t, repo, commits[0])
	code, _, _ = run("--dir", dir, "extends", "status", "extra")
	assert.Equal(t, ExitUsage, code)

	// A commit the repository does not have.
	missing := app(t, repo, strings.Repeat("ab", 20))
	code, _, errOut = run("--dir", missing, "extends", "fetch")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errOut, "extends-unavailable")
	code, _, errOut = run("--dir", missing, "extends", "vendor")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errOut, "the base does not load at the pin")
	code, _, errOut = run("--dir", missing, "extends", "update")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errOut, "the base does not load at the pin")

	// A ref that names nothing, and a base that does not load there.
	code, _, errOut = run("--dir", dir, "extends", "update", "--to", "no-such-ref")
	assert.Equal(t, ExitUsage, code, errOut)
	gitIn(t, repo, "rm", "-q", "app-design/gantry.yaml")
	gitIn(t, repo, "commit", "-q", "-m", "broken")
	code, _, errOut = run("--dir", dir, "extends", "update")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errOut, "the pin is unchanged")
	assert.Contains(t, read(t, dir, "gantry.yaml"), commits[0])

	// repo . outside any repository.
	nowhere := app(t, ".", commits[0])
	code, _, errOut = run("--dir", nowhere, "extends", "update")
	assert.Equal(t, ExitUsage, code, errOut)

	// A working tree read in place of the pin.
	t.Setenv(hostexec.ExtendsDirEnv, filepath.Join(repo, "app-design"))
	code, out, _ := run("--dir", dir, "extends", "status")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "local: "+filepath.Join(repo, "app-design"))
	for _, sub := range []string{"fetch", "vendor", "update"} {
		code, _, errOut = run("--dir", dir, "extends", sub)
		assert.Equal(t, ExitUsage, code, sub)
		assert.Contains(t, errOut, "unset it to "+sub+" the pin")
	}
}

func TestExtendsThisRepo(t *testing.T) {
	repo, commits := suite(t)
	write(t, repo, map[string]string{
		"app/gantry.yaml":       "version: 1\nextends:\n  name: suite\n  repo: .\n  commit: " + commits[1] + "\n  path: app-design\nplatforms: {web: {}}\n",
		"app/docs/design/.keep": "",
	})
	dir := filepath.Join(repo, "app")
	code, out, _ := run("--dir", dir, "extends", "status")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "cache: none (repo .")
	code, out, _ = run("--dir", dir, "extends", "fetch")
	require.Equal(t, ExitOK, code)
	assert.Contains(t, out, "nothing to fetch")
	code, out, errOut := run("--dir", dir, "extends", "update", "--to", commits[2], "--dry-run")
	require.Equal(t, ExitOK, code, errOut)
	assert.Contains(t, out, "added: c")

	// A commit this repository lacks is read from the working tree, which
	// cannot be vendored.
	write(t, dir, map[string]string{"gantry.yaml": "version: 1\nextends:\n  name: suite\n  repo: .\n  commit: " + strings.Repeat("ab", 20) + "\n  path: app-design\nplatforms: {web: {}}\n"})
	code, _, errOut = run("--dir", dir, "extends", "vendor")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errOut, "cannot be vendored")
}

func TestRepin(t *testing.T) {
	from, to := strings.Repeat("a", 40), strings.Repeat("b", 40)
	got, err := repin([]byte("version: 1\nextends:\n  name: s\n  commit: \""+from+"\" # "+from+"\n"), from, to)
	require.NoError(t, err)
	assert.Equal(t, "version: 1\nextends:\n  name: s\n  commit: \""+to+"\" # "+from+"\n", string(got))
	got, err = repin([]byte("extends: {commit: "+from+"}"), from, to)
	require.NoError(t, err)
	assert.Equal(t, "extends: {commit: "+to+"}", string(got))

	for _, src := range []string{"", ": :\n\t-", "extends: {}\n", "extends: {commit: " + to + "}\n", "extends: {commit: [x]}\n"} {
		_, err = repin([]byte(src), from, to)
		assert.Error(t, err, src)
	}
	assert.Nil(t, mapValue(nil, "x"))
}

func TestWithConfig(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"gantry.yaml": "old", "x": "x"})
	d, err := osfs.Open(dir)
	require.NoError(t, err)
	defer func() { _ = d.Close() }()
	w := withConfig{d, []byte("new")}
	data, err := fs.ReadFile(w, "gantry.yaml")
	require.NoError(t, err)
	assert.Equal(t, "new", string(data))
	f, err := w.Open("gantry.yaml")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	data, err = fs.ReadFile(w, "x")
	require.NoError(t, err)
	assert.Equal(t, "x", string(data))
}
