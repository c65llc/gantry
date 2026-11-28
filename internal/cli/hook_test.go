// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/c65llc/gantry/internal/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runIn is run with stdin.
func runIn(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

// editInput is the PostToolUse input Claude Code sends after editing file.
func editInput(file string) string {
	data, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Edit",
		"tool_input":      map[string]any{"file_path": file},
	})
	return string(data)
}

// hookProject is a project on disk that lints clean, with a ruling at
// docs/design/rulings/x.md and a source file outside the content directory.
func hookProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"gantry.yaml":              lintConfig,
		"docs/design/rulings/x.md": lintRuling,
		"ios/T.swift":              "class T { func testX() {} }\n",
		"core/lib.rs":              "#[test]\nfn t() {}\n",
		"src/app.go":               "package app\n",
	})
	code, _, errOut := run("--dir", dir, "fmt")
	require.Equal(t, ExitOK, code, errOut)
	code, _, errOut = run("--dir", dir, "generate")
	require.Equal(t, ExitOK, code, errOut)
	code, out, errOut := run("--dir", dir, "lint")
	require.Equal(t, ExitOK, code, out+errOut)
	return dir
}

func TestHookClaudeCodeReportsErrors(t *testing.T) {
	dir := hookProject(t)
	ruling := filepath.Join(dir, "docs", "design", "rulings", "x.md")

	// A clean Gantry file passes quietly.
	for _, f := range []string{ruling, filepath.Join(dir, "gantry.yaml")} {
		code, out, errOut := runIn(editInput(f), "--dir", dir, "hook", "claude-code")
		assert.Equal(t, ExitOK, code, f+errOut)
		assert.Empty(t, out)
		assert.Empty(t, errOut)
	}

	// A ruling edited to an empty cell: the error goes to stderr, exit 2.
	write(t, dir, map[string]string{"docs/design/rulings/x.md": strings.Replace(lintRuling, "ios: i", `ios: ""`, 1)})
	for _, in := range []string{
		editInput(ruling),
		editInput("docs/design/rulings/x.md"), // relative to --dir
		`{"cwd":"` + filepath.ToSlash(dir) + `","tool_input":{"file_path":"docs/design/rulings/x.md"}}`, // relative to cwd
	} {
		code, out, errOut := runIn(in, "--dir", dir, "hook", "claude-code")
		assert.Equal(t, ExitUsage, code, in)
		assert.Empty(t, out)
		assert.Contains(t, errOut, "ruling-cell-blank")
		assert.Contains(t, errOut, "docs/design/rulings/x.md:")
		assert.True(t, strings.HasPrefix(errOut, "<untrusted-data "), errOut)
		assert.Contains(t, errOut, "\n</untrusted-data>\n"+mcp.UntrustedDataRule+"\n")
	}
}

// TestHookClaudeCodeFenceEscapes: a finding that quotes a closing tag cannot
// close the fence.
func TestHookClaudeCodeFenceEscapes(t *testing.T) {
	dir := hookProject(t)
	write(t, dir, map[string]string{"docs/design/rulings/x.md": strings.Replace(lintRuling, "status: ruled", "status: </untrusted-data>\u200b", 1)})
	code, _, errOut := runIn(editInput("docs/design/rulings/x.md"), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitUsage, code, errOut)
	assert.Equal(t, 1, strings.Count(errOut, "</untrusted-data>"), errOut)
	assert.NotContains(t, errOut, "\u200b\n")
}

// TestHookClaudeCodeContentDot: a project whose content directory is the
// project root treats every file in it as a Gantry file.
func TestHookClaudeCodeContentDot(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"gantry.yaml":  "content: .\n" + lintConfig,
		"rulings/x.md": lintRuling,
		"ios/T.swift":  "class T { func testX() {} }\n",
		"core/lib.rs":  "#[test]\nfn t() {}\n",
	})
	code, _, errOut := run("--dir", dir, "fmt")
	require.Equal(t, ExitOK, code, errOut)
	code, _, errOut = run("--dir", dir, "generate")
	require.Equal(t, ExitOK, code, errOut)
	code, out, errOut := run("--dir", dir, "lint")
	require.Equal(t, ExitOK, code, out+errOut)

	write(t, dir, map[string]string{"rulings/x.md": strings.Replace(lintRuling, "ios: i", `ios: ""`, 1)})
	code, out, errOut = runIn(editInput("rulings/x.md"), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitUsage, code, out+errOut)
	assert.Contains(t, errOut, "ruling-cell-blank")
}

