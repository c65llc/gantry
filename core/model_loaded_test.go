// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // consumer API tests match the existing core tests
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
)

type refusedModelFS struct{ reads *int }

func (f refusedModelFS) Open(string) (fs.File, error) { *f.reads++; return nil, fs.ErrPermission }

func TestModelLoadedProjectsTheSameRecordsWithoutFilesystemReads(t *testing.T) {
	files := vendored()
	memory := project.MemFS{}
	for name, data := range files {
		memory[name] = []byte(data)
	}
	loaded, findings, err := project.LoadWith(memory, project.Vendored{})
	require.NoError(t, err)
	expected, err := Model(files)
	require.NoError(t, err)
	reads := 0
	loaded.FS = refusedModelFS{reads: &reads}
	actual := ModelLoaded(loaded, findings, Files{})
	assert.Equal(t, expected, actual)
	assert.Zero(t, reads, "projection consumes the loaded value and captured evidence heads, not a filesystem handle")
}

func TestModelLoadedUsesCapturedEvidenceHeadsAndOriginalFindings(t *testing.T) {
	files := referenceSlice(t)
	sha := strings.Repeat("ab", 32)
	files["docs/design/evidence/manifest.yaml"] = "frames:\n  - {id: f1, sha256: " + sha + ", bytes: 3, mime: image/png, platform: ios}\n"
	memory := project.MemFS{}
	for name, data := range files {
		memory[name] = []byte(data)
	}
	loaded, findings, err := project.LoadWith(memory, project.Vendored{})
	require.NoError(t, err)
	require.Len(t, loaded.Manifest.Frames, 1)
	blob := evidence.BlobPath(loaded.Config.Content, loaded.Manifest.Frames[0])
	files[blob] = "PNG"
	expected, err := Model(files)
	require.NoError(t, err)
	reads := 0
	loaded.FS = refusedModelFS{reads: &reads}
	actual := ModelLoaded(loaded, findings, Files{blob: "PNG"})
	assert.Equal(t, expected, actual)
	assert.Zero(t, reads)
	require.Len(t, actual.Frames, 1)
	assert.Equal(t, string(evidence.Pulled), actual.Frames[0].State)
	empty := ModelLoaded(nil, []diag.Diagnostic{{Severity: diag.Error}, {Severity: diag.Warn}}, Files{})
	assert.Equal(t, 1, empty.LoadErrors)
	assert.NotNil(t, empty.Rulings)
}
