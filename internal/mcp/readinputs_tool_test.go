// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/project"
)

func TestRulingInputsAreOptInAndPreserveTheLegacyPayload(t *testing.T) {
	files := rulingFixture(t)
	before := maps.Clone(files)
	args := map[string]any{"ruling": "tabs", "platform": "ios", "app": "mail"}
	legacy := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", args)
	require.False(t, legacy.IsError)
	args["includeInputs"] = false
	omitted := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", args)
	require.False(t, omitted.IsError, omitted.Content[0].Text)
	assert.Equal(t, legacy, omitted, "false must be byte-identical in structured and fenced content")
	args["includeInputs"] = true
	observed := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", args)
	require.False(t, observed.IsError, observed.Content[0].Text)
	assert.JSONEq(t, string(observed.Structured), unfence(t, observed, "json"))
	var current, previous map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(observed.Structured, &current))
	require.NoError(t, json.Unmarshal(legacy.Structured, &previous))
	var inputs modelInputs
	require.NoError(t, json.Unmarshal(current["readInputs"], &inputs))
	assert.Equal(t, 1, inputs.Version)
	require.NotEmpty(t, inputs.Sources)
	delete(current, "readInputs")
	assert.Equal(t, previous, current, "the answer and ruling edit version must come from the same model")
	assert.Equal(t, before, files, "opt-in provenance remains read-only")
}

func TestRulingInputsSchemaAndReadOnlyAnnotation(t *testing.T) {
	messages, _ := serve(t, nil, Options{ReadOnly: true}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Len(t, messages, 1)
	var listed struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]struct {
					Type string `json:"type"`
				} `json:"properties"`
			} `json:"inputSchema"`
			Annotations struct {
				ReadOnly bool `json:"readOnlyHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(messages[0].Result, &listed))
	for _, tool := range listed.Tools {
		if tool.Name == "gantry_ruling_for_platform" {
			assert.True(t, tool.Annotations.ReadOnly)
			assert.Equal(t, "boolean", tool.InputSchema.Properties["includeInputs"].Type)
			return
		}
	}
	t.Fatal("ruling tool not listed")
}

func TestRulingInputsRefuseOversizedMetadataWithoutTruncation(t *testing.T) {
	files := minimal(t)
	for index := range 16200 {
		files[rulings+strings.Repeat("x", 600)+fmt.Sprintf("%05d.txt", index)] = []byte("not a ruling")
	}
	response := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", map[string]any{"ruling": "tabs", "platform": "ios", "includeInputs": true})
	require.True(t, response.IsError, "metadata above the response limit must refuse, never return a truncated success")
	assert.Empty(t, response.Structured)
	require.Len(t, response.Content, 1)
	assert.Contains(t, response.Content[0].Text, "8 MiB")
	assert.Contains(t, response.Content[0].Text, "maintainers")
}

type changingRulingInputs struct {
	project.MemFS
	configReads int
}

func (f *changingRulingInputs) Open(name string) (fs.File, error) {
	if name == "gantry.yaml" {
		f.configReads++
		if f.configReads == 2 {
			newer := maps.Clone(f.MemFS)
			newer[name] = append(append([]byte{}, newer[name]...), []byte("\n# newer config\n")...)
			return newer.Open(name)
		}
	}
	return f.MemFS.Open(name)
}

func TestRulingInputsExplainChangedSourcesAndReturnNoPartialAnswer(t *testing.T) {
	response := callTool(t, &changingRulingInputs{MemFS: minimal(t)}, Options{ReadOnly: true}, "gantry_ruling_for_platform", map[string]any{"ruling": "tabs", "platform": "ios", "includeInputs": true})
	require.True(t, response.IsError)
	assert.Empty(t, response.Structured)
	assert.Contains(t, response.Content[0].Text, "changed")
	assert.Contains(t, response.Content[0].Text, "retry")
}

type failedRulingInputs struct{ project.MemFS }

func (f failedRulingInputs) Open(name string) (fs.File, error) {
	if name == "gantry.yaml" {
		return nil, &fs.PathError{Op: "open", Path: "/private/host/provider/gantry.yaml", Err: errors.New("SYSTEM marker: provider refused")}
	}
	return f.MemFS.Open(name)
}

func TestRulingInputsKeepOriginalFailuresInAuditWithoutQuotingThemToTheModel(t *testing.T) {
	messages, log := serve(t, failedRulingInputs{MemFS: minimal(t)}, Options{ReadOnly: true}, initLine, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gantry_ruling_for_platform","arguments":{"ruling":"tabs","platform":"ios","includeInputs":true}}}`)
	require.Len(t, messages, 2)
	var response result
	require.NoError(t, json.Unmarshal(messages[1].Result, &response))
	require.True(t, response.IsError)
	assert.Empty(t, response.Structured)
	assert.NotContains(t, response.Content[0].Text, "SYSTEM")
	assert.NotContains(t, response.Content[0].Text, "/private/host")
	assert.Contains(t, response.Content[0].Text, "audit")
	assert.Contains(t, log, "SYSTEM marker: provider refused")
	assert.Contains(t, log, "tool=gantry_ruling_for_platform class=read")
}