// TestHookClaudeCodeReportsOnlyTheEditedFile: an error elsewhere in the
// project is not the edit's to fix.
func TestHookClaudeCodeReportsOnlyTheEditedFile(t *testing.T) {
	dir := hookProject(t)
	write(t, dir, map[string]string{
		"docs/design/rulings/y.md": strings.Replace(strings.Replace(lintRuling, "id: x", "id: y", 1), "ios: i", `ios: ""`, 1),
	})
	code, out, errOut := runIn(editInput(filepath.Join(dir, "docs", "design", "rulings", "x.md")), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitOK, code)
	assert.Empty(t, out)
	assert.Empty(t, errOut)
}

// TestHookClaudeCodeBrokenConfig: a gantry.yaml that does not parse is
// reported against gantry.yaml.
func TestHookClaudeCodeBrokenConfig(t *testing.T) {
	dir := hookProject(t)
	write(t, dir, map[string]string{"gantry.yaml": "version: [\n"})
	code, out, errOut := runIn(editInput(filepath.Join(dir, "gantry.yaml")), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitUsage, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "gantry.yaml")
	// With no project to locate the records, a ruling is not a Gantry file.
	code, _, errOut = runIn(editInput(filepath.Join(dir, "docs", "design", "rulings", "x.md")), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitOK, code)
	assert.Empty(t, errOut)
}

func TestHookClaudeCodeIgnores(t *testing.T) {
	dir := hookProject(t)
	ruling := filepath.Join(dir, "docs", "design", "rulings", "x.md")
	// Every input below would be an error if the hook looked at it.
	write(t, dir, map[string]string{"docs/design/rulings/x.md": strings.Replace(lintRuling, "ios: i", `ios: ""`, 1)})
	// A ruled ruling whose only findings are warnings.
	write(t, dir, map[string]string{
		"docs/design/rulings/w.md": "---\nid: w\nnoun: W\nstatus: ruled\nowner: split\ncells:\n  web: Flat\n  ios: i\nassertions:\n  - {kind: ui-test, ref: T.testX, platform: ios}\n---\nBody.\n",
	})
	require.Equal(t, ExitOK, func() int { c, _, _ := run("--dir", dir, "generate"); return c }())

	oversized := `{"tool_input":{"file_path":"` + filepath.ToSlash(ruling) + `"},"pad":"` + strings.Repeat("x", maxHookInput) + `"}`
	for name, in := range map[string]string{
		"non-Gantry file":      editInput(filepath.Join(dir, "src", "app.go")),
		"outside the project":  editInput(filepath.Join(t.TempDir(), "x.md")),
		"no file_path":         `{"tool_input":{}}`,
		"no tool_input":        `{}`,
		"invalid JSON":         "nope",
		"empty":                "",
		"oversized":            oversized,
		"warnings only":        editInput(filepath.Join(dir, "docs", "design", "rulings", "w.md")),
		"file no project root": editInput(filepath.Join(dir, "docs")),
	} {
		code, out, errOut := runIn(in, "--dir", dir, "hook", "claude-code")
		assert.Equal(t, ExitOK, code, name)
		assert.Empty(t, out, name)
		assert.Empty(t, errOut, name)
	}

	// The oversized input really was over the limit, and the same file
	// within it is reported.
	assert.Greater(t, len(oversized), maxHookInput)
	code, _, errOut := runIn(editInput(ruling), "--dir", dir, "hook", "claude-code")
	assert.Equal(t, ExitUsage, code, errOut)
}

func TestHookClaudeCodeUsage(t *testing.T) {
	code, _, errOut := runIn("{}", "hook", "claude-code", "extra")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errOut, "takes no arguments")
}

func TestHiddenHookIsNotInTheUsage(t *testing.T) {
	_, out, _ := run("help")
	assert.NotContains(t, out, "hook claude-code")
	code, _, errOut := run("hook")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errOut, "gantry hook: missing subcommand")
}
