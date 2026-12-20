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

func TestReadsRetainBytesDiscoveryAndOptionalAbsence(t *testing.T) {
	files := fstest.MapFS{
		"gantry.yaml":         {Data: []byte("version: 1\n")},
		"docs/rulings/row.md": {Data: []byte("Row Café 🐟")},
	}
	view := readinputs.New(files)
	data, err := fs.ReadFile(view, "gantry.yaml")
	require.NoError(t, err)
	assert.Equal(t, "version: 1\n", string(data))
	entries, err := fs.ReadDir(view, "docs/rulings")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "row.md", entries[0].Name())
	_, err = fs.ReadFile(view, "airframe.yaml")
	require.ErrorIs(t, err, fs.ErrNotExist)

	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, 1, snapshot.Version)
	assert.Equal(t, []readinputs.Observation{
		{Path: "airframe.yaml", Kind: "missing"},
		{Path: "docs/rulings", Kind: "directory", Entries: []readinputs.Entry{{Name: "row.md", Kind: "file"}}},
		{Path: "gantry.yaml", Kind: "file", Bytes: int64(len(data)), Digest: fmt.Sprintf("%x", sha256.Sum256(data))},
	}, snapshot.Observations)
}

func TestNewDirectoryMemberRefusesTheRead(t *testing.T) {
	files := fstest.MapFS{"defects/one.md": {Data: []byte("one")}}
	view := readinputs.New(files)
	_, err := fs.ReadDir(view, "defects")
	require.NoError(t, err)
	files["defects/two.md"] = &fstest.MapFile{Data: []byte("two")}
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "defects")
	assert.Contains(t, err.Error(), "changed")
	assert.Contains(t, err.Error(), "retry")
}

func TestPreviouslyMissingInputAppearingRefusesTheRead(t *testing.T) {
	files := fstest.MapFS{}
	view := readinputs.New(files)
	_, err := fs.ReadFile(view, "starboard.yaml")
	require.ErrorIs(t, err, fs.ErrNotExist)
	files["starboard.yaml"] = &fstest.MapFile{Data: []byte("version: 1\n")}
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "starboard.yaml")
	assert.Contains(t, err.Error(), "changed")
}

func TestRepeatedReadsUseCapturedBytesAndRefuseChangedSource(t *testing.T) {
	files := fstest.MapFS{"gantry.yaml": {Data: []byte("original")}}
	view := readinputs.New(files)
	first, err := fs.ReadFile(view, "gantry.yaml")
	require.NoError(t, err)
	first[0] = 'X'
	files["gantry.yaml"].Data = []byte("newer")
	second, err := fs.ReadFile(view, "gantry.yaml")
	require.NoError(t, err)
	assert.Equal(t, "original", string(second), "caller mutation and later source reads cannot alter the captured view")
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gantry.yaml")
	assert.Contains(t, err.Error(), "changed")
}

func TestDirectoryEntriesCannotReadUntrackedTimestampMetadata(t *testing.T) {
	view := readinputs.New(fstest.MapFS{"rulings/row.md": {Data: []byte("row")}})
	entries, err := fs.ReadDir(view, "rulings")
	require.NoError(t, err)
	info, err := entries[0].Info()
	require.NoError(t, err)
	_ = info.ModTime()
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata")
}

func TestPortableDirectoryNamesAreRequired(t *testing.T) {
	for _, name := range []string{"bad:name", `bad\name`} {
		t.Run(name, func(t *testing.T) {
			view := readinputs.New(fstest.MapFS{"rulings/" + name: {Data: []byte("row")}})
			_, err := fs.ReadDir(view, "rulings")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "portable")
			_, err = view.Seal()
			require.Error(t, err)
		})
	}
}

type failedFS struct{ cause error }

func (f failedFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: "/private/provider/" + name, Err: f.cause}
}

