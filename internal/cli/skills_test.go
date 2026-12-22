// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/skills"
	skillsfs "github.com/c65llc/gantry/skills"
)

// write puts each file, by slash path, under dir.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
}

// read returns the file at the slash path name under dir.
func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(dir), name)
	require.NoError(t, err)
	return string(data)
}

func TestSkillsList(t *testing.T) {
	code, out, errOut := run("skills", "list")
	assert.Equal(t, 0, code)
	assert.Empty(t, errOut)
	for _, s := range skillsfs.All() {
		assert.Contains(t, out, s.Name+"  ")
		assert.Contains(t, out, s.Description)
	}
	code, _, errOut = run("skills", "list", "x")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "skills list takes no arguments")
	assert.Contains(t, errOut, "usage: gantry [--dir D] skills list\n")
}

func TestSkillsGroupUsage(t *testing.T) {
	code, out, errOut := run("skills")
	assert.Equal(t, 2, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "gantry skills: missing subcommand; use install, list, hooks or mcp")
	assert.Contains(t, errOut, "usage: gantry [--dir D] skills <subcommand>")

	code, _, errOut = run("skills", "remove")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry skills: unknown subcommand remove; use install, list, hooks or mcp")

	for _, h := range []string{"--help", "-h", "help"} {
		code, out, errOut = run("skills", h)
		assert.Equal(t, 0, code, h)
		assert.Empty(t, errOut)
		assert.Contains(t, out, "usage: gantry [--dir D] skills <subcommand>\n")
		assert.Contains(t, out, "  install [--agent A]... [--dry-run]")
		assert.Contains(t, out, "  hooks <agent|pre-commit>")
	}

	code, out, _ = run("skills", "install", "--help")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "usage: gantry [--dir D] skills install [--agent A]... [--dry-run]\n")
	assert.Contains(t, out, "--dry-run")

	code, _, errOut = run("skills", "install", "--bogus")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry skills install: flag provided but not defined: -bogus")
}

func TestSkillsHooks(t *testing.T) {
	code, out, errOut := run("skills", "hooks", "claude-code")
	assert.Equal(t, 0, code)
	assert.True(t, json.Valid([]byte(out)), out)
	assert.Contains(t, errOut, ".claude/settings.json")

	code, out, _ = run("skills", "hooks", "pre-commit")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "gantry fmt --check && gantry lint")

	code, out, errOut = run("skills", "hooks", "emacs")
	assert.Equal(t, 2, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "unknown hook target emacs")

	for _, args := range [][]string{{"skills", "hooks"}, {"skills", "hooks", "a", "b"}} {
		code, _, errOut = run(args...)
		assert.Equal(t, 2, code)
		assert.Contains(t, errOut, "skills hooks takes one argument")
	}
}

func TestSkillsInstall(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"gantry.yaml": "version: 1\n", "AGENTS.md": "# Mine\n", "sub/x.txt": "x"})
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".claude"), 0o750))

	code, out, errOut := run("--dir", filepath.Join(dir, "sub"), "skills", "install", "--dry-run")
	assert.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "agents: claude-code, codex (detected)\n")
	assert.Contains(t, out, "would write .claude/skills/gantry/SKILL.md\n")
	assert.Contains(t, out, "would write AGENTS.md\n")
	assert.Contains(t, out, "(dry run)")
	assert.NoFileExists(t, filepath.Join(dir, ".gantry", "skills.lock.json"))

	code, out, errOut = run("--dir", filepath.Join(dir, "sub"), "skills", "install")
	assert.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "wrote .claude/skills/gantry/SKILL.md\n")
	n := len(skillsfs.All()) // one file per skill for Claude Code, one section for Codex
	assert.Contains(t, out, fmt.Sprintf("%d written, 0 unchanged, 0 staged\n", n+1))
	assert.Empty(t, errOut)
	assert.FileExists(t, filepath.Join(dir, ".gantry", "skills.lock.json"))
	assert.True(t, strings.HasPrefix(read(t, dir, "AGENTS.md"), "# Mine\n\n"+skills.StartMarker))

	// Edited: staged, warned, exit 0.
	write(t, dir, map[string]string{".claude/skills/gantry/SKILL.md": "mine\n"})
	code, out, errOut = run("--dir", dir, "skills", "install", "--agent", "claude-code")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "staged .claude/skills/gantry/SKILL.md as .gantry/pending/.claude/skills/gantry/SKILL.md\n")
	assert.Contains(t, out, fmt.Sprintf("0 written, %d unchanged, 1 staged\n", n-1))
	assert.Contains(t, errOut, "warning: 1 file was edited or not installed by Gantry")
	assert.Equal(t, "mine\n", read(t, dir, ".claude/skills/gantry/SKILL.md"))

	code, out, _ = run("--dir", dir, "skills", "install", "--agent", "claude-code", "--dry-run")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "would stage .claude/skills/gantry/SKILL.md as ")

	write(t, dir, map[string]string{".cursor/commands/gantry.md": "mine too\n"})
	_, _, errOut = run("--dir", dir, "skills", "install", "--agent", "claude-code", "--agent", "cursor")
	assert.Contains(t, errOut, "warning: 2 files were edited or not installed by Gantry")
}

