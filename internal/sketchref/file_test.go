// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package sketchref

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestReadFileValidatesProjectPathAndPreservesReadErrors(t *testing.T) {
	data, err := os.ReadFile("testdata/native-197.sketch")
	require.NoError(t, err)
	contents := fstest.MapFS{"design/native.sketch": {Data: data}, "link.sketch": {Mode: fs.ModeSymlink, Data: []byte("design/native.sketch")}, "linked": {Mode: fs.ModeSymlink, Data: []byte("design")}, "child.sketch/file": {Data: data}, "wrong": {Data: data}}
	inventory, err := ReadFile(contents, "design/native.sketch")
	require.NoError(t, err)
	require.Len(t, inventory.Frames, 1)
	for _, test := range []struct{ path, reason string }{{"../outside.sketch", "invalid"}, {"design/native.zip", "invalid"}, {"link.sketch", "symlink"}, {"linked/native.sketch", "symlink"}, {"child.sketch", "regular file"}, {"wrong/native.sketch", "regular file"}, {"missing.sketch", "could not find"}} {
		_, err = ReadFile(contents, test.path)
		require.ErrorContains(t, err, test.reason)
	}
	sentinel := errors.New("fixture failure")
	_, err = ReadFile(failingDirFS{sentinel}, "design/native.sketch")
	require.ErrorIs(t, err, sentinel)
	_, err = ReadFile(failingOpenFS{contents, sentinel, false}, "design/native.sketch")
	require.ErrorIs(t, err, sentinel)
	_, err = ReadFile(failingOpenFS{contents, sentinel, true}, "design/native.sketch")
	require.ErrorIs(t, err, sentinel)
}

type failingDirFS struct{ err error }

func (f failingDirFS) Open(_ string) (fs.File, error) { return nil, f.err }

type failingOpenFS struct {
	fstest.MapFS
	err  error
	read bool
}

func (f failingOpenFS) Open(name string) (fs.File, error) {
	if name == "design/native.sketch" {
		if f.read {
			return failingReadFile{f.err}, nil
		}
		return nil, f.err
	}
	return f.MapFS.Open(name)
}

type failingReadFile struct{ err error }

func (f failingReadFile) Read(_ []byte) (int, error) { return 0, f.err }
func (f failingReadFile) Close() error               { return nil }
func (f failingReadFile) Stat() (fs.FileInfo, error) { return nil, f.err }
