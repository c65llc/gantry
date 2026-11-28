// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeGit answers git's subcommands from a table; a missing key is an error.
func fakeGit(answers map[string]string) gitRunner {
	return func(_ string, args ...string) ([]byte, error) {
		if out, ok := answers[args[0]]; ok {
			return []byte(out), nil
		}
		return nil, &gitError{args: args[0], stderr: "fatal: nope\n"}
	}
}

func names(cs []DoctorCheck) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func TestDoctorAllOK(t *testing.T) {
	dir := resolved(t)
	write(t, dir, "gantry.yaml", "version: 1\n")
	write(t, dir, ".gitattributes", "* text=auto eol=lf\n")
	cs := doctor(dir, fakeGit(map[string]string{
		"--version": "git version 2.50.0\n", "rev-parse": dir + "\n", "lfs": "git-lfs/3.6.0\n", "config": "git-lfs filter-process\n",
	}))
	assert.Equal(t, []string{"git", "work tree", "gantry.yaml", ".gitattributes", "git-lfs", "lfs filter"}, names(cs))
	for _, c := range cs {
		assert.True(t, c.OK, "%s: %s", c.Name, c.Detail)
	}
	assert.Equal(t, "git version 2.50.0", cs[0].Detail)
}

func TestDoctorNotAWorkTree(t *testing.T) {
	cs := doctor(t.TempDir(), fakeGit(map[string]string{"--version": "git version 2\n"}))
	require.Len(t, cs, 6)
	assert.True(t, cs[0].OK)
	for _, i := range []int{1, 2, 3, 5} {
		c := cs[i]
		assert.False(t, c.OK, c.Name)
		assert.Equal(t, "not a git work tree", c.Detail, c.Name)
	}
	assert.False(t, cs[4].OK) // lfs also fails in the fake
}

func TestDoctorGitMissing(t *testing.T) {
	cs := doctor(t.TempDir(), func(string, ...string) ([]byte, error) { return nil, errors.New("running git: not found") })
	assert.False(t, cs[0].OK)
	assert.Contains(t, cs[0].Detail, "not found")
}

func TestDoctorFilesAbsentOrWrong(t *testing.T) {
	dir := resolved(t)
	run := fakeGit(map[string]string{"--version": "v", "rev-parse": dir, "lfs": "x"})
	cs := doctor(dir, run)
	assert.False(t, cs[2].OK)
	assert.Equal(t, "gantry.yaml not found", cs[2].Detail)
	assert.False(t, cs[3].OK)
	assert.Contains(t, cs[3].Detail, "* text=auto eol=lf")

	write(t, dir, "gantry.yaml", validConfig("kb"))
	write(t, dir, ".gitattributes", "kb/generated/** -text\n")
	cs = doctor(dir, run)
	assert.True(t, cs[2].OK)
	assert.True(t, cs[3].OK, cs[3].Detail)

	write(t, dir, ".gitattributes", "docs/design/generated/** -text\n")
	cs = doctor(dir, run)
	assert.False(t, cs[3].OK)

	write(t, dir, "gantry.yaml", "version: [\n")
	cs = doctor(dir, run)
	assert.True(t, cs[2].OK) // present; content falls back to the default
	assert.True(t, cs[3].OK)
}

func TestDoctorReal(t *testing.T) {
	dir := repo(t)
	cs := Doctor(dir)
	require.Len(t, cs, 6)
	assert.True(t, cs[0].OK)
	assert.True(t, cs[1].OK)
	assert.False(t, cs[2].OK)
}

func TestDoctorNotARealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())
	cs := Doctor(t.TempDir())
	assert.False(t, cs[1].OK)
}

// validConfig is the smallest gantry.yaml that loads, with the content directory.
func validConfig(content string) string {
	return "version: 1\ncontent: " + content + "\n" + `platforms:
  web: { label: Web, tests: ["**/*.test.ts"] }
appearances: [light, dark]
ids:
  defect: { prefix: "D-", width: 4 }
  pass: { width: 3 }
rulings:
  owners: [os]
  required: [noun, owner, cells, assertion]
defects:
  severities: [blocking]
  classes:
    unruled: { owes: { anyOf: [amendment] } }
evidence:
  store: { backend: lfs }
`
}

// resolved is a temp dir with symlinks resolved, as git reports toplevels.
func resolved(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return d
}

func TestDoctorSubdirProject(t *testing.T) {
	root := resolved(t)
	run := fakeGit(map[string]string{"--version": "v", "rev-parse": root, "lfs": "x"})
	write(t, root, "sub/gantry.yaml", validConfig("kb"))
	sub := filepath.Join(root, "sub")

	cs := doctor(sub, run)
	assert.True(t, cs[2].OK)
	assert.Equal(t, filepath.ToSlash(filepath.Join(sub, "gantry.yaml")), cs[2].Detail)
	assert.False(t, cs[3].OK)

	write(t, root, "sub/.gitattributes", "kb/generated/** -text\n")
	assert.True(t, doctor(sub, run)[3].OK)

	// Found from a directory below the project, too.
	write(t, root, "sub/deeper/x", "")
	assert.True(t, doctor(filepath.Join(sub, "deeper"), run)[2].OK)
}

func TestDoctorSubdirProjectPrefixedAtRoot(t *testing.T) {
	root := resolved(t)
	run := fakeGit(map[string]string{"--version": "v", "rev-parse": root, "lfs": "x"})
	write(t, root, "sub/gantry.yaml", validConfig("kb"))
	sub := filepath.Join(root, "sub")

	write(t, root, ".gitattributes", "kb/generated/** -text\n")
	c := doctor(sub, run)[3]
	assert.False(t, c.OK)
	assert.Contains(t, c.Detail, "sub/kb/generated/** -text")

	write(t, root, ".gitattributes", "sub/kb/generated/** -text\n")
	assert.True(t, doctor(sub, run)[3].OK)
}

func TestDoctorNoProjectUnderRoot(t *testing.T) {
	root := resolved(t)
	run := fakeGit(map[string]string{"--version": "v", "rev-parse": root, "lfs": "x"})
	cs := doctor(root, run)
	assert.False(t, cs[2].OK)
	assert.Equal(t, "gantry.yaml not found", cs[2].Detail)
	assert.False(t, cs[3].OK)
}

func TestDoctorLFSFilter(t *testing.T) {
	dir := resolved(t)
	base := map[string]string{"--version": "v", "rev-parse": dir, "lfs": "x"}
	filter := func(answers map[string]string) DoctorCheck {
		cs := doctor(dir, fakeGit(answers))
		require.Len(t, cs, 6)
		return cs[5]
	}

	set := map[string]string{"config": "git-lfs filter-process\n"}
	for k, v := range base {
		set[k] = v
	}
	c := filter(set)
	assert.Equal(t, "lfs filter", c.Name)
	assert.True(t, c.OK, c.Detail)
	assert.Equal(t, "git-lfs filter-process", c.Detail)

	// git config --get exits 1 with no output when the key is unset; an empty
	// value is unset too.
	assert.False(t, filter(base).OK)
	empty := map[string]string{"config": "\n"}
	for k, v := range base {
		empty[k] = v
	}
	c = filter(empty)
	assert.False(t, c.OK)
	assert.Equal(t, "run git lfs install", c.Detail)
}
