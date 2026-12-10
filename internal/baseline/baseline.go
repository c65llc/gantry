// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package baseline records the lint findings of an existing backlog, so that
// a project can adopt Gantry with CI blocking only new violations. A finding
// is identified by its rule, file, path and optional rule-specific subject,
// independent of line numbers and message wording.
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

// Entry is one baselined finding, with its message kept for readers.
type Entry struct {
	Rule    string `json:"rule"`
	File    string `json:"file"`
	Path    string `json:"path"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

// document is the file's JSON.
type document struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Key identifies a finding within a baseline.
type Key struct {
	Rule, File, Path, Subject string
}

// Key returns the entry's identity.
func (e Entry) Key() Key {
	return Key{Rule: e.Rule, File: e.File, Path: e.Path, Subject: e.Subject}
}

// legacySubject recovers identity from the original message formats for
// baselines written before explicit subjects existed.
func legacySubject(e Entry) string {
	switch e.Rule {
	case "ref-unresolved":
		ref, _, ok := strings.Cut(e.Message, " does not resolve: ")
		if ok && strings.HasPrefix(ref, "@") {
			return ref
		}
	case "ruling-retired-referenced":
		message, prefixed := strings.CutPrefix(e.Message, "cites ruling ")
		id, _, ok := strings.Cut(message, ", which is ")
		if prefixed && ok {
			return id
		}
	case "ruling-cell-blank":
		if e.Path == "cells" {
			message, prefixed := strings.CutPrefix(e.Message, "no cell for ")
			platform, _, ok := strings.Cut(message, "; ")
			if prefixed && ok {
				return "cells." + platform
			}
		}
	case "sibling-unchecked":
		_, refs, _ := strings.Cut(e.Message, " ")
		switch {
		case strings.HasPrefix(refs, "@screen refs unchecked "), strings.HasPrefix(refs, "@screen/@widget refs unchecked "):
			return "starboard"
		case strings.HasPrefix(refs, "@component/@token refs unchecked "):
			return "airframe"
		}
	}
	return ""
}

// entryOf records d's identity and message.
func entryOf(d diag.Diagnostic) Entry {
	return Entry{Rule: d.Rule, File: d.File, Path: d.Path, Subject: d.Subject, Message: d.Message}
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
	for i, e := range doc.Entries {
		if e.Subject == "" {
			doc.Entries[i].Subject = legacySubject(e)
		}
	}
	return doc.Entries, nil
}

// Apply drops the findings that b records and returns the rest, in order,
// with how many it dropped.
func Apply(ds []diag.Diagnostic, b []Entry) (kept []diag.Diagnostic, suppressed int) {
	known := make(map[Key]bool, len(b))
	for _, e := range b {
		known[e.Key()] = true
	}
	for _, d := range ds {
		if known[entryOf(d).Key()] {
			suppressed++
			continue
		}
		kept = append(kept, d)
	}
	return kept, suppressed
}

// Encode is the baseline file for ds: entries sorted by file, path, rule and
// subject, with one entry per key, in indented JSON with LF and a final newline.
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
			strings.Compare(a.Subject, b.Subject),
			strings.Compare(a.Message, b.Message),
		)
	})
	entries = slices.CompactFunc(entries, func(a, b Entry) bool { return a.Key() == b.Key() })
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(document{Version: version, Entries: entries}) // a buffer does not fail
	return buf.Bytes()
}
