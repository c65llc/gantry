// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package schema

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintConfig(t *testing.T) {
	data, err := Print("config")
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(data, &doc))
	assert.Equal(t, "https://json-schema.org/draft/2020-12/schema", doc["$schema"])
	assert.Equal(t, configURL, doc["$id"])
	assert.Equal(t, byte('\n'), data[len(data)-1])
	assert.NotContains(t, string(data), "\r")

	// Print returns a copy: changing it does not change the next call.
	data[0] = 'X'
	again, err := Print("config")
	require.NoError(t, err)
	assert.Equal(t, byte('{'), again[0])
}

func TestPrintUnknown(t *testing.T) {
	_, err := Print("ruling")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown schema "ruling"`)
	assert.Contains(t, err.Error(), "config")
}

func TestConfigCompiles(t *testing.T) {
	assert.NotNil(t, Config())
	assert.Same(t, Config(), Config())
	assert.NoError(t, Config().Validate(map[string]any{
		"version":   float64(1),
		"platforms": map[string]any{"web": map[string]any{}},
	}))
}

func TestCompileErrors(t *testing.T) {
	_, err := compile("https://example.test/x.json", []byte("{nope"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not JSON")

	_, err = compile("::bad url::", []byte("{}"))
	require.Error(t, err)

	_, err = compile("https://example.test/x.json", []byte(`{"type": 12}`))
	require.Error(t, err)
}

func TestMustPanicsOnError(t *testing.T) {
	assert.Equal(t, 3, must(3, nil))
	assert.Panics(t, func() { must(0, assert.AnError) })
}
