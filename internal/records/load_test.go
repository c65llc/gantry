// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// The schema stops these shapes before a decoder sees them, so they are
// checked here directly: a decoder that is handed one must say so.
func TestDecodersRejectWrongShapes(t *testing.T) {
	var r Replaces
	assert.Error(t, yaml.Unmarshal([]byte("{ruling: [a]}"), &r))
	var c Cell
	assert.Error(t, yaml.Unmarshal([]byte("{default: [a]}"), &c))
	var a appList
	assert.Error(t, yaml.Unmarshal([]byte("{a: b}"), &a))
	var o Owe
	assert.Error(t, yaml.Unmarshal([]byte("[1]"), &o))
	assert.ErrorContains(t, yaml.Unmarshal([]byte("{kind: nap, ref: x}"), &o), `unknown owe kind "nap"`)
	assert.Error(t, yaml.Unmarshal([]byte("{kind: assertion, ref: x}"), &o))
}

func TestReplacesScalarOtherThanNone(t *testing.T) {
	var r Replaces
	require.NoError(t, yaml.Unmarshal([]byte("some"), &r))
	assert.Equal(t, Replaces{}, r)
}

func TestDecodeReportsAFailureAfterTheSchemaPassed(t *testing.T) {
	var n yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("a: [1]\n"), &n))
	v, ds := decode[int](".md", &document{root: n.Content[0]})
	assert.Nil(t, v)
	require.Len(t, ds, 1)
	assert.Equal(t, "schema-invalid", ds[0].Rule)
	assert.Equal(t, 1, ds[0].Line)
}
