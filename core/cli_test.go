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
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/cli"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
)

// readTree snapshots the project files, without the Git metadata the app host skips.
func readTree(t *testing.T, dir string) Files {
	t.Helper()
	f := Files{}
	require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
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

func TestReadTreeOmitsGitMetadata(t *testing.T) {
	project := Files{"gantry.yaml": "version: 1", "sample/.gantry/settings.json": "{}"}
	files := maps.Clone(project)
	files[".git/objects/maintenance.lock"] = "Git may remove this while maintaining the repository"
	files["sample/.git"] = "gitdir: ../.git/worktrees/sample"

	assert.Equal(t, project, readTree(t, writeTree(t, files)))
}

// scoped reads dir as a host would, in the two steps docs/reference/core.md
// gives: it lists every file with only gantry.yaml, starboard.yaml and
// airframe.yaml read and asks Scope; when <content>/evidence/manifest.yaml is listed it reads
// that into the listing and asks again. It reads Read in full and each of
// Heads only as far as evidence.HeadSize bytes.
func scoped(t *testing.T, dir string) Files {
	t.Helper()
	all := readTree(t, dir)
	listing := Files{}
	for name := range all {
		listing[name] = ""
	}
	for _, name := range []string{"gantry.yaml", "starboard.yaml", "airframe.yaml"} {
		if data, ok := all[name]; ok {
			listing[name] = data
		}
	}
	sc, err := Scope(listing)
	require.NoError(t, err)
	if manifest := sc.Content + "/evidence/manifest.yaml"; hasFile(listing, manifest) {
		listing[manifest] = all[manifest]
		sc, err = Scope(listing)
		require.NoError(t, err)
	}
	f := Files{}
	for _, name := range sc.Read {
		f[name] = all[name]
	}
	for _, name := range sc.Heads {
		f[name] = all[name][:min(len(all[name]), evidence.HeadSize)]
	}
	return f
}

// hasFile reports whether name is listed in f.
func hasFile(f Files, name string) bool {
	_, ok := f[name]
	return ok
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

// TestLoadErrorsMatchCLI: with a ruling that does not parse, `gantry
// generate` refuses and changes nothing, core.Generate refuses, and lint in
// both skips generated-stale for that reason.
func TestLoadErrorsMatchCLI(t *testing.T) {
	f := readTree(t, filepath.Join("..", "examples", "minimal"))
	f["docs/design/generated/x.md"] = "orphan\n"
	f["docs/design/rulings/broken.md"] = "---\nid: [\n---\n"
	dir := writeTree(t, f)
	in := scoped(t, dir)

	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"--dir", dir, "generate"}, strings.NewReader(""), &stdout, &stderr)
	assert.Equal(t, cli.ExitFindings, code)
	assert.Equal(t, "docs/design/rulings/broken.md:2: error yaml-syntax: did not find expected node content\n"+
		"gantry: the project has load errors; run gantry lint, fix them, then generate\n", stderr.String())
	assert.Empty(t, stdout.String())
	assert.Equal(t, f, readTree(t, dir), "nothing is written or removed")

	_, err := Generate(in)
	require.ErrorIs(t, err, ErrNotLoaded)

	_, out := gantry(t, "--dir", dir, "lint", "--json")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)
	got, err := Lint(in, LintOptions{})
	require.NoError(t, err)
	assert.Equal(t, want.Tally, got.Tally)
	assert.Equal(t, want.Errors, bySeverity(got.Diagnostics, diag.Error))
	for _, tally := range [][]diag.TallyRow{want.Tally, got.Tally} {
		assert.Contains(t, tally, diag.TallyRow{Rung: diag.RungSchema, Rule: "generated-stale", Skipped: "the project has load errors; fix them first"})
	}
}

