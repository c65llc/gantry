// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

func TestWriteRulesJSON(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, WriteRulesJSON(&b))
	var got struct {
		Version int
		Rules   []ruleEntry
	}
	require.NoError(t, json.Unmarshal(b.Bytes(), &got))
	assert.Equal(t, 1, got.Version)
	rules := Listed()
	require.Len(t, got.Rules, len(Rules())+len(CLIFindings), "every rule and every CLI finding")
	for i, r := range rules {
		assert.Equal(t, r.ID, got.Rules[i].ID)
		assert.Equal(t, r.Kind(), got.Rules[i].Kind)
		assert.Equal(t, diag.DocsURL(r.ID), got.Rules[i].Docs)
		assert.Equal(t, r.CLI, got.Rules[i].CLI)
	}
	assert.NotContains(t, b.String(), `"cli": false`, "cli is left out for a rule lint runs")
	assert.Contains(t, b.String(), `"cli": true`)
	assert.Contains(t, b.String(), "\n  \"rules\": [", "indented as the CLI prints it")
}
