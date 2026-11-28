// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// These tests compare core with the CLI on the same files. They are an
// external test package, as in Starboard, so that a CLI that one day
// imports core is no import cycle.
package core_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/cli"
	"github.com/c65llc/gantry/internal/diag"
)

// readTree reads every file under dir as Files.
func readTree(t *testing.T, dir string) Files {
	t.Helper()
	f := Files{}
	require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p) //nolint:gosec // a path under a test directory
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		f[filepath.ToSlash(rel)] = string(data)
		return nil
	}))
	return f
}

// writeTree writes f under a new temporary directory and returns it.
func writeTree(t *testing.T, f Files) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range f {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(data), 0o600))
	}
	return dir
}

// scoped reads dir as a host would: it lists every file with only
// gantry.yaml and starboard.yaml read, asks Scope which to read, and reads
// those alone.
func scoped(t *testing.T, dir string) Files {
	t.Helper()
	all := readTree(t, dir)
	listing := Files{}
	for name := range all {
		listing[name] = ""
	}
	for _, name := range []string{"gantry.yaml", "starboard.yaml"} {
		if data, ok := all[name]; ok {
			listing[name] = data
		}
	}
	sc, err := Scope(listing)
	require.NoError(t, err)
	f := Files{}
	for _, name := range sc.Read {
		f[name] = all[name]
	}
	return f
}

// projects are the projects the CLI and core are compared on: the two
// examples, a broken copy of minimal (a blank cell and an unresolved
// assertion ref), and a messy one (not formatted, a stale ledger and an
// orphaned generated page).
func projects(t *testing.T) map[string]Files {
	t.Helper()
	minimal := readTree(t, filepath.Join("..", "examples", "minimal"))
	broken := maps.Clone(minimal)
	safe := "docs/design/rulings/safe-area.md"
	broken[safe] = strings.Replace(broken[safe], `ios: "Pin bars to the safe area, never to the screen edge."`, `ios: ""`, 1)
	broken[safe] = strings.Replace(broken[safe], "testBarClearsTheHomeIndicator", "testNoSuchTest", 1)
	messy := maps.Clone(minimal)
	messy[safe] = strings.Replace(messy[safe], "noun: Safe area\nstatus: ruled\n", "status: ruled\nnoun: Safe areas\n", 1)
	messy["gantry.yaml"] = strings.Replace(messy["gantry.yaml"], "version: 1\n", "version:   1\n", 1)
	messy["docs/design/generated/x.md"] = "orphan\n"
	return map[string]Files{
		"minimal":         minimal,
		"reference-slice": readTree(t, filepath.Join("..", "examples", "reference-slice")),
		"broken":          broken,
		"messy":           messy,
	}
}

// gantry runs the CLI in-process and returns its exit status and stdout.
func gantry(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, strings.NewReader(""), &stdout, &stderr)
	require.NotEqual(t, cli.ExitUsage, code, stderr.String())
	return code, stdout.String()
}

// cliReport is the document `gantry lint --json` writes.
type cliReport struct {
	Version  int               `json:"version"`
	Errors   []diag.Diagnostic `json:"errors"`
	Warnings []diag.Diagnostic `json:"warnings"`
	Infos    []diag.Diagnostic `json:"infos"`
	Tally    []diag.TallyRow   `json:"tally"`
}

func bySeverity(ds []diag.Diagnostic, sev diag.Severity) []diag.Diagnostic {
	out := []diag.Diagnostic{}
	for _, d := range ds {
		if d.Severity == sev {
			out = append(out, d)
		}
	}
	return out
}

// TestLintMatchesCLI checks core.Lint, given only the files Scope names,
// against `gantry lint --json` on the whole tree: each severity's findings,
// the tally, the counts and pass/fail, with and without --strict.
func TestLintMatchesCLI(t *testing.T) {
	for name, f := range projects(t) {
		t.Run(name, func(t *testing.T) {
			dir := writeTree(t, f)
			in := scoped(t, dir)
			for _, strict := range []bool{false, true} {
				args := []string{"--dir", dir, "lint", "--json"}
				if strict {
					args = append(args, "--strict")
				}
				code, out := gantry(t, args...)
				var want cliReport
				require.NoError(t, json.Unmarshal([]byte(out), &want), out)

				got, err := Lint(in, LintOptions{Strict: strict})
				require.NoError(t, err)
				assert.Equal(t, want.Errors, bySeverity(got.Diagnostics, diag.Error))
				assert.Equal(t, want.Warnings, bySeverity(got.Diagnostics, diag.Warn))
				assert.Equal(t, want.Infos, bySeverity(got.Diagnostics, diag.Info))
				assert.Len(t, got.Diagnostics, got.Errors+got.Warnings+got.Infos)
				assert.Equal(t, want.Tally, got.Tally)
				assert.Equal(t, len(want.Errors), got.Errors)
				assert.Equal(t, len(want.Warnings), got.Warnings)
				assert.Equal(t, len(want.Infos), got.Infos)
				assert.Equal(t, code == cli.ExitOK, got.Passed, "strict=%v", strict)
			}
		})
	}
}

// TestCLIProjectsAreNotAllClean keeps the comparisons honest: the broken
// and messy projects have findings, and messy has files to format, pages
// to write and an orphan to remove.
func TestCLIProjectsAreNotAllClean(t *testing.T) {
	ps := projects(t)
	for _, name := range []string{"broken", "messy"} {
		got, err := Lint(ps[name], LintOptions{})
		require.NoError(t, err)
		assert.False(t, got.Passed, name)
	}
	fo, err := Format(ps["messy"])
	require.NoError(t, err)
	assert.NotEmpty(t, fo)
	gen, err := Generate(ps["messy"])
	require.NoError(t, err)
	assert.NotEmpty(t, gen.Write)
	assert.Equal(t, []string{"docs/design/generated/x.md"}, gen.Remove)
}

// TestFormatMatchesCLI applies core.Format's output to the files and
// compares the result with the tree `gantry fmt` leaves.
func TestFormatMatchesCLI(t *testing.T) {
	for name, f := range projects(t) {
		t.Run(name, func(t *testing.T) {
			dir := writeTree(t, f)
			in := scoped(t, dir)
			gantry(t, "--dir", dir, "fmt")
			want := readTree(t, dir)

			out, err := Format(in)
			require.NoError(t, err)
			got := maps.Clone(f)
			maps.Copy(got, out)
			assert.Equal(t, want, got)
		})
	}
}

// TestGenerateMatchesCLI applies core.Generate's changes to the files and
// compares the result with the tree `gantry generate` leaves. None of the
// projects has load errors, which core refuses.
func TestGenerateMatchesCLI(t *testing.T) {
	for name, f := range projects(t) {
		t.Run(name, func(t *testing.T) {
			dir := writeTree(t, f)
			in := scoped(t, dir)
			gantry(t, "--dir", dir, "generate")
			want := readTree(t, dir)

			res, err := Generate(in)
			require.NoError(t, err)
			got := maps.Clone(f)
			maps.Copy(got, res.Write)
			for _, name := range res.Remove {
				delete(got, name)
			}
			assert.Equal(t, want, got)
		})
	}
}
