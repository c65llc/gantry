// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/project"
)

// run runs the command line and returns its status and both streams.
func run(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = Run(args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// withTable swaps in a command table for the test: a group, a command with
// flags and arguments, and a hidden command, so the framework's every path
// runs without depending on the real commands.
func withTable(t *testing.T) *[]string {
	t.Helper()
	oldC, oldH := Commands, handlers
	t.Cleanup(func() { Commands, handlers = oldC, oldH })
	seen := new([]string)
	Commands = []Command{
		{Name: "echo", Args: "<word>", Summary: "Echo.", Flags: []Flag{
			{Name: "loud", Summary: "shout"},
			{Name: "o", Arg: "FILE", Summary: "out"},
			{Name: "tag", Arg: "T", Repeat: true, Summary: "tags"},
		}},
		{Name: "grp", Summary: "A group.", Subcommands: []Command{
			{Name: "one", Summary: "First."},
			{Name: "two", Args: "<x>", Summary: "Second."},
		}},
		{Name: "secret", Summary: "Hidden.", Hidden: true},
	}
	handlers = map[string]func(*invocation) int{
		"echo": func(inv *invocation) int {
			*seen = append(*seen, strings.Join(inv.args, ","), inv.value("o"), strings.Join(*inv.lists["tag"], "+"))
			if *inv.bools["loud"] {
				*seen = append(*seen, "LOUD")
			}
			return ExitOK
		},
		"grp one": func(inv *invocation) int { return inv.fail(errors.New("boom")) },
		"grp two": func(*invocation) int { return ExitFindings },
		"secret":  func(*invocation) int { return ExitOK },
	}
	return seen
}

func TestVersion(t *testing.T) {
	code, out, errs := run("version")
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, "gantry dev\n", out)
	assert.Empty(t, errs)

	code, out, errs = run("version", "extra")
	assert.Equal(t, ExitUsage, code)
	assert.Empty(t, out)
	assert.Contains(t, errs, "version takes no arguments")
	assert.Contains(t, errs, "usage: gantry [--dir D] version\n")
}

func TestUsage(t *testing.T) {
	withTable(t)
	for _, args := range [][]string{{"--help"}, {"help"}} {
		code, out, errs := run(args...)
		assert.Equal(t, ExitOK, code)
		assert.Empty(t, errs)
		assert.Contains(t, out, "Usage: gantry [--dir D] <command> [flags]")
		assert.Contains(t, out, "  echo [--loud] [-o FILE] [--tag T]... <word>")
		assert.Contains(t, out, "  grp one")
		assert.Contains(t, out, "  grp two <x>")
		assert.NotContains(t, out, "secret")
		assert.Contains(t, out, "--dir D")
	}

	code, out, errs := run()
	assert.Equal(t, ExitUsage, code)
	assert.Empty(t, out)
	assert.Contains(t, errs, "Usage: gantry")

	code, _, errs = run("nope")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "unknown command nope")

	code, _, errs = run("--bogus", "echo")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "flag provided but not defined: -bogus")
}

func TestCommandFlagsAndArgs(t *testing.T) {
	seen := withTable(t)
	code, _, _ := run("echo", "a", "--loud", "b", "-o", "f", "--tag", "x", "--tag", "y")
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, []string{"a,b", "f", "x+y", "LOUD"}, *seen)

	*seen = nil
	code, _, _ = run("echo", "--", "--loud", "z")
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, []string{"--loud,z", "", ""}, *seen)

	code, _, errs := run("echo", "-o", "a", "-o", "b")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "-o given more than once")

	code, _, errs = run("echo", "--bogus")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "usage: gantry [--dir D] echo [--loud]")

	code, out, errs := run("echo", "--help")
	assert.Equal(t, ExitOK, code)
	assert.Empty(t, errs)
	assert.Contains(t, out, "usage: gantry [--dir D] echo")
	assert.Contains(t, out, "--tag T")
	assert.Contains(t, out, "-o FILE")

	code, _, _ = run("secret")
	assert.Equal(t, ExitOK, code)
}

