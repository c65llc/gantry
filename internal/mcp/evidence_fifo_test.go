// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build !windows

package mcp

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvidenceAddRefusesFIFO(t *testing.T) {
	dir, root := diskProject(t)
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe.png"), 0o600))
	assert.Equal(t, "the path is not a regular file; give a file, not a directory, pipe or device",
		refused(t, root, writeOpts, "gantry_evidence_add", addArgs("pipe.png")))
}
