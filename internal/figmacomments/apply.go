// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"fmt"
	"io/fs"
	"reflect"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// RecordFS supplies a project view and an atomic create operation that refuses
// to replace an existing file, including a symlink or a concurrent writer.
type RecordFS interface {
	fs.FS
	CreateFile(name string, data []byte) error
}

// ApplyRecords revalidates the reviewed plan against the current project and
// creates records in dependency order. It returns precisely the files whose
// creation succeeded, even when a later write fails. Existing files are never
// replaced; callers must review the current project again after a failure.
func ApplyRecords(fsys RecordFS, reviewed PreparedRecords) ([]string, error) {
	current, findings, err := project.Load(fsys)
	if err != nil {
		return nil, fmt.Errorf("reload the project before importing comments: %w", err)
	}
	for _, finding := range findings {
		if finding.Severity == diag.Error {
			return nil, &PlanError{Reason: fmt.Sprintf("Project records do not load cleanly (%s in %s); correct them and preview again", finding.Rule, finding.File)}
		}
	}
	if current == nil {
		return nil, &PlanError{Reason: "The project has no readable configuration; correct it and preview again"}
	}
	threads := make([]Thread, len(reviewed.Defects))
	for index, entry := range reviewed.Defects {
		threads[index] = entry.Thread
	}
	prepared, err := PrepareRecords(current, threads)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(prepared, reviewed) {
		return nil, &PlanError{Reason: "The reviewed comment import no longer matches the current project; preview again"}
	}
	var written []string
	for _, file := range prepared.Files {
		if err := fsys.CreateFile(file.Name, file.Data); err != nil {
			return written, fmt.Errorf("create %s: %w; inspect the completed files and preview the remaining comments again", file.Name, err)
		}
		written = append(written, file.Name)
	}
	return written, nil
}
