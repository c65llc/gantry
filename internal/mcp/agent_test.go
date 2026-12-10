// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memFiles is examples/minimal as the page holds it.
func memFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, data := range minimal(t) {
		out[name] = string(data)
	}
	return out
}

func agentCall(t *testing.T, files map[string]string, name string, args any) AgentResult {
	t.Helper()
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	r, err := AgentCall(files, name, raw)
	require.NoError(t, err)
	return r
}

func TestAgentToolsMatchTheServerLessEvidenceAdd(t *testing.T) {
	c := AgentTools()
	assert.Equal(t, UntrustedDataRule, c.FenceRule)
	assert.Contains(t, c.Instructions, "proposals")
	_, err := AgentCall(nil, "gantry_lint", nil)
	require.NoError(t, err)
	var names []string
	for _, tl := range c.Tools {
		names = append(names, tl.Name)
		assert.NotEmpty(t, tl.InputSchema)
	}
	assert.NotContains(t, names, "gantry_evidence_add")
	assert.Contains(t, names, "gantry_ruling_new")
	assert.Len(t, names, len(tools)-1)
	i := slices.IndexFunc(c.Tools, func(tl AgentTool) bool { return tl.Name == "gantry_defect_new" })
	assert.True(t, c.Tools[i].Writes)
}

func TestAgentCallReadsAndChangesNothing(t *testing.T) {
	files := memFiles(t)
	r := agentCall(t, files, "gantry_show", map[string]any{"ref": "safe-area"})
	assert.False(t, r.IsError, "%v", r.Content)
	assert.Empty(t, r.Changes)
	require.NotEmpty(t, r.Content)
	assert.True(t, strings.HasPrefix(r.Content[0].Text, "<untrusted-data"), "project text is fenced")
}

func TestAgentCallReturnsWritesAsChangesWithoutTouchingTheFiles(t *testing.T) {
	files := memFiles(t)
	was := maps.Clone(files)
	r := agentCall(t, files, "gantry_defect_new", map[string]any{"title": "The bar clips", "rulings": []string{"safe-area"}})
	assert.False(t, r.IsError, "%v", r.Content)
	require.Contains(t, r.Changes, newDefectFile)
	assert.Contains(t, *r.Changes[newDefectFile], "title: The bar clips")
	assert.Equal(t, was, files, "the caller's files are left as they were")
	require.Len(t, r.Ops, 1)
	assert.Equal(t, "new-defect", r.Ops[0].Op)
	assert.Equal(t, "The bar clips", r.Ops[0].Title)

	r = agentCall(t, files, "gantry_ruling_new", map[string]any{"id": "tab-bar", "noun": "Tab bar"})
	assert.False(t, r.IsError, "%v", r.Content)
	assert.Len(t, r.Changes, 1)
	assert.Equal(t, []string{"new-ruling"}, []string{r.Ops[0].Op})

	r = agentCall(t, files, "gantry_ruling_new", map[string]any{"id": "tab-bar", "noun": "Tab bar", "preview": true})
	assert.Empty(t, r.Changes)
	assert.Empty(t, r.Ops, "a preview makes no edit to replay")
	// The call is audit-logged as the MCP server logs one.
	assert.Regexp(t, `tool=gantry_\w+ class=write`, r.Audit)
	assert.Contains(t, r.Audit, "outcome=ok")
}

func TestAgentCallReportsToolErrorsAsResults(t *testing.T) {
	files := memFiles(t)
	r := agentCall(t, files, "gantry_show", map[string]any{"ref": "no-such-record"})
	assert.True(t, r.IsError)
	assert.Empty(t, r.Changes)
	r = agentCall(t, files, "gantry_defect_new", map[string]any{"bogus": 1})
	assert.True(t, r.IsError)
}

func TestAgentCallRefusesUnknownAndLeftOutTools(t *testing.T) {
	_, err := AgentCall(nil, "gantry_nope", nil)
	require.Error(t, err)
	_, err = AgentCall(nil, "gantry_evidence_add", nil)
	require.Error(t, err)
}