func TestGroups(t *testing.T) {
	withTable(t)
	code, _, errs := run("grp", "one")
	assert.Equal(t, ExitUsage, code)
	assert.Equal(t, "gantry: boom\n", errs)

	code, _, _ = run("grp", "two", "x")
	assert.Equal(t, ExitFindings, code)

	for _, args := range [][]string{{"grp", "help"}, {"grp", "--help"}} {
		code, out, errs := run(args...)
		assert.Equal(t, ExitOK, code)
		assert.Empty(t, errs)
		assert.Contains(t, out, "usage: gantry [--dir D] grp <subcommand>")
		assert.Contains(t, out, "two <x>")
	}

	code, _, errs = run("grp")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "gantry grp: missing subcommand; use one or two")

	code, _, errs = run("grp", "three")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "unknown subcommand three")
}

func TestOrList(t *testing.T) {
	assert.Equal(t, "", orList(nil))
	assert.Equal(t, "a", orList([]string{"a"}))
	assert.Equal(t, "a or b", orList([]string{"a", "b"}))
	assert.Equal(t, "a, b or c", orList([]string{"a", "b", "c"}))
}

func TestFlagSpelling(t *testing.T) {
	assert.Equal(t, "-o", Flag{Name: "o"}.dashed())
	assert.Equal(t, "--dir D", Flag{Name: "dir", Arg: "D"}.spelling())
	assert.Equal(t, "[--xy A]...", Flag{Name: "xy", Arg: "A", Repeat: true}.synopsis())
}

// failWriter fails every write.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestStdoutWriteFailure(t *testing.T) {
	var errb bytes.Buffer
	code := Run([]string{"version"}, strings.NewReader(""), failWriter{}, &errb)
	require.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "gantry: writing output: disk full")
}

func TestListValueZero(t *testing.T) {
	assert.Equal(t, "", listValue{}.String())
	v := []string{"a", "b"}
	assert.Equal(t, "a,b", listValue{&v}.String())
}

// failWrite is a project file system that refuses every write.
type failWrite struct{ project.MemFS }

func (failWrite) WriteFile(string, []byte) error { return errors.New("disk full") }

const fmtConfig = "version: 1\nplatforms:\n  web: {}\n  ios: {}\n"

const fmtRuling = "---\nnoun: N\nid: x\nowner: split\ncells:\n  ios: i\n  web: w\nassertions:\n  - {kind: ui-test, ref: T, platform: ios}\n---\nBody.  \n"

func fmtProject() project.MemFS {
	return project.MemFS{
		"gantry.yaml":                []byte(fmtConfig),
		"docs/design/rulings/x.md":   []byte(fmtRuling),
		"docs/design/defects/D-1.md": []byte("---\nid: D-1\ntitle: [\n---\n"),
		"docs/design/primers/web.md": []byte("---\nplatform: web\nlines: []\n---\n"),
	}
}

func TestFormatProject(t *testing.T) {
	var out, errb bytes.Buffer
	fsys := fmtProject()
	assert.Equal(t, ExitFindings, formatProject(fsys, true, &out, &errb))
	assert.Equal(t, "docs/design/rulings/x.md\n", out.String())
	assert.Contains(t, errb.String(), "docs/design/defects/D-1.md: ")
	assert.Equal(t, fmtRuling, string(fsys["docs/design/rulings/x.md"]), "--check writes nothing")

	out.Reset()
	errb.Reset()
	assert.Equal(t, ExitFindings, formatProject(fsys, false, &out, &errb), "the broken defect still fails")
	assert.Equal(t, "docs/design/rulings/x.md\n", out.String())
	assert.Equal(t, "---\nid: x\nnoun: N\nowner: split\ncells:\n  web: w\n  ios: i\nassertions:\n  - {kind: ui-test, ref: T, platform: ios}\n---\nBody.\n",
		string(fsys["docs/design/rulings/x.md"]))
	assert.Equal(t, "---\nid: D-1\ntitle: [\n---\n", string(fsys["docs/design/defects/D-1.md"]), "a broken file is left alone")

	delete(fsys, "docs/design/defects/D-1.md")
	out.Reset()
	assert.Equal(t, ExitOK, formatProject(fsys, true, &out, &errb))
	assert.Empty(t, out.String())
}

func TestFormatProjectFailures(t *testing.T) {
	var out, errb bytes.Buffer
	assert.Equal(t, ExitUsage, formatProject(project.MemFS{}, false, &out, &errb))
	assert.Contains(t, errb.String(), "no gantry.yaml")

	errb.Reset()
	assert.Equal(t, ExitFindings, formatProject(project.MemFS{"gantry.yaml": []byte("platforms: [\n")}, false, &out, &errb))
	assert.Contains(t, errb.String(), "gantry.yaml")

	errb.Reset()
	assert.Equal(t, ExitUsage, formatProject(failWrite{fmtProject()}, false, &out, &errb))
	assert.Contains(t, errb.String(), "disk full")
}

