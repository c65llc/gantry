// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/mcp"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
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

// callMCP runs one tools/call against fsys and fails unless it succeeds.
func callMCP(t *testing.T, fsys project.WriteFS, opts mcp.Options, tool string, args map[string]any) {
	t.Helper()
	params, err := json.Marshal(map[string]any{"name": tool, "arguments": args})
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, mcp.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+string(params)+`}`), &out, &bytes.Buffer{}, fsys, opts))
	assert.NotContains(t, out.String(), `"isError":true`, out.String())
}

// The MCP write tools write byte for byte what gantry new defect, amend,
// close and evidence add write for the same inputs.
func TestMCPWritesMatchTheCLI(t *testing.T) {
	old := now
	t.Cleanup(func() { now = old })
	now = func() time.Time { return time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC) }
	opts := mcp.Options{Now: now, Head: atHead(sha1, true)}
	var out, errb bytes.Buffer

	cli, srv := authorFS(), authorFS()
	const frameManifest = "frames:\n  - id: f\n    sha256: \"" + "0000000000000000000000000000000000000000000000000000000000000000\"\n    bytes: 1\n    mime: image/png\n"
	cli["docs/design/evidence/manifest.yaml"], srv["docs/design/evidence/manifest.yaml"] = []byte(frameManifest), []byte(frameManifest)
	require.Equal(t, ExitOK, newDefect(cli, scaffold.DefectOpts{
		Title: "Two", Class: "unseen", Severity: "polish", Rulings: []string{"x"}, Platforms: []string{"ios"}, Apps: []string{"a"}, Frames: []string{"f"},
	}, &out, &errb), errb.String())
	callMCP(t, srv, opts, "gantry_defect_new", map[string]any{
		"title": "Two", "class": "unseen", "severity": "polish", "rulings": []string{"x"}, "platforms": []string{"ios"}, "apps": []string{"a"}, "frames": []string{"f"},
	})
	assert.Equal(t, cli, srv, "new defect")
	assert.Contains(t, cli, "docs/design/defects/D-0002.md", "new defect wrote the defect")

	replaces, err := scaffold.ParseReplaces("none")
	require.NoError(t, err)
	as, err := scaffold.ParseAssertion("ui-test:ios:Suite.testIt")
	require.NoError(t, err)
	require.Equal(t, ExitOK, amendRuling(cli, "x", records.Amendment{
		Date: today(), Pass: "001", By: "design", Summary: "Narrower.", Change: "scope", Replaces: replaces, Assertions: []records.Assertion{as}, Evidence: []string{"f"},
	}, &out, &errb), errb.String())
	callMCP(t, srv, opts, "gantry_ruling_amend", map[string]any{
		"ruling": "x", "summary": "Narrower.", "replaces": "none", "change": "scope", "by": "design", "pass": "001", "assertions": []string{"ui-test:ios:Suite.testIt"}, "evidence": []string{"f"},
	})
	assert.Equal(t, cli, srv, "amend")
	assert.Contains(t, string(cli["docs/design/rulings/x.md"]), "evidence:", "amend wrote the evidence")

	o, err := scaffold.ParseOwe("amendment:x@2027-01-02")
	require.NoError(t, err)
	closeDefect(cli, "D-1", []records.Owe{o}, &out, &errb)
	callMCP(t, srv, opts, "gantry_defect_close", map[string]any{"defect": "D-1", "owes": []string{"amendment:x@2027-01-02"}})
	assert.Equal(t, cli, srv, "close")

	ev, evSrv := evidenceFS(t), evidenceFS(t)
	data := tinyPNG(t)
	evSrv["shots/Home Screen.png"] = data
	require.Equal(t, ExitOK, addEvidence(ev, atHead(sha1, true), []addInput{{"shots/Home Screen.png", data}}, nil,
		addOpts{platform: "ios", appearance: "dark", pass: "001", device: "d", app: "tasks", note: "n"}, &out, &errb), errb.String())
	callMCP(t, evSrv, opts, "gantry_evidence_add", map[string]any{
		"path": "shots/Home Screen.png", "platform": "ios", "appearance": "dark", "pass": "001", "device": "d", "app": "tasks", "note": "n",
	})
	delete(evSrv, "shots/Home Screen.png")
	assert.Equal(t, ev, evSrv, "evidence add")
	assert.Contains(t, ev, manifestPath, "evidence add wrote the manifest")
}