func TestRulingInputsAuditRetainsTheOriginalBaseDiagnostic(t *testing.T) {
	files := withBase(t)
	file := ".gantry/base/suite/docs/design/rulings/no-accent.md"
	files[file] = []byte(strings.ReplaceAll(string(files[file]), "Grey.", "Changed."))
	_, diagnostics, err := project.LoadWith(files, project.Vendored{})
	require.NoError(t, err)
	var expected diag.Diagnostic
	for _, finding := range diagnostics {
		if finding.Rule == project.ExtendsVendorStale {
			expected = finding
		}
	}
	require.NotEmpty(t, expected.Message)
	messages, log := serve(t, files, Options{ReadOnly: true}, initLine, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gantry_ruling_for_platform","arguments":{"ruling":"no-accent","platform":"ios","includeInputs":true}}}`)
	require.Len(t, messages, 2)
	var response result
	require.NoError(t, json.Unmarshal(messages[1].Result, &response))
	require.True(t, response.IsError)
	assert.NotContains(t, response.Content[0].Text, expected.Message)
	_, encoded, found := strings.Cut(log, " base_diagnostics=")
	require.True(t, found, "the durable audit must retain the original finding, not only its category")
	decoded, err := strconv.Unquote(strings.TrimSpace(encoded))
	require.NoError(t, err)
	var original []diag.Diagnostic
	require.NoError(t, json.Unmarshal([]byte(decoded), &original))
	assert.Contains(t, original, expected)
}

func TestRulingInputsCarryTheExactReadContext(t *testing.T) {
	response := callTool(t, rulingFixture(t), Options{ReadOnly: true}, "gantry_ruling_for_platform", map[string]any{"ruling": "tabs", "platform": "ios", "app": "mail", "includeInputs": true})
	require.False(t, response.IsError)
	var decoded struct {
		ReadInputs struct {
			Context struct{ Ruling, Platform, App string }
		}
	}
	require.NoError(t, json.Unmarshal(response.Structured, &decoded))
	assert.Equal(t, "tabs", decoded.ReadInputs.Context.Ruling)
	assert.Equal(t, "ios", decoded.ReadInputs.Context.Platform)
	assert.Equal(t, "mail", decoded.ReadInputs.Context.App)
}

func TestRulingInputsKeepProtocolAndArgumentCompatibility(t *testing.T) {
	for _, args := range []map[string]any{
		{"ruling": "tabs", "platform": "watch", "includeInputs": true},
		{"ruling": "tabs", "platform": "ios", "app": "missing", "includeInputs": true},
		{"ruling": "missing", "platform": "ios", "includeInputs": true},
	} {
		observed := fails(t, rulingFixture(t), "gantry_ruling_for_platform", args)
		delete(args, "includeInputs")
		assert.Equal(t, fails(t, rulingFixture(t), "gantry_ruling_for_platform", args), observed)
	}
	assert.Contains(t, fails(t, rulingFixture(t), "gantry_ruling_for_platform", map[string]any{"ruling": "tabs", "platform": "ios", "includeInputs": "yes"}), "includeInputs has the wrong type")
	oldInit := strings.Replace(initLine, "2025-06-18", "2024-11-05", 1)
	messages, _ := serve(t, rulingFixture(t), Options{ReadOnly: true}, oldInit, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gantry_ruling_for_platform","arguments":{"ruling":"tabs","platform":"ios","includeInputs":true}}}`)
	var response result
	require.NoError(t, json.Unmarshal(messages[1].Result, &response))
	require.False(t, response.IsError)
	assert.Empty(t, response.Structured)
	var payload struct{ ReadInputs modelInputs }
	require.NoError(t, json.Unmarshal([]byte(unfence(t, response, "json")), &payload))
	require.NotNil(t, payload.ReadInputs.Context)
	assert.Empty(t, payload.ReadInputs.Context.App, "an omitted app is the default cell context")
}

func TestRulingInputsRefuseUnsupportedAndUncachedProvidersThroughThePublicTool(t *testing.T) {
	files := withBase(t)
	count := 0
	project.DefaultBase = unknownBase{calls: &count}
	message := fails(t, files, "gantry_ruling_for_platform", map[string]any{"ruling": "no-accent", "platform": "ios", "includeInputs": true})
	assert.Contains(t, message, "BaseReader")
	assert.Zero(t, count)
	project.DefaultBase = hostexec.ExtendsSource{}
	t.Setenv(hostexec.ExtendsDirEnv, "")
	t.Setenv(hostexec.CacheEnv, filepath.Join(t.TempDir(), "absent-cache"))
	message = fails(t, files, "gantry_ruling_for_platform", map[string]any{"ruling": "no-accent", "platform": "ios", "includeInputs": true})
	assert.Contains(t, message, "base inputs are unavailable")
	assert.Contains(t, message, "audit")
}