func TestProviderCauseSurvivesWithoutLeakingHostPaths(t *testing.T) {
	cause := errors.New("provider offline")
	view := readinputs.New(failedFS{cause: cause})
	_, err := fs.ReadFile(view, "gantry.yaml")
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "provider offline")
	assert.Contains(t, err.Error(), "gantry.yaml")
	assert.Contains(t, err.Error(), "retry")
	assert.NotContains(t, err.Error(), "/private/provider")
	_, sealed := view.Seal()
	require.ErrorIs(t, sealed, cause)
}

func TestUnsupportedStreamingCannotSealACompleteRead(t *testing.T) {
	view := readinputs.New(fstest.MapFS{"gantry.yaml": {Data: []byte("version: 1\n")}})
	_, err := view.Open("gantry.yaml")
	require.ErrorIs(t, err, fs.ErrInvalid)
	_, sealed := view.Seal()
	require.ErrorIs(t, sealed, fs.ErrInvalid)
	assert.Contains(t, sealed.Error(), "streaming")
}

type brokenFile struct{ readError, closeError error }

func (f brokenFile) Read([]byte) (int, error)   { return 0, f.readError }
func (f brokenFile) Close() error               { return f.closeError }
func (f brokenFile) Stat() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

type brokenFileFS struct{ file brokenFile }

func (f brokenFileFS) Open(string) (fs.File, error) { return f.file, nil }

func TestReadAndCloseFailuresBothSurviveTheRefusal(t *testing.T) {
	readError := errors.New("source read stopped")
	closeError := errors.New("source close stopped")
	view := readinputs.New(brokenFileFS{file: brokenFile{
		readError:  &fs.PathError{Op: "read", Path: "/private/provider/ruling.md", Err: readError},
		closeError: &fs.PathError{Op: "close", Path: "/private/provider/ruling.md", Err: closeError},
	}})
	_, err := fs.ReadFile(view, "ruling.md")
	require.ErrorIs(t, err, readError)
	require.ErrorIs(t, err, closeError)
	assert.Contains(t, err.Error(), "source read stopped")
	assert.Contains(t, err.Error(), "source close stopped")
	assert.NotContains(t, err.Error(), "/private/provider")
	_, sealed := view.Seal()
	require.ErrorIs(t, sealed, readError)
	require.ErrorIs(t, sealed, closeError)
}

func TestCloseFailureRefusesAnOtherwiseCompleteRead(t *testing.T) {
	cause := errors.New("source close stopped")
	view := readinputs.New(brokenFileFS{file: brokenFile{readError: io.EOF, closeError: cause}})
	_, err := fs.ReadFile(view, "empty.md")
	require.ErrorIs(t, err, cause)
	_, err = view.Seal()
	require.ErrorIs(t, err, cause)
}

func TestDirectoryValuesRemainCopiedAndKeepEntryKinds(t *testing.T) {
	files := fstest.MapFS{
		"records/folder": {Mode: fs.ModeDir},
		"records/link":   {Mode: fs.ModeSymlink, Data: []byte("target")},
	}
	view := readinputs.New(files)
	entries, err := fs.ReadDir(view, "records")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.True(t, entries[0].IsDir())
	assert.Equal(t, fs.ModeDir, entries[0].Type())
	assert.False(t, entries[1].IsDir())
	assert.Equal(t, fs.ModeSymlink, entries[1].Type())
	entries[0] = nil
	again, err := fs.ReadDir(view, "records")
	require.NoError(t, err)
	assert.Equal(t, "folder", again[0].Name())
	snapshot, err := view.Seal()
	require.NoError(t, err)
	snapshot.Observations[0].Entries[0].Name = "caller mutation"
	second, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, "folder", second.Observations[0].Entries[0].Name)
}

func TestMissingDirectoryAppearingRefusesTheRead(t *testing.T) {
	files := fstest.MapFS{}
	view := readinputs.New(files)
	_, err := fs.ReadDir(view, "defects")
	require.ErrorIs(t, err, fs.ErrNotExist)
	files["defects/new.md"] = &fstest.MapFile{Data: []byte("new")}
	_, err = view.Seal()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed")
}

