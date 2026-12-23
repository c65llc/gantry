// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package osfs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsTerminalShouldRefuseFilesAndBuffers(t *testing.T) {
	assert.False(t, IsTerminal(&bytes.Buffer{}))
	f, err := os.Create(filepath.Join(t.TempDir(), "out")) //nolint:gosec // a test's own file
	require.NoError(t, err)
	assert.False(t, IsTerminal(f))
	require.NoError(t, f.Close())
	assert.False(t, IsTerminal(f))
}
