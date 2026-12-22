// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package readinputs_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/readinputs"
)

type directoryFailureFS struct {
	fs.FS
	readCause, closeCause *error
	closes                *int
}

func (f directoryFailureFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return directoryFailureFile{File: file, readCause: f.readCause, closeCause: f.closeCause, closes: f.closes}, nil
}

type directoryFailureFile struct {
	fs.File
	readCause, closeCause *error
	closes                *int
}

func (f directoryFailureFile) ReadDir(count int) ([]fs.DirEntry, error) {
	if *f.readCause != nil {
		return nil, *f.readCause
	}
	return f.File.(fs.ReadDirFile).ReadDir(count)
}

func (f directoryFailureFile) Close() error {
	*f.closes++
	return errors.Join(f.File.Close(), *f.closeCause)
}

func TestDirectoryFallbackRetainsReadAndCloseFailures(t *testing.T) {
	closeCause := errors.New("directory close refused")
	for _, readCause := range []error{nil, errors.New("directory read refused"), fs.ErrNotExist} {
		t.Run("read-"+errorName(readCause), func(t *testing.T) {
			closes := 0
			view := readinputs.New(directoryFailureFS{FS: fstest.MapFS{"record.md": {Data: []byte("record")}}, readCause: &readCause, closeCause: &closeCause, closes: &closes})
			_, err := fs.ReadDir(view, ".")
			require.ErrorIs(t, err, closeCause)
			if readCause != nil {
				assert.ErrorIs(t, err, readCause)
			}
			assert.Equal(t, 1, closes)
			snapshot, err := view.Seal()
			require.ErrorIs(t, err, closeCause)
			assert.Empty(t, snapshot.Observations)
		})
	}
}

func errorName(err error) string {
	if err == nil {
		return "success"
	}
	return err.Error()
}

func TestDirectoryFallbackClosesAndRejectsRevalidationCloseFailure(t *testing.T) {
	var readCause, closeCause error
	closes := 0
	view := readinputs.New(directoryFailureFS{FS: fstest.MapFS{"record.md": {Data: []byte("record")}}, readCause: &readCause, closeCause: &closeCause, closes: &closes})
	entries, err := fs.ReadDir(view, ".")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	_, err = view.Seal()
	require.NoError(t, err)
	assert.Equal(t, 2, closes)
	closeCause = errors.New("directory revalidation close refused")
	snapshot, err := view.Seal()
	require.ErrorIs(t, err, closeCause)
	assert.Equal(t, 3, closes)
	assert.Empty(t, snapshot.Observations)
}

type fileOnlyFS struct {
	fs.FS
	closeCause error
	closes     *int
}
type fileOnly struct {
	fs.File
	closeCause error
	closes     *int
}

func (f fileOnlyFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return fileOnly{File: file, closeCause: f.closeCause, closes: f.closes}, nil
}
func (f fileOnly) Close() error { *f.closes++; return errors.Join(f.File.Close(), f.closeCause) }

func TestDirectoryFallbackWithoutReadDirStillRetainsCloseFailure(t *testing.T) {
	cause := errors.New("unsupported directory close refused")
	closes := 0
	view := readinputs.New(fileOnlyFS{FS: fstest.MapFS{"record.md": {Data: []byte("record")}}, closeCause: cause, closes: &closes})
	_, err := fs.ReadDir(view, ".")
	require.ErrorIs(t, err, cause)
	assert.ErrorIs(t, err, fs.ErrInvalid)
	assert.Equal(t, 1, closes)
	_, err = view.Seal()
	require.ErrorIs(t, err, cause)
}

type followingLinkFS struct {
	fs.FS
	target    fs.FileInfo
	cause     error
	statCalls *int
}

func (f followingLinkFS) Stat(string) (fs.FileInfo, error) { *f.statCalls++; return f.target, f.cause }

func TestSymbolicEntryInfoRefusesInsteadOfFollowingItsTarget(t *testing.T) {
	files := fstest.MapFS{"link": {Mode: fs.ModeSymlink, Data: []byte("target")}, "target": {Data: []byte("target bytes")}}
	target, err := fs.Stat(files, "target")
	require.NoError(t, err)
	for _, cause := range []error{nil, fs.ErrNotExist} {
		t.Run(errorName(cause), func(t *testing.T) {
			statCalls := 0
			view := readinputs.New(followingLinkFS{FS: files, target: target, cause: cause, statCalls: &statCalls})
			entries, err := fs.ReadDir(view, ".")
			require.NoError(t, err)
			require.Len(t, entries, 2)
			assert.Equal(t, fs.ModeSymlink, entries[0].Type())
			_, err = entries[0].Info()
			require.ErrorIs(t, err, fs.ErrInvalid)
			assert.Zero(t, statCalls, "entry metadata must not follow the target")
			_, err = view.Seal()
			require.ErrorIs(t, err, fs.ErrInvalid)
		})
	}
}