func TestInvalidPathsAndUnreadableDirectoriesRefuseSealing(t *testing.T) {
	for _, name := range []string{"../outside", "/absolute", `a\b`, "a:b"} {
		t.Run(name, func(t *testing.T) {
			view := readinputs.New(fstest.MapFS{})
			_, err := fs.ReadFile(view, name)
			require.ErrorIs(t, err, fs.ErrInvalid)
			_, err = fs.ReadDir(view, "records")
			require.ErrorIs(t, err, fs.ErrInvalid)
			_, err = view.Seal()
			require.ErrorIs(t, err, fs.ErrInvalid)
		})
	}
	view := readinputs.New(failedFS{cause: fs.ErrPermission})
	_, err := fs.ReadDir(view, "records")
	require.ErrorIs(t, err, fs.ErrPermission)
	_, err = view.Seal()
	require.ErrorIs(t, err, fs.ErrPermission)
}

type withoutCause struct{}

func (withoutCause) Error() string { return "provider refused without a nested cause" }
func (withoutCause) Unwrap() error { return nil }

func TestProviderWrapperWithoutNestedCauseDoesNotPanic(t *testing.T) {
	view := readinputs.New(failedFS{cause: withoutCause{}})
	_, err := fs.ReadFile(view, "gantry.yaml")
	require.Error(t, err)
	require.NotPanics(t, func() { assert.Contains(t, err.Error(), "provider refused without a nested cause") })
}

func TestProviderWrapperRetainsItsUnderlyingCause(t *testing.T) {
	cause := errors.New("provider disconnected")
	view := readinputs.New(failedFS{cause: fmt.Errorf("provider context: %w", cause)})
	_, err := fs.ReadFile(view, "gantry.yaml")
	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "provider disconnected")
}

func TestMissingDirectoryAndFileReadsShareOneAbsence(t *testing.T) {
	view := readinputs.New(fstest.MapFS{})
	_, err := fs.ReadFile(view, "optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	_, err = fs.ReadDir(view, "optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	_, err = fs.ReadDir(view, "optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, []readinputs.Observation{{Path: "optional", Kind: "missing"}}, snapshot.Observations)
}

func TestDeclaredFileAndTotalByteBoundsRefusePartialResults(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		view := readinputs.New(fstest.MapFS{"large": {Data: bytes.Repeat([]byte{'x'}, (8<<20)+1)}})
		data, err := fs.ReadFile(view, "large")
		require.Error(t, err)
		assert.Nil(t, data)
		assert.Contains(t, err.Error(), "byte limit")
		_, err = view.Seal()
		require.Error(t, err)
	})
	t.Run("total", func(t *testing.T) {
		files := fstest.MapFS{}
		data := bytes.Repeat([]byte{'x'}, 8<<20)
		for index := range 9 {
			files[fmt.Sprint(index)] = &fstest.MapFile{Data: data}
		}
		view := readinputs.New(files)
		for index := range 8 {
			_, err := fs.ReadFile(view, fmt.Sprint(index))
			require.NoError(t, err)
		}
		refused, err := fs.ReadFile(view, "8")
		require.Error(t, err)
		assert.Nil(t, refused)
		assert.Contains(t, err.Error(), "byte limit")
		_, err = view.Seal()
		require.Error(t, err)
	})
}

func TestDeclaredObservationCountRefusesExtraInputs(t *testing.T) {
	view := readinputs.New(fstest.MapFS{})
	for index := range 4096 {
		_, err := fs.ReadFile(view, fmt.Sprint(index))
		require.ErrorIs(t, err, fs.ErrNotExist)
	}
	_, err := fs.ReadFile(view, "0")
	require.ErrorIs(t, err, fs.ErrNotExist)
	_, err = fs.ReadFile(view, "extra")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "observation")
	_, err = view.Seal()
	require.Error(t, err)
}

