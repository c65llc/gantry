// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package readinputs_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/readinputs"
)

func TestPrefixReadDoesNotClaimUnconsumedTail(t *testing.T) {
	files := fstest.MapFS{"blob": {Data: []byte("abcdef")}}
	view := readinputs.New(files)
	data, err := view.ReadPrefix("blob", 3)
	require.NoError(t, err)
	assert.Equal(t, "abc", string(data))
	files["blob"].Data = []byte("abc changed tail")
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, []readinputs.Observation{{Path: "blob", Kind: "prefix", Bytes: 3, Limit: 3,
		Digest: fmt.Sprintf("%x", sha256.Sum256([]byte("abc")))}}, snapshot.Observations)
}

func TestPrefixReadsRemainCopiedAndRefuseChangedConsumedBytes(t *testing.T) {
	files := fstest.MapFS{"blob": {Data: []byte("abcdef")}}
	view := readinputs.New(files)
	first, err := view.ReadPrefix("blob", 3)
	require.NoError(t, err)
	first[0] = 'X'
	files["blob"].Data = []byte("different")
	again, err := view.ReadPrefix("blob", 3)
	require.NoError(t, err)
	assert.Equal(t, "abc", string(again))
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed")
}

func TestPrefixUsesTheAlreadyCapturedFullFile(t *testing.T) {
	files := fstest.MapFS{"blob": {Data: []byte("abcdef")}}
	view := readinputs.New(files)
	_, err := fs.ReadFile(view, "blob")
	require.NoError(t, err)
	files["blob"].Data = []byte("different")
	data, err := view.ReadPrefix("blob", 3)
	require.NoError(t, err)
	assert.Equal(t, "abc", string(data))
	_, err = view.Seal()
	require.Error(t, err)
}

func TestExtendingAnEarlierEOFRefusesMixedFileVersions(t *testing.T) {
	files := fstest.MapFS{"blob": {Data: []byte("abc")}}
	view := readinputs.New(files)
	_, err := view.ReadPrefix("blob", 8)
	require.NoError(t, err)
	files["blob"].Data = []byte("abcdef")
	_, err = fs.ReadFile(view, "blob")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed")
	_, err = view.Seal()
	require.Error(t, err)
}

func TestPrefixBoundsAndOptionalAbsence(t *testing.T) {
	for _, limit := range []int64{-1, 0, (8 << 20) + 1} {
		view := readinputs.New(fstest.MapFS{})
		_, err := view.ReadPrefix("blob", limit)
		require.ErrorIs(t, err, fs.ErrInvalid)
		_, err = view.Seal()
		require.Error(t, err)
	}
	files := fstest.MapFS{}
	view := readinputs.New(files)
	_, err := view.ReadPrefix("blob", 1024)
	require.ErrorIs(t, err, fs.ErrNotExist)
	files["blob"] = &fstest.MapFile{Data: []byte("new")}
	_, err = view.Seal()
	require.Error(t, err)
}

func TestStatRecordsOnlyTheMetadataActuallyUsed(t *testing.T) {
	files := fstest.MapFS{"row.md": {Data: []byte("row"), Mode: 0o640}}
	view := readinputs.New(files)
	info, err := fs.Stat(view, "row.md")
	require.NoError(t, err)
	assert.Equal(t, int64(3), info.Size())
	snapshot, err := view.Seal()
	require.NoError(t, err)
	require.Len(t, snapshot.Observations, 1)
	observation := snapshot.Observations[0]
	assert.Equal(t, "stat", observation.Kind)
	require.NotNil(t, observation.Metadata)
	assert.True(t, observation.Metadata.SizeUsed)
	assert.Equal(t, int64(3), observation.Metadata.Size)
	assert.False(t, observation.Metadata.NameUsed)
	assert.False(t, observation.Metadata.ModeUsed)
	assert.False(t, observation.Metadata.DirectoryUsed)
}

func TestDirectoryEntryInfoAndStatAreObservedTogether(t *testing.T) {
	files := fstest.MapFS{"rulings/row.md": {Data: []byte("row"), Mode: 0o640}}
	view := readinputs.New(files)
	entries, err := fs.ReadDir(view, "rulings")
	require.NoError(t, err)
	info, err := entries[0].Info()
	require.NoError(t, err)
	assert.Equal(t, "row.md", info.Name())
	assert.False(t, info.IsDir())
	assert.Equal(t, fs.FileMode(0o640), info.Mode())
	files["rulings/row.md"].Mode = 0o600
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed")
}

