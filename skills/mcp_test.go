// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package skills_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/mcp"
	"github.com/c65llc/gantry/skills"
)

// The skills name the MCP server's tools, so they are held to the server:
// every tool a skill names exists; a skill that names a write tool tells the
// agent to preview first; and a skill that names any tool, all of which
// return fenced project content, teaches the untrusted-data rule in the
// server's own words. The reference page documents every tool.

// toolNames returns every distinct gantry_ name in text, in order.
func toolNames(text string) []string {
	var out []string
	for _, n := range toolWord.FindAllString(text, -1) {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// checkTools reports every gantry_ name in text that is not an MCP tool.
func checkTools(text string) []string {
	var problems []string
	for _, n := range toolNames(text) {
		if !slices.ContainsFunc(mcp.Tools(), func(t mcp.ToolSpec) bool { return t.Name == n }) {
			problems = append(problems, n)
		}
	}
	return problems
}

func TestSkillsNameRealTools(t *testing.T) {
	writes := map[string]bool{}
	for _, tl := range mcp.Tools() {
		writes[tl.Name] = tl.Write
	}
	named := 0
	for _, s := range skills.All() {
		t.Run(s.Name, func(t *testing.T) {
			names := toolNames(s.Body)
			assert.Empty(t, checkTools(s.Body), "%s names a tool the MCP server does not have", s.Name)
			assert.Empty(t, checkTools(s.Description), "%s's description names a tool the MCP server does not have", s.Name)
			if len(names) == 0 {
				return
			}
			named++
			if slices.ContainsFunc(names, func(n string) bool { return writes[n] }) {
				assert.Contains(t, s.Body, "`preview: true`", "%s names a write tool, so it must say to preview first", s.Name)
			}
			assert.Contains(t, s.Body, mcp.UntrustedDataRule, "%s names MCP tools, so it must teach the untrusted-data rule", s.Name)
		})
	}
	require.Positive(t, named, "the skills should name the MCP tools")
}

func TestToolNamePatternFindsNames(t *testing.T) {
	assert.Equal(t, []string{"gantry_lint", "gantry_ruling_amend"},
		toolNames("use `gantry_lint` and `gantry_ruling_amend` twice: gantry_lint, not `gantry lint` or gantry_"))
	assert.Equal(t, []string{"gantry_made_up"}, checkTools("`gantry_show` and `gantry_made_up`"))
}

// reference is docs/reference/mcp.md.
func reference(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "docs", "reference", "mcp.md"))
	require.NoError(t, err)
	return string(data)
}

// TestReferenceDocumentsEveryTool: each tool the server has is a "### `name`"
// section of the reference, and the reference documents no other.
func TestReferenceDocumentsEveryTool(t *testing.T) {
	doc := reference(t)
	var headed []string
	for _, m := range regexp.MustCompile("(?m)^### `(gantry_[a-z0-9_]+)`$").FindAllStringSubmatch(doc, -1) {
		headed = append(headed, m[1])
	}
	var want []string
	for _, tl := range mcp.Tools() {
		want = append(want, tl.Name)
		assert.Contains(t, headed, tl.Name, "docs/reference/mcp.md has no section for %s", tl.Name)
	}
	for _, n := range headed {
		assert.Contains(t, want, n, "docs/reference/mcp.md documents %s, which the server does not have", n)
	}
	assert.Len(t, want, 11)
}

// TestGuideNamesTheSkills: the guide's table lists every skill the release
// ships.
func TestGuideNamesTheSkills(t *testing.T) {
	guide := guide(t)
	for _, s := range skills.All() {
		assert.Contains(t, guide, "| `"+s.Name+"` |", s.Name)
	}
}

// specTable returns the skill table of the design's section 6.9 as name to
// "when an agent loads it" text.
func specTable(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "docs", "specs", "2026-11-27-gantry-design.md"))
	require.NoError(t, err)
	_, section, ok := strings.Cut(string(data), "### 6.9 ")
	require.True(t, ok, "the spec has no section 6.9")
	section, _, _ = strings.Cut(section, "### 6.10 ")
	out := map[string]string{}
	for _, m := range regexp.MustCompile("(?m)^\\| `(gantry[a-z-]*)` \\| (.+) \\|$").FindAllStringSubmatch(section, -1) {
		out[m[1]] = m[2]
	}
	return out
}

// TestSpecSkillsAreShipped: each of the six skills in the spec's section 6.9
// table is an embedded skill, and every one but the base skill carries the
// table's text, verbatim, in its description. The base skill's description
// leads with the same idea in its own words.
func TestSpecSkillsAreShipped(t *testing.T) {
	table := specTable(t)
	require.Len(t, table, 6, "the spec's table has six skills")
	byName := map[string]skills.Skill{}
	for _, s := range skills.All() {
		byName[s.Name] = s
	}
	for name, when := range table {
		s, ok := byName[name]
		require.True(t, ok, "%s is in the spec's table and is not an embedded skill", name)
		if name != "gantry" {
			assert.Contains(t, s.Description, when, name)
		}
	}
	assert.Len(t, byName, len(table), "a skill ships that the spec's table does not list")
}