func TestFmtCommand(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte("platforms:\n  web: {}\nversion: 1\n"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "docs"), 0o750))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "docs", "design"), 0o750))

	code, stdout, _ := run("--dir", dir, "fmt", "--check")
	assert.Equal(t, ExitFindings, code)
	assert.Equal(t, "gantry.yaml\n", stdout)
	code, _, _ = run("--dir", dir, "fmt")
	assert.Equal(t, ExitOK, code)
	data, err := os.ReadFile(filepath.Join(dir, "gantry.yaml")) //nolint:gosec // G304: a file in the test's own temp dir
	require.NoError(t, err)
	assert.Equal(t, "version: 1\nplatforms:\n  web: {}\n", string(data))

	code, _, stderr := run("--dir", dir, "fmt", "extra")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, stderr, "takes no arguments")
	code, _, _ = run("--dir", filepath.Join(dir, "missing"), "fmt")
	assert.Equal(t, ExitUsage, code)
	file := filepath.Join(dir, "gantry.yaml")
	code, _, _ = run("--dir", file, "fmt")
	assert.Equal(t, ExitUsage, code)
}

const lintConfig = "version: 1\nplatforms:\n  web: {}\n  ios:\n    tests: [\"ios/**/*.swift\"]\ncore:\n  tests: [\"core/**/*.rs\"]\n"

const lintRuling = "---\nid: x\nnoun: X\nstatus: ruled\nowner: split\ncells:\n  web: \"n/a: none\"\n  ios: i\nassertions:\n  - {kind: ui-test, ref: T.testX, platform: ios}\n---\nBody.\n"

func lintFS() project.MemFS {
	return project.MemFS{
		"gantry.yaml":              []byte(lintConfig),
		"docs/design/rulings/x.md": []byte(lintRuling),
		"ios/T.swift":              []byte("class T { func testX() {} }\n"),
		"core/lib.rs":              []byte("#[test]\nfn t() {}\n"),
	}
}

// refreshGenerated writes the generated pages of fsys into it, so that a
// test about another rule does not see generated-stale.
func refreshGenerated(fsys project.MemFS) {
	if p, _, err := project.Load(fsys); err == nil && p != nil {
		for name, data := range generate.All(p) {
			fsys[name] = data
		}
	}
}

// lintRun runs lintProject over fsys and returns its status and both streams.
func lintRun(fsys project.MemFS, format string, strict bool) (int, string, string) {
	refreshGenerated(fsys)
	var out, errb bytes.Buffer
	code := lintProject(fsys, format, strict, nil, &out, &errb)
	return code, out.String(), errb.String()
}

func TestLintProject(t *testing.T) {
	code, out, errs := lintRun(lintFS(), "text", false)
	assert.Equal(t, ExitOK, code)
	assert.Empty(t, errs)
	assert.Contains(t, out, "schema ruling-cell-blank: examined 1, findings 0\n")
	assert.Contains(t, out, "evidence evidence-not-lfs: examined 0, findings 0\n", "no frames, so nothing to check")
	assert.True(t, strings.HasSuffix(out, "0 errors, 0 warnings, 0 infos\n"), out)

	blank := lintFS()
	blank["docs/design/rulings/x.md"] = []byte(strings.Replace(lintRuling, "  ios: i\n", "  ios: \"\"\n", 1))
	code, out, _ = lintRun(blank, "text", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "docs/design/rulings/x.md:8: error ruling-cell-blank: ")
	assert.Contains(t, out, "1 error, 0 warnings, 0 infos\n")

	code, out, _ = lintRun(blank, "json", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, `"version": 1`)
	assert.Contains(t, out, `"rule": "ruling-cell-blank"`)

	code, out, _ = lintRun(blank, "github", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "::error file=docs/design/rulings/x.md,line=8,title=ruling-cell-blank::")
	assert.Contains(t, out, "| Rung | Rule |")
}

