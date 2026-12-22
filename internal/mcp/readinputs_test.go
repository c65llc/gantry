// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"bytes"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/readinputs"
)

func TestEvidenceHeadUsesObservedPrefixWithoutClaimingTheTail(t *testing.T) {
	files := fstest.MapFS{"blob": {Data: bytes.Repeat([]byte{'x'}, evidence.HeadSize+50)}}
	view := readinputs.New(files)
	data, err := readHead(view, "blob")
	require.NoError(t, err)
	assert.Len(t, data, evidence.HeadSize)
	files["blob"].Data[evidence.HeadSize] = 'y'
	snapshot, err := view.Seal()
	require.NoError(t, err)
	require.Len(t, snapshot.Observations, 1)
	assert.Equal(t, "prefix", snapshot.Observations[0].Kind)
	assert.Equal(t, int64(evidence.HeadSize), snapshot.Observations[0].Limit)
	files["blob"].Data[0] = 'z'
	_, err = view.Seal()
	require.ErrorContains(t, err, "changed")
}

type headCloseFailure struct {
	fs.File
	cause error
}

func (f headCloseFailure) Close() error { return errors.Join(f.File.Close(), f.cause) }

type headFailureFS struct {
	fs.FS
	cause error
}

func (f headFailureFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return headCloseFailure{File: file, cause: f.cause}, nil
}

func TestEvidenceHeadRetainsCloseFailure(t *testing.T) {
	cause := errors.New("evidence provider close failed")
	_, err := readHead(headFailureFS{FS: fstest.MapFS{"blob": {Data: []byte("head")}}, cause: cause}, "blob")
	require.ErrorIs(t, err, cause)
}

func TestObservedModelUsesTheSameActualLoaderAsLegacyCalls(t *testing.T) {
	files := minimal(t)
	legacy := &server{fsys: files}
	expectedProject, expectedModel, err := legacy.model()
	require.NoError(t, err)
	view := readinputs.New(files)
	loaded, model, err := modelFrom(view, project.Vendored{})
	require.NoError(t, err)
	assert.Equal(t, expectedProject.Sources, loaded.Sources)
	assert.Equal(t, expectedModel, model)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.NotEmpty(t, snapshot.Observations)
	files["starboard.yaml"] = []byte("version: 1\n")
	_, err = view.Seal()
	require.ErrorContains(t, err, "changed")
}

func TestObservedModelRefusesInvalidAndMissingConfiguration(t *testing.T) {
	for _, files := range []fstest.MapFS{{}, {"gantry.yaml": {Data: []byte("version: [\n")}}} {
		_, _, err := modelFrom(readinputs.New(files), project.Vendored{})
		require.Error(t, err)
	}
}