func TestSkillsInstallErrors(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"gantry.yaml": "version: 1\n"})

	code, _, errOut := run("--dir", dir, "skills", "install")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry: nothing installed: no agent detected in this project; pass --agent with one or more of claude-code, ")

	code, _, errOut = run("--dir", dir, "skills", "install", "--agent", "vim")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry skills install: unknown agent vim")

	code, _, errOut = run("--dir", dir, "skills", "install", "extra")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "skills install takes no arguments")

	code, _, errOut = run("--dir", t.TempDir(), "skills", "install", "--agent", "codex")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "no gantry.yaml found")

	code, _, errOut = run("--dir", filepath.Join(dir, "missing"), "skills", "install", "--agent", "codex")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry: ")

	write(t, dir, map[string]string{"AGENTS.md": skills.EndMarker + "\n"})
	code, _, errOut = run("--dir", dir, "skills", "install", "--agent", "codex")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "AGENTS.md:1: ")
}

func TestSkillsInstallReportsDroppedSkills(t *testing.T) {
	dir := t.TempDir()
	sum := func(s string) string {
		h := sha256.Sum256([]byte(s))
		return hex.EncodeToString(h[:])
	}
	write(t, dir, map[string]string{
		"gantry.yaml":                        "version: 1\n",
		".claude/skills/old/SKILL.md":        "old\n",
		".claude/skills/old-edited/SKILL.md": "edited\n",
		skills.LockFile: `{"version":1,"files":{".claude/skills/old/SKILL.md":"` + sum("old\n") +
			`",".claude/skills/old-edited/SKILL.md":"` + sum("before\n") + `"}}`,
	})

	code, out, errOut := run("--dir", dir, "skills", "install", "--agent", "claude-code", "--dry-run")
	assert.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "would remove .claude/skills/old/SKILL.md (no longer shipped)\n")
	assert.Contains(t, out, "no longer shipped: .claude/skills/old-edited/SKILL.md (edited; delete it yourself)\n")
	assert.Contains(t, out, fmt.Sprintf("%d written, 0 unchanged, 0 staged, 1 removed (dry run)\n", len(skillsfs.All())))
	assert.FileExists(t, filepath.Join(dir, ".claude", "skills", "old", "SKILL.md"))

	code, out, _ = run("--dir", dir, "skills", "install", "--agent", "claude-code")
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "removed .claude/skills/old/SKILL.md (no longer shipped)\n")
	assert.Contains(t, out, "no longer shipped: .claude/skills/old-edited/SKILL.md (edited; delete it yourself)\n")
	assert.NoFileExists(t, filepath.Join(dir, ".claude", "skills", "old", "SKILL.md"))
	assert.FileExists(t, filepath.Join(dir, ".claude", "skills", "old-edited", "SKILL.md"))
}