func TestLintStrict(t *testing.T) {
	warn := lintFS()
	warn["gantry.yaml"] = []byte(lintConfig + "lint:\n  rules:\n    sibling-unreadable: warn\n")
	warn["starboard.yaml"] = []byte("content: [\n")
	code, out, _ := lintRun(warn, "text", false)
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "0 errors, 1 warning, 0 infos\n")
	code, _, _ = lintRun(warn, "text", true)
	assert.Equal(t, ExitFindings, code)
}

func TestLintBuildsSymbolIndex(t *testing.T) {
	gone := lintFS()
	delete(gone, "ios/T.swift")
	code, out, _ := lintRun(gone, "text", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "docs/design/rulings/x.md:10: error assertion-unresolved: ")
	assert.Contains(t, out, "info test-globs-empty: ios: no file matches")

	bad := lintFS()
	bad["gantry.yaml"] = []byte(strings.Replace(lintConfig, "ios/**/*.swift", "[x", 1))
	code, _, errs := lintRun(bad, "text", false)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, `test glob "[x" of ios`)
}

func TestLintProjectFailures(t *testing.T) {
	code, _, errs := lintRun(project.MemFS{}, "text", false)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "no gantry.yaml")

	code, out, _ := lintRun(project.MemFS{"gantry.yaml": []byte("version: [\n")}, "text", false)
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "gantry.yaml:1: error yaml-syntax")
	assert.Contains(t, out, "(skipped: gantry.yaml did not load)")
}

func TestLintCommand(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(lintConfig), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "docs", "design", "rulings"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docs", "design", "rulings", "x.md"), []byte(lintRuling), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "ios"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ios", "T.swift"), []byte("class T { func testX() {} }\n"), 0o600))

	code, out, _ := run("--dir", dir, "lint")
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, out, "generated-stale")
	code, out, _ = run("--dir", dir, "generate")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "docs/design/generated/ledger.md\n")
	code, out, _ = run("--dir", dir, "lint")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "0 errors")
	code, out, _ = run("--dir", dir, "lint", "--json")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, `"tally": [`)
	code, out, _ = run("--dir", dir, "lint", "--format", "github", "--strict")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "| Rung | Rule |")
	code, _, _ = run("--dir", dir, "lint", "--json", "--format", "json")
	assert.Equal(t, ExitOK, code)

	code, _, errs := run("--dir", dir, "lint", "--json", "--format", "text")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "--json and --format text disagree")
	code, _, errs = run("--dir", dir, "lint", "--format", "xml")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "--format must be text, json or github")
	code, _, errs = run("--dir", dir, "lint", "--base", "main")
	assert.Equal(t, ExitFindings, code, "not a git repository: the base is unavailable")
	assert.Contains(t, errs, "fetch-depth: 0")
	code, _, errs = run("--dir", dir, "lint", "extra")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "takes no arguments")
	code, _, _ = run("--dir", filepath.Join(dir, "missing"), "lint")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", filepath.Join(dir, "gantry.yaml"), "lint")
	assert.Equal(t, ExitUsage, code)
}

func TestRulesCommand(t *testing.T) {
	code, out, errs := run("rules")
	assert.Equal(t, ExitOK, code)
	assert.Empty(t, errs)
	assert.Regexp(t, `(?m)^RULE\s+RUNG\s+KIND\s+DEFAULT\s+SUMMARY$`, out)
	assert.Regexp(t, `(?m)^ruling-cell-blank\s+schema\s+correctness\s+error\s+\S`, out)
	assert.Regexp(t, `(?m)^sibling-unreadable\s+refs\s+quality\s+info\s+\S`, out)
	assert.Less(t, strings.Index(out, "ruling-cell-blank"), strings.Index(out, "sibling-unreadable"), "by rung")

	code, out, _ = run("rules", "--json")
	assert.Equal(t, ExitOK, code)
	var report struct {
		Version int
		Rules   []struct{ ID, Rung, Kind, Default, Summary, Docs, Skip string }
	}
	require.NoError(t, json.Unmarshal([]byte(out), &report))
	assert.Equal(t, 1, report.Version)
	require.NotEmpty(t, report.Rules)
	assert.Equal(t, "https://gantry.c65llc.com/rules/"+report.Rules[0].ID+"/", report.Rules[0].Docs)
	var skipped int
	for _, r := range report.Rules {
		if r.Skip != "" {
			skipped++
		}
	}
	assert.Equal(t, 3, skipped, "the three gate rules, which gantry sweep runs")

	code, _, _ = run("rules", "extra")
	assert.Equal(t, ExitUsage, code)
}
