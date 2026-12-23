// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/c65llc/gantry/internal/project"
	"github.com/stretchr/testify/require"
)

type commentRecordFS struct {
	project.MemFS
	failAt  string
	failure error
	writes  []string
}

func (f *commentRecordFS) CreateFile(name string, data []byte) error {
	if name == f.failAt {
		return f.failure
	}
	if _, err := fs.Stat(f.MemFS, name); err == nil {
		return fs.ErrExist
	}
	if err := f.WriteFile(name, data); err != nil {
		return err
	}
	f.writes = append(f.writes, name)
	return nil
}

func reviewedCommentRecords(t *testing.T) (*commentRecordFS, PreparedRecords) {
	t.Helper()
	files := &commentRecordFS{MemFS: recordProject(t)}
	p, diagnostics, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	threads, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{})
	require.NoError(t, err)
	reviewed, err := PrepareRecords(p, threads)
	require.NoError(t, err)
	return files, reviewed
}

func TestApplyRecordsRevalidatesAndCreatesReviewedRecordsInOrder(t *testing.T) {
	files, review := reviewedCommentRecords(t)
	written, err := ApplyRecords(files, review)
	require.NoError(t, err)
	require.Len(t, written, 5)
	for index, record := range review.Files {
		require.Equal(t, record.Name, written[index])
		require.Equal(t, record.Data, files.MemFS[record.Name])
	}
	require.Equal(t, written, files.writes)
	previousCount := len(files.MemFS)
	written, err = ApplyRecords(files, review)
	require.ErrorContains(t, err, "preview")
	require.Empty(t, written)
	require.Len(t, files.MemFS, previousCount)
	p, diagnostics, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	threads, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{})
	require.NoError(t, err)
	repeated, err := PrepareRecords(p, threads)
	require.NoError(t, err)
	written, err = ApplyRecords(files, repeated)
	require.NoError(t, err)
	require.Empty(t, written)
	require.Len(t, files.MemFS, previousCount)
}

func TestApplyRecordsRejectsStaleOrModifiedReviewWithoutWriting(t *testing.T) {
	files, review := reviewedCommentRecords(t)
	review.Files[0].Data = []byte("unreviewed")
	written, err := ApplyRecords(files, review)
	require.ErrorContains(t, err, "preview")
	require.Empty(t, written)
	require.Empty(t, files.writes)
	files, review = reviewedCommentRecords(t)
	require.NoError(t, files.WriteFile(review.Files[0].Name, []byte("other author's record")))
	written, err = ApplyRecords(files, review)
	require.Error(t, err)
	require.Empty(t, written)
	require.Empty(t, files.writes)
	require.Equal(t, "other author's record", string(files.MemFS[review.Files[0].Name]))
}

func TestApplyRecordsReportsPartialWritesAndOriginalCause(t *testing.T) {
	files, review := reviewedCommentRecords(t)
	files.failAt = review.Files[2].Name
	files.failure = errors.New("storage unavailable")
	written, err := ApplyRecords(files, review)
	require.ErrorIs(t, err, files.failure)
	require.Equal(t, []string{review.Files[0].Name, review.Files[1].Name}, written)
	require.Equal(t, written, files.writes)
	for _, record := range review.Files[2:] {
		require.NotContains(t, files.MemFS, record.Name)
	}
}

func TestApplyRecordsRejectsUnreadableProjectAndInvalidThread(t *testing.T) {
	files, review := reviewedCommentRecords(t)
	delete(files.MemFS, "gantry.yaml")
	written, err := ApplyRecords(files, review)
	require.ErrorIs(t, err, project.ErrNoProject)
	require.Empty(t, written)
	require.Empty(t, files.writes)
	files, review = reviewedCommentRecords(t)
	review.Defects[0].Thread.Source = "invalid"
	written, err = ApplyRecords(files, review)
	require.ErrorContains(t, err, "source identity")
	require.Empty(t, written)
	require.Empty(t, files.writes)
}