// siblings is examples/minimal with the files Scope reads outside the
// content directory: a Starboard registry that an @screen ref resolves
// against, airframe.yaml, and a lint baseline, written by the CLI, that
// suppresses a real cell-unasserted warning.
func siblings(t *testing.T) Files {
	t.Helper()
	f := readTree(t, filepath.Join("..", "examples", "minimal"))
	tabs := "docs/design/rulings/tabs.md"
	f[tabs] = strings.Replace(f[tabs], "  - {kind: unit-test, ref: \"tabs › shows the selected tab\", platform: web}\n", "", 1)
	f[tabs] += "On @screen:home#tabs the bar sits at the bottom; see @component:tab-bar.\n"
	f["starboard.yaml"] = "version: 1\ncontent: ui/flows\n"
	f["ui/flows/screens.yaml"] = "screens:\n  home:\n    layout:\n      - {name: tabs, kind: tabs}\n"
	f["airframe.yaml"] = "content: ../x\n" // unreadable: the @component ref stays unchecked
	dir := writeTree(t, f)
	gantry(t, "--dir", dir, "generate")
	gantry(t, "--dir", dir, "lint", "--update-baseline")
	return readTree(t, dir)
}

// TestAirframeMatchesCLI: with Airframe's files in the tree, core.Lint on
// the scoped files gives what `gantry lint --json` gives on the tree. The
// unreadable token file is an info only if scope listed it, so a host that
// read less than the CLI would differ.
func TestAirframeMatchesCLI(t *testing.T) {
	f := siblings(t)
	f["airframe.yaml"] = "version: 1\ncontent: ui/ds\n"
	f["ui/ds/base.tokens.json"] = `{"gray": {"$type": "color", "50": {"$value": "#fafafa"}}}`
	f["ui/ds/themes/dark.tokens.json"] = `{"gray": {"50": {"$value": "#111"}}}`
	f["ui/ds/broken.tokens.json"] = `{"half": {"$value": `
	f["ui/ds/components/tab-bar.yaml"] = "id: tab-bar\n"
	f["ui/ds/components/broken.yaml"] = "id: [\n"
	f["ui/ds/notes/nested.tokens.json"] = `{"x": {"$value": 1}`
	f["elsewhere/other.tokens.json"] = `not read`
	dir := writeTree(t, f)
	in := scoped(t, dir)
	for _, name := range []string{"airframe.yaml", "ui/ds/base.tokens.json", "ui/ds/themes/dark.tokens.json", "ui/ds/components/tab-bar.yaml"} {
		assert.Contains(t, in, name)
	}
	assert.NotContains(t, in, "elsewhere/other.tokens.json")

	_, out := gantry(t, "--dir", dir, "lint", "--json")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)
	got, err := Lint(in, LintOptions{})
	require.NoError(t, err)
	assert.Equal(t, want.Tally, got.Tally)
	assert.Equal(t, want.Errors, bySeverity(got.Diagnostics, diag.Error))
	assert.Equal(t, want.Warnings, bySeverity(got.Diagnostics, diag.Warn))
	assert.Equal(t, want.Infos, bySeverity(got.Diagnostics, diag.Info))

	var unreadable []string
	for _, d := range got.Diagnostics {
		if d.Rule == "sibling-unreadable" {
			unreadable = append(unreadable, d.File)
		}
	}
	assert.ElementsMatch(t, []string{"ui/ds/broken.tokens.json", "ui/ds/components/broken.yaml", "ui/ds/notes/nested.tokens.json"}, unreadable)
}

