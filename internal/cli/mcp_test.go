// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkillsMCP(t *testing.T) {
	code, out, errOut := run("skills", "mcp", "claude-code", "--read-only")
	assert.Equal(t, 0, code, errOut)
	var cfg map[string]map[string]struct {
		Command string
		Args    []string
	}
	require.NoError(t, json.Unmarshal([]byte(out), &cfg), out)
	assert.Equal(t, "gantry", cfg["mcpServers"]["gantry"].Command)
	assert.Equal(t, []string{"mcp", "--read-only"}, cfg["mcpServers"]["gantry"].Args)
	assert.Contains(t, errOut, ".mcp.json")
	assert.Contains(t, errOut, "must use --read-only")

	code, out, errOut = run("skills", "mcp", "aider")
	assert.Equal(t, 2, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "aider has no MCP client")

	for _, args := range [][]string{{"skills", "mcp"}, {"skills", "mcp", "a", "b"}} {
		code, _, errOut = run(args...)
		assert.Equal(t, 2, code)
		assert.Contains(t, errOut, "skills mcp takes one argument")
	}
}

func TestMCP(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"gantry.yaml": "version: 1\n", "docs/design/rulings/.keep": ""})
	session := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gantry_rules"}}`,
	}, "\n")
	code, out, errOut := runIn(session, "--dir", filepath.Join(dir, "docs"), "mcp", "--read-only")
	assert.Equal(t, 0, code, errOut)
	assert.Regexp(t, `^gantry mcp: serving .+ \(read-only\)\n`, errOut)
	assert.Contains(t, errOut, "tool=gantry_rules class=read")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], `"serverInfo":{"name":"gantry"`)
	assert.Contains(t, lines[1], `"structuredContent":{"version":1,"rules":[`)

	code, _, errOut = runIn("", "--dir", dir, "mcp")
	assert.Equal(t, 0, code)
	assert.NotContains(t, errOut, "read-only")

	code, _, errOut = runIn("", "--dir", t.TempDir(), "mcp")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "gantry.yaml")

	code, _, _ = runIn("", "--dir", dir, "mcp", "extra")
	assert.Equal(t, 2, code)
}
