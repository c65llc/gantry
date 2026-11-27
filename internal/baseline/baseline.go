// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package baseline records the lint findings of an existing backlog, so that
// a project can adopt Gantry with CI blocking only new violations. A finding
// is identified by its rule, file, path and message, never its line, so
// moving code does not churn the file.
package baseline

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
)

// File is where the baseline lives, relative to the project root.
const File = ".gantry/lint.baseline.json"

// version is the baseline file's format version.
const version = 1

// Entry is one baselined finding. All four fields are its identity.
type Entry struct {
	Rule    string `json:"rule"`
	File    string `json:"file"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

// document is the file's JSON.
type document struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// entryOf is the identity of d.
func entryOf(d diag.Diagnostic) Entry {
	return Entry{Rule: d.Rule, File: d.File, Path: d.Path, Message: d.Message}
}

// Load reads the baseline from fsys. A missing file is an empty baseline.
func Load(fsys fs.FS) ([]Entry, error) {
	data, err := fs.ReadFile(fsys, File)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	if doc.Version != version {
		return nil, fmt.Errorf("%s: unsupported version %d", File, doc.Version)
	}
	return doc.Entries, nil
}

// Apply drops the findings that b records and returns the rest, in order,
// with how many it dropped.
func Apply(ds []diag.Diagnostic, b []Entry) (kept []diag.Diagnostic, suppressed int) {
	known := make(map[Entry]bool, len(b))
	for _, e := range b {
		known[e] = true
	}
	for _, d := range ds {
		if known[entryOf(d)] {
			suppressed++
			continue
		}
		kept = append(kept, d)
	}
	return kept, suppressed
}

// Encode is the baseline file for ds: entries sorted by file, path, rule and
// message, without duplicates, in indented JSON with LF and a final newline.
func Encode(ds []diag.Diagnostic) []byte {
	entries := make([]Entry, 0, len(ds))
	for _, d := range ds {
		entries = append(entries, entryOf(d))
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(
			strings.Compare(a.File, b.File),
			strings.Compare(a.Path, b.Path),
			strings.Compare(a.Rule, b.Rule),
			strings.Compare(a.Message, b.Message),
		)
	})
	entries = slices.Compact(entries)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(document{Version: version, Entries: entries}) // a buffer does not fail
	return buf.Bytes()
}