func TestStatCannotLeakOpaqueOrTimestampMetadata(t *testing.T) {
	for _, field := range []string{"time", "native"} {
		t.Run(field, func(t *testing.T) {
			view := readinputs.New(fstest.MapFS{"row.md": {Data: []byte("row")}})
			info, err := fs.Stat(view, "row.md")
			require.NoError(t, err)
			if field == "time" {
				_ = info.ModTime()
			} else {
				_ = info.Sys()
			}
			_, err = view.Seal()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "metadata")
		})
	}
}

func TestPreviouslyMissingStatAppearingRefusesWithoutPanic(t *testing.T) {
	files := fstest.MapFS{}
	view := readinputs.New(files)
	_, err := fs.Stat(view, "optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	files["optional"] = &fstest.MapFile{Data: []byte("new")}
	require.NotPanics(t, func() {
		_, err = view.Seal()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "changed")
	})
}

func TestStatSnapshotsAreCopiedAndIgnoreUnconsumedFields(t *testing.T) {
	files := fstest.MapFS{"row.md": {Data: []byte("row"), Mode: 0o640}}
	view := readinputs.New(files)
	info, err := fs.Stat(view, "row.md")
	require.NoError(t, err)
	assert.Equal(t, int64(3), info.Size())
	files["row.md"].Mode = 0o600
	snapshot, err := view.Seal()
	require.NoError(t, err, "unused permission bits are not an input to this read")
	snapshot.Observations[0].Metadata.Size = 99
	again, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, int64(3), again.Observations[0].Metadata.Size)
}

func TestPrefixesOfDifferentLengthsKeepStableNumericOrdering(t *testing.T) {
	view := readinputs.New(fstest.MapFS{"blob": {Data: []byte("abcdef")}})
	for _, limit := range []int64{10, 3, 2} {
		_, err := view.ReadPrefix("blob", limit)
		require.NoError(t, err)
	}
	snapshot, err := view.Seal()
	require.NoError(t, err)
	require.Len(t, snapshot.Observations, 3)
	assert.Equal(t, int64(2), snapshot.Observations[0].Limit)
	assert.Equal(t, int64(3), snapshot.Observations[1].Limit)
	assert.Equal(t, int64(10), snapshot.Observations[2].Limit)
}

func TestPrefixAndFullReadsCannotCombineDifferentVersions(t *testing.T) {
	for _, operation := range []string{"prefix", "file"} {
		t.Run(operation, func(t *testing.T) {
			files := fstest.MapFS{"blob": {Data: []byte("abcdef")}}
			view := readinputs.New(files)
			_, err := view.ReadPrefix("blob", 3)
			require.NoError(t, err)
			files["blob"].Data = []byte("xyzdef")
			if operation == "prefix" {
				_, err = view.ReadPrefix("blob", 6)
			} else {
				_, err = view.ReadFile("blob")
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "changed")
		})
	}
	view := readinputs.New(fstest.MapFS{})
	_, err := view.ReadPrefix("optional", 1)
	require.ErrorIs(t, err, fs.ErrNotExist)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, []readinputs.Observation{{Path: "optional", Kind: "missing"}}, snapshot.Observations)
}

