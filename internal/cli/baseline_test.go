// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/project"
)

// blankFS is lintFS with a blank cell, one finding.
func blankFS() project.MemFS {
	m := lintFS()
	m["docs/design/rulings/x.md"] = []byte(strings.Replace(lintRuling, "  ios: i\n", "  ios: \"\"\n", 1))
	return m
}

func TestUpdateBaselineThenLint(t *testing.T) {
	fsys := blankFS()
	var out, errb bytes.Buffer
	assert.Equal(t, ExitOK, updateBaseline(fsys, &out, &errb))
	assert.Contains(t, out.String(), "wrote "+baseline.File+"\n")
	assert.Empty(t, errb.String())
	assert.Contains(t, string(fsys[baseline.File]), `"rule": "ruling-cell-blank"`)

	code, out2, _ := lintRun(fsys, "text", false)
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out2, "schema ruling-cell-blank: examined 1, findings 0 (+1 baselined)\n")
	assert.Contains(t, out2, "0 errors, 0 warnings, 0 infos")

	code, out2, _ = lintRun(fsys, "json", false)
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out2, `"baselined": 1`)

	// A new violation is not in the baseline.
	fsys["docs/design/rulings/y.md"] = []byte(strings.Replace(strings.Replace(lintRuling, "id: x", "id: y", 1), "noun: X", "noun: Y", 1))
	fsys["docs/design/rulings/y.md"] = []byte(strings.Replace(string(fsys["docs/design/rulings/y.md"]), "  ios: i\n", "  ios: \"\"\n", 1))
	code, out2, _ = lintRun(fsys, "text", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out2, "docs/design/rulings/y.md")
	assert.NotContains(t, out2, "docs/design/rulings/x.md:")
}

func TestUpdateBaselineIgnoresTheOldBaseline(t *testing.T) {
	fsys := blankFS()
	fsys[baseline.File] = []byte(`{"version":1,"entries":[{"rule":"gone","file":"a","path":"","message":"m"}]}`)
	var out, errb bytes.Buffer
	assert.Equal(t, ExitOK, updateBaseline(fsys, &out, &errb))
	assert.NotContains(t, string(fsys[baseline.File]), `"gone"`)

	fsys = lintFS()
	assert.Equal(t, ExitOK, updateBaseline(fsys, &out, &errb))
	assert.Contains(t, string(fsys[baseline.File]), `"entries": []`)
}

func TestUpdateBaselineFailures(t *testing.T) {
	var out, errb bytes.Buffer
	assert.Equal(t, ExitFindings, updateBaseline(project.MemFS{"gantry.yaml": []byte("version: [\n")}, &out, &errb))
	assert.Contains(t, errb.String(), "yaml-syntax")
	assert.Empty(t, out.String())

	errb.Reset()
	assert.Equal(t, ExitUsage, updateBaseline(project.MemFS{}, &out, &errb))
	assert.Contains(t, errb.String(), "gantry:")

	errb.Reset()
	assert.Equal(t, ExitUsage, updateBaseline(readOnlyFS{blankFS()}, &out, &errb))
	assert.Contains(t, errb.String(), "disk full")
}

// readOnlyFS is a WriteFS whose writes fail.
type readOnlyFS struct{ project.MemFS }

func (readOnlyFS) WriteFile(string, []byte) error { return errors.New("disk full") }
func (readOnlyFS) Remove(string) error            { return nil }

func TestLintWithAMalformedBaseline(t *testing.T) {
	fsys := lintFS()
	fsys[baseline.File] = []byte("{")
	code, _, errs := lintRun(fsys, "text", false)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, baseline.File)
}

func TestLintUpdateBaselineCommand(t *testing.T) {
	dir := t.TempDir()
	for name, data := range blankFS() {
		put(t, dir, name, string(data))
	}
	code, out, errs := lintIn(dir, "--update-baseline")
	assert.Equal(t, ExitOK, code, out+errs)
	data, err := os.ReadFile(filepath.Join(dir, ".gantry", "lint.baseline.json")) //nolint:gosec // G304: a file in the test's own temp dir
	require.NoError(t, err)
	assert.Contains(t, string(data), "ruling-cell-blank")

	code, out, _ = lintIn(dir)
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "(+1 baselined)")

	code, _, errs = lintIn(dir, "--update-baseline", "--base", "main")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "--update-baseline")
	code, _, _ = lintIn(dir, "--update-baseline", "extra")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", filepath.Join(dir, "missing"), "lint", "--update-baseline")
	assert.Equal(t, ExitUsage, code)
}

func TestLintBaseCatchesAGrownBaseline(t *testing.T) {
	dir := gitRepo(t, map[string]string{"gantry.yaml": baseConfig, "docs/design/rulings/x.md": baseRuling})
	code, out, errs := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out+errs)
	assert.Contains(t, out, "history baseline-grew: examined 0, findings 0")

	put(t, dir, baseline.File, `{"version":1,"entries":[{"rule":"r","file":"a.md","path":"","message":"m"}]}`)
	code, out, _ = lintIn(dir, "--base", "main")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, ".gantry/lint.baseline.json: error baseline-grew: ")

	// Committed on main, the same entry is not growth.
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "baseline")
	gitIn(t, dir, "branch", "-f", "main", "HEAD")
	code, out, _ = lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out)
	assert.Contains(t, out, "history baseline-grew: examined 1, findings 0")
}

func TestLintBaseFirstPRMayCarryABaseline(t *testing.T) {
	dir := gitRepo(t, map[string]string{"README.md": "hi\n"})
	put(t, dir, "gantry.yaml", baseConfig)
	put(t, dir, "docs/design/rulings/x.md", baseRuling)
	put(t, dir, baseline.File, `{"version":1,"entries":[{"rule":"r","file":"a.md","path":"","message":"m"}]}`)
	code, out, errs := lintIn(dir, "--base", "main")
	assert.Equal(t, ExitOK, code, out+errs)
	assert.Contains(t, out, "history baseline-grew: examined 0, findings 0 (skipped: base has no gantry project)")
}

func TestUpdateBaselineNeverWritesALoadFailure(t *testing.T) {
	fsys := blankFS()
	fsys["docs/design/rulings/z.md"] = []byte(strings.Replace(strings.Replace(lintRuling, "id: x", "id: wrong", 1), "noun: X", "noun: Z", 1))
	var out, errb bytes.Buffer
	assert.Equal(t, ExitOK, updateBaseline(fsys, &out, &errb))
	assert.Contains(t, string(fsys[baseline.File]), `"rule": "ruling-cell-blank"`)
	assert.NotContains(t, string(fsys[baseline.File]), "record-file-mismatch")
	assert.Contains(t, errb.String(), "record-file-mismatch", "says what it left out")
	assert.Contains(t, errb.String(), "never baselined")

	code, out2, _ := lintRun(fsys, "text", false)
	assert.Equal(t, ExitFindings, code, "a baselined project that gantry cannot read is not clean")
	assert.Contains(t, out2, "record-file-mismatch")
}
