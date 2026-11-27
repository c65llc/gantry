// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gitIn runs git in dir with an identity, so that commits work anywhere.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: a test runs git on its own temp repository
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// put writes a file under dir.
func put(t *testing.T, dir, name, data string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(data), 0o600))
}

const (
	baseConfig = "version: 1\nplatforms:\n  ios:\n    tests: [\"ios/**/*.swift\"]\n"
	baseSwift  = "class T { func testA() {} }\n"
	baseRuling = "---\nid: x\nnoun: X\nstatus: ruled\nowner: split\ncells:\n  ios: i\nassertions:\n  - {kind: ui-test, ref: T.testA, platform: ios}\n---\n"
)

// gitRepo is a repository whose main branch holds the project and whose
// current branch is feature, at the same commit.
func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "ios/T.swift", baseSwift)
	for name, data := range files {
		put(t, dir, name, data)
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	gitIn(t, dir, "checkout", "-q", "-b", "feature")
	return dir
}

func TestLintBaseCatchesAnUnamendedEdit(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": baseConfig, "docs/design/rulings/x.md": baseRuling})
	code, out, errs := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out+errs)
	assert.Contains(t, out, "history ruling-edited-without-amendment: examined 1, findings 0")

	put(t, dir, "docs/design/rulings/x.md", "---\nid: x\nnoun: X\nstatus: ruled\nowner: split\ncells:\n  ios: changed\nassertions:\n  - {kind: ui-test, ref: T.testA, platform: ios}\n---\n")
	code, out, _ = lintIn(dir, "--base", "main")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "docs/design/rulings/x.md:6: error ruling-edited-without-amendment: ")

	code, out, _ = lintIn(dir, "--base", "main", "--json")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, `"rule": "ruling-edited-without-amendment"`)
}

func TestLintBaseUnavailable(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": baseConfig, "docs/design/rulings/x.md": baseRuling})
	code, out, errs := lintIn(dir, "--base", "origin/nope")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "gantry: cannot read --base origin/nope: ")
	assert.Contains(t, errs, "fetch-depth: 0")
	assert.Contains(t, out, "error base-unavailable: cannot read --base origin/nope")
	assert.Contains(t, out, "(skipped: --base did not load)")
}

func TestLintBaseWithNoProjectAtTheRef(t *testing.T) {
	dir := gitRepo(t, map[string]string{"README.md": "hi\n"})
	put(t, dir, "gantry.yaml", baseConfig)
	put(t, dir, "docs/design/rulings/x.md", baseRuling)
	code, out, errs := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out+errs)
	assert.Contains(t, out, "info base-empty: main has no gantry.yaml that loads")
	assert.Contains(t, out, "0 errors, 0 warnings, 1 info")
	assert.NotContains(t, out, "did not load)", "the history rules ran")
}

func TestLintBaseWithABrokenConfigAtTheRef(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": "version: [\n"})
	put(t, dir, "gantry.yaml", baseConfig)
	put(t, dir, "docs/design/rulings/x.md", baseRuling)
	code, out, _ := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "info base-empty: ")
}

func TestLintBaseWithNoContentAtTheRef(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": baseConfig})
	put(t, dir, "docs/design/rulings/x.md", baseRuling)
	code, out, errs := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out+errs)
	assert.NotContains(t, out, "base-unavailable")
	assert.Contains(t, out, "history defect-id-removed: examined 0, findings 0")
}

func TestLintBaseWhenHeadConfigDoesNotLoad(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": baseConfig})
	put(t, dir, "gantry.yaml", "version: [\n")
	code, out, _ := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "yaml-syntax")
}

// lintIn regenerates the pages of the project in dir, so that generated-stale
// is not what a test sees, then runs `gantry lint` with args.
func lintIn(dir string, args ...string) (int, string, string) {
	run("--dir", dir, "generate")
	return run(append([]string{"--dir", dir, "lint"}, args...)...)
}