func TestPrefixAfterAnObservedAbsenceRefusesMixedVersions(t *testing.T) {
	files := fstest.MapFS{}
	view := readinputs.New(files)
	_, err := view.Stat("optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	files["optional"] = &fstest.MapFile{Data: []byte("new")}
	_, err = view.ReadPrefix("optional", 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed")
}

func TestPrefixFailuresKeepReadAndCloseCauses(t *testing.T) {
	readCause, closeCause := errors.New("read stopped"), errors.New("close stopped")
	view := readinputs.New(brokenFileFS{file: brokenFile{readError: readCause, closeError: closeCause}})
	_, err := view.ReadPrefix("blob", 3)
	require.ErrorIs(t, err, readCause)
	require.ErrorIs(t, err, closeCause)
	_, err = view.Seal()
	require.ErrorIs(t, err, closeCause)
	_, err = view.ReadPrefix("blob", 3)
	require.ErrorIs(t, err, readCause)
}

type openOnlyFS struct{ fs.FS }

type statFailureFile struct {
	fs.File
	cause error
}

func (f statFailureFile) Close() error { return f.cause }

type statFailureFS struct {
	fs.FS
	cause error
}

func (f statFailureFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return statFailureFile{File: file, cause: f.cause}, nil
}

func TestStatFallbackClosesItsOwnedFileAndKeepsFailures(t *testing.T) {
	files := fstest.MapFS{"row": {Data: []byte("abc")}}
	view := readinputs.New(openOnlyFS{FS: files})
	info, err := view.Stat("row")
	require.NoError(t, err)
	assert.Equal(t, int64(3), info.Size())
	again, err := view.Stat("row")
	require.NoError(t, err)
	assert.Same(t, info, again)
	_, err = view.Seal()
	require.NoError(t, err)
	cause := errors.New("metadata file close stopped")
	failed := readinputs.New(statFailureFS{FS: files, cause: cause})
	_, err = failed.Stat("row")
	require.ErrorIs(t, err, cause)
	_, err = failed.Seal()
	require.ErrorIs(t, err, cause)
	failed = readinputs.New(brokenFileFS{file: brokenFile{closeError: cause}})
	_, err = failed.Stat("row")
	require.ErrorIs(t, err, fs.ErrInvalid)
	require.ErrorIs(t, err, cause)
	failed = readinputs.New(failedFS{cause: fs.ErrPermission})
	_, err = failed.Stat("row")
	require.ErrorIs(t, err, fs.ErrPermission)
	_, err = failed.Stat("row")
	require.ErrorIs(t, err, fs.ErrPermission)
}

func TestStatCachesAbsenceAndRejectsInvalidPaths(t *testing.T) {
	view := readinputs.New(fstest.MapFS{})
	for range 2 {
		_, err := view.Stat("row")
		require.ErrorIs(t, err, fs.ErrNotExist)
	}
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, []readinputs.Observation{{Path: "row", Kind: "missing"}}, snapshot.Observations)
	invalid := readinputs.New(fstest.MapFS{"bad:name": {}})
	info, err := invalid.Stat(".")
	require.NoError(t, err)
	assert.Equal(t, ".", info.Name())
	_, err = invalid.Stat("../outside")
	require.ErrorIs(t, err, fs.ErrInvalid)
}

func TestPrefixByteBudgetAndStatCountRefusePartialResults(t *testing.T) {
	data := bytes.Repeat([]byte{'x'}, 8<<20)
	files := fstest.MapFS{}
	for index := range 9 {
		files[fmt.Sprint(index)] = &fstest.MapFile{Data: data}
	}
	view := readinputs.New(files)
	for index := range 8 {
		_, err := view.ReadPrefix(fmt.Sprint(index), 8<<20)
		require.NoError(t, err)
	}
	_, err := view.ReadPrefix("8", 8<<20)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "byte limit")
	view = readinputs.New(fstest.MapFS{})
	for index := range 4096 {
		_, err = view.Stat(fmt.Sprint(index))
		require.ErrorIs(t, err, fs.ErrNotExist)
	}
	_, err = view.Stat("extra")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "observation")
}

func TestEmptyPrefixClosesWithoutTreatingEOFAsFailure(t *testing.T) {
	view := readinputs.New(brokenFileFS{file: brokenFile{readError: io.EOF}})
	data, err := view.ReadPrefix("empty", 1)
	require.NoError(t, err)
	assert.Empty(t, data)
	_, err = view.Seal()
	require.NoError(t, err)
}

type renamedInfo struct{ fs.FileInfo }

func (renamedInfo) Name() string { return "bad:name" }

type renamedFS struct{ fs.FS }

func (f renamedFS) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(f.FS, name)
	if err != nil {
		return nil, err
	}
	return renamedInfo{FileInfo: info}, nil
}
func TestUnsupportedProviderMetadataNamePoisonsTheReadSet(t *testing.T) {
	view := readinputs.New(renamedFS{FS: fstest.MapFS{"row": {}}})
	info, err := view.Stat("row")
	require.NoError(t, err)
	assert.Equal(t, "bad:name", info.Name())
	_, err = view.Seal()
	require.ErrorIs(t, err, fs.ErrInvalid)
	assert.Contains(t, err.Error(), "portable metadata")
}

func TestByteObservationsDoNotClaimDirectoryMetadata(t *testing.T) {
	view := readinputs.New(fstest.MapFS{"row": {Data: []byte("abc")}})
	_, err := view.Stat("row")
	require.NoError(t, err)
	_, err = view.ReadPrefix("row", 1)
	require.NoError(t, err)
	_, err = view.Seal()
	require.NoError(t, err)
}