func TestEmptyDirectoryAndNilProviderAreNotConfusedWithMissing(t *testing.T) {
	view := readinputs.New(fstest.MapFS{"empty": {Mode: fs.ModeDir}})
	entries, err := fs.ReadDir(view, "empty")
	require.NoError(t, err)
	assert.Empty(t, entries)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	require.Len(t, snapshot.Observations, 1)
	assert.Equal(t, "directory", snapshot.Observations[0].Kind)
	invalid := readinputs.New(nil)
	_, err = fs.ReadDir(invalid, "empty")
	require.ErrorIs(t, err, fs.ErrInvalid)
}

func TestDirectoryEntryBudgetAppliesAcrossTheWholeRead(t *testing.T) {
	files := fstest.MapFS{}
	for _, directory := range []string{"first", "second"} {
		for index := range 8193 {
			files[fmt.Sprintf("%s/%d", directory, index)] = &fstest.MapFile{}
		}
	}
	view := readinputs.New(files)
	_, err := fs.ReadDir(view, "first")
	require.NoError(t, err)
	entries, err := fs.ReadDir(view, "second")
	require.Error(t, err)
	assert.Nil(t, entries)
	assert.Contains(t, err.Error(), "directory entry")
	_, err = view.Seal()
	require.Error(t, err)
}

func TestOversizedDirectoryRefusesBeforeReturningMembers(t *testing.T) {
	files := fstest.MapFS{}
	for index := range 16385 {
		files[fmt.Sprintf("records/%d", index)] = &fstest.MapFile{}
	}
	view := readinputs.New(files)
	entries, err := fs.ReadDir(view, "records")
	require.Error(t, err)
	assert.Nil(t, entries)
	assert.Contains(t, err.Error(), "entry limit")
}

func TestOptionalAbsenceCannotHideAnotherProviderFailure(t *testing.T) {
	cause := errors.New("provider cleanup stopped")
	for _, operation := range []string{"file", "prefix", "stat", "directory"} {
		t.Run(operation, func(t *testing.T) {
			failure := fmt.Errorf("provider context: %w", errors.Join(fs.ErrNotExist, cause))
			view := readinputs.New(failedFS{cause: failure})
			var err error
			switch operation {
			case "file":
				_, err = view.ReadFile("optional")
			case "prefix":
				_, err = view.ReadPrefix("optional", 8)
			case "stat":
				_, err = view.Stat("optional")
			case "directory":
				_, err = view.ReadDir("optional")
			}
			require.ErrorIs(t, err, cause)
			_, err = view.Seal()
			require.ErrorIs(t, err, cause, "mixed failures cannot qualify as optional absence")
		})
	}
}

func TestMissingReadCombinedWithCloseFailureCannotSeal(t *testing.T) {
	cause := errors.New("owned file close stopped")
	for _, prefix := range []bool{false, true} {
		view := readinputs.New(brokenFileFS{file: brokenFile{readError: fs.ErrNotExist, closeError: cause}})
		var err error
		if prefix {
			_, err = view.ReadPrefix("optional", 8)
		} else {
			_, err = view.ReadFile("optional")
		}
		require.ErrorIs(t, err, cause)
		_, err = view.Seal()
		require.ErrorIs(t, err, cause)
	}
}

func TestMultipleAbsenceCausesStillQualifyAsOneMissingInput(t *testing.T) {
	view := readinputs.New(failedFS{cause: errors.Join(fs.ErrNotExist, fmt.Errorf("lookup: %w", fs.ErrNotExist))})
	_, err := view.ReadFile("optional")
	require.ErrorIs(t, err, fs.ErrNotExist)
	snapshot, err := view.Seal()
	require.NoError(t, err)
	assert.Equal(t, []readinputs.Observation{{Path: "optional", Kind: "missing"}}, snapshot.Observations)
}
