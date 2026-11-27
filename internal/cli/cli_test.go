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
