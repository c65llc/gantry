// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package frontmatter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/yamlschema"
)

func TestSplit(t *testing.T) {
	node, body, line, err := Split([]byte("---\nid: a\nlist:\n  - x\n---\nHello\n"))
	require.NoError(t, err)
	assert.Equal(t, "Hello\n", string(body))
	assert.Equal(t, 6, line)
	assert.Equal(t, []string{"id", "list"}, yamlschema.Keys(node))
	// Lines are the file's own, not the fragment's.
	assert.Equal(t, 2, yamlschema.Child(node, "id").Line)
	assert.Equal(t, 4, yamlschema.Child(yamlschema.Child(node, "list"), "0").Line)
}

func TestSplitBOMAndCRLF(t *testing.T) {
	node, body, line, err := Split([]byte("\xef\xbb\xbf---\r\nid: a\r\n---\r\nbody\r\nmore\r\n"))
	require.NoError(t, err)
	assert.Equal(t, "body\nmore\n", string(body))
	assert.Equal(t, 4, line)
	assert.Equal(t, "a", yamlschema.Child(node, "id").Value)
}

func TestSplitEmptyBodyAndEmptyFrontMatter(t *testing.T) {
	node, body, line, err := Split([]byte("---\n---\n"))
	require.NoError(t, err)
	assert.Empty(t, body)
	assert.Equal(t, 3, line)
	assert.Empty(t, yamlschema.Keys(node))

	_, body, _, err = Split([]byte("---\nid: a\n---"))
	require.NoError(t, err)
	assert.Empty(t, body)
}

func TestSplitFenceTolerance(t *testing.T) {
	_, _, _, err := Split([]byte("---  \nid: a\n---\t\nx\n"))
	require.NoError(t, err)
}

func TestSplitErrors(t *testing.T) {
	tests := []struct {
		name, src, rule, contains string
		line                      int
	}{
		{"empty", "", "frontmatter-invalid", "must start with ---", 1},
		{"no fence", "id: a\n", "frontmatter-invalid", "must start with ---", 1},
		{"unclosed", "---\nid: a\nbody\n", "frontmatter-invalid", "never closed", 1},
		{"syntax", "---\nid: [a\n---\nbody\n", "yaml-syntax", "", 2},
		{"not a mapping", "---\n- a\n---\n", "frontmatter-invalid", "must be a mapping", 2},
	}
	for _, tt := range tests {
		node, body, _, err := Split([]byte(tt.src))
		assert.Nil(t, node, tt.name)
		assert.Nil(t, body, tt.name)
		var fe *Error
		require.ErrorAs(t, err, &fe, tt.name)
		assert.Equal(t, tt.rule, fe.Rule, tt.name)
		assert.Equal(t, tt.line, fe.Line, tt.name)
		assert.Contains(t, err.Error(), tt.contains, tt.name)
	}
}
