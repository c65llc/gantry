// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
)

func TestVendoredReadBaseUsesTheActualCopyAndPortableProvider(t *testing.T) {
	files := fstest.MapFS{".gantry/base/suite/gantry.yaml": {Data: []byte("version: 1\n")}}
	read, err := (Vendored{}).ReadBase(files, &config.Extends{Name: "suite"})
	require.NoError(t, err)
	assert.Equal(t, "vendored", read.Provider)
	assert.Equal(t, ".gantry/base/suite", read.Info.Vendored)
	assert.Nil(t, read.Revalidate, "selection is entirely represented by app filesystem operations")
	data, err := fs.ReadFile(read.FS, "gantry.yaml")
	require.NoError(t, err)
	assert.Equal(t, files[".gantry/base/suite/gantry.yaml"].Data, data)
}

func TestVendoredReadBaseRetainsMissingAndDirectoryFailures(t *testing.T) {
	for _, test := range []struct {
		files fstest.MapFS
		cause error
	}{
		{fstest.MapFS{}, fs.ErrNotExist},
		{fstest.MapFS{".gantry/base/suite/gantry.yaml": {Mode: fs.ModeDir}}, fs.ErrInvalid},
	} {
		read, err := (Vendored{}).ReadBase(test.files, &config.Extends{Name: "suite"})
		require.ErrorIs(t, err, test.cause)
		assert.Nil(t, read.FS)
		require.NotEmpty(t, read.Diagnostics)
		assert.Equal(t, ExtendsUnsupported, read.Diagnostics[0].Rule)
	}
}