func TestSiblingsMatchCLI(t *testing.T) {
	f := siblings(t)
	require.Contains(t, f, ".gantry/lint.baseline.json")
	dir := writeTree(t, f)
	in := scoped(t, dir)
	for _, name := range []string{".gantry/lint.baseline.json", ".gitattributes", "starboard.yaml", "ui/flows/screens.yaml", "airframe.yaml"} {
		assert.Contains(t, in, name)
	}
	_, out := gantry(t, "--dir", dir, "lint", "--json")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)
	got, err := Lint(in, LintOptions{})
	require.NoError(t, err)
	assert.Equal(t, want.Tally, got.Tally)
	assert.Equal(t, want.Errors, bySeverity(got.Diagnostics, diag.Error))
	assert.Equal(t, want.Warnings, bySeverity(got.Diagnostics, diag.Warn))
	assert.Equal(t, want.Infos, bySeverity(got.Diagnostics, diag.Info))
	assert.True(t, got.Passed)

	row := func(rule string) diag.TallyRow {
		for _, r := range got.Tally {
			if r.Rule == rule {
				return r
			}
		}
		t.Fatalf("no tally row for %s", rule)
		return diag.TallyRow{}
	}
	assert.Equal(t, 1, row("cell-unasserted").Baselined, "the baseline suppresses the warning")
	assert.Zero(t, row("cell-unasserted").Findings)
	// The @screen ref resolved against the registry: the one unchecked
	// sibling ref is Airframe's, left unchecked because airframe.yaml cannot
	// be read, and its finding matches the baseline's entry.
	assert.Equal(t, diag.TallyRow{Rung: diag.RungRefs, Rule: "sibling-unchecked", Examined: 1, Baselined: 1}, row("sibling-unchecked"))
	assert.Contains(t, f[".gantry/lint.baseline.json"], "1 @component/@token refs unchecked (airframe.yaml could not be read: content ../x must be a relative path inside the project)")
	assert.NotContains(t, f[".gantry/lint.baseline.json"], "@screen")
	assert.Equal(t, 2, row("ref-unresolved").Examined)
	assert.Zero(t, row("ref-unresolved").Findings)
}

// git runs git in dir, isolated from the user's configuration.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // the test's own git arguments
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

// TestHistoryMatchesCLI commits examples/minimal, retitles a defect and
// edits a ruling's cell with no amendment, and compares `gantry lint --base
// HEAD` with core.Lint given the committed files. The CLI's merge-base of
// HEAD and HEAD is HEAD, so the ancestor is the committed files too.
func TestHistoryMatchesCLI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	base := readTree(t, filepath.Join("..", "examples", "minimal"))
	dir := writeTree(t, base)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")

	head := maps.Clone(base)
	d1, safe := "docs/design/defects/D-0001.md", "docs/design/rulings/safe-area.md"
	head[d1] = strings.Replace(head[d1], "title: The tab bar clips under the home indicator", "title: The tab bar is clipped", 1)
	head[safe] = strings.Replace(head[safe], "never to the screen edge.", "never to the edge.", 1)
	require.NotEqual(t, base[d1], head[d1])
	require.NotEqual(t, base[safe], head[safe])
	for _, name := range []string{d1, safe} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(head[name]), 0o600))
	}
	gantry(t, "--dir", dir, "generate")
	in := scoped(t, dir)

	_, out := gantry(t, "--dir", dir, "lint", "--json", "--base", "HEAD")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)
	got, err := Lint(in, LintOptions{Base: base, Ancestor: base})
	require.NoError(t, err)
	assert.Equal(t, want.Tally, got.Tally)
	assert.Equal(t, want.Errors, bySeverity(got.Diagnostics, diag.Error))
	assert.Equal(t, want.Warnings, bySeverity(got.Diagnostics, diag.Warn))
	assert.Equal(t, want.Infos, bySeverity(got.Diagnostics, diag.Info))
	assert.True(t, slices.ContainsFunc(got.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Rule == "ruling-edited-without-amendment"
	}), "the history rules found the edit: %v", got.Diagnostics)
	assert.False(t, got.Passed)
}

// TestReferenceSliceResolvesAirframe: the reference example cites an
// Airframe component and two tokens, which resolve, so nothing is unchecked.
func TestReferenceSliceResolvesAirframe(t *testing.T) {
	in := scoped(t, filepath.Join("..", "examples", "reference-slice"))
	for _, name := range []string{"airframe.yaml", "design-system/base.tokens.json", "design-system/components/tab-bar.yaml"} {
		require.Contains(t, in, name)
	}
	res, err := Lint(in, LintOptions{})
	require.NoError(t, err)
	assert.True(t, res.Passed)
	for _, d := range res.Diagnostics {
		assert.NotEqual(t, "sibling-unchecked", d.Rule)
		assert.NotEqual(t, "ref-unresolved", d.Rule)
	}
}
