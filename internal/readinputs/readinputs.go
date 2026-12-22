// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package readinputs captures bounded, memoized source observations. A caller
// must Seal its view before treating its observations as a stable read set.
package readinputs

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const (
	maximumFileBytes        = 8 << 20
	maximumTotalBytes       = 64 << 20
	maximumObservations     = 4096
	maximumDirectoryEntries = 16384
)

// Entry is one discovered portable name and its filesystem kind.
type Entry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Type uint32 `json:"type"`
}

// Observation describes captured file bytes, directory membership or absence.
type Observation struct {
	Path     string    `json:"path"`
	Kind     string    `json:"kind"`
	Digest   string    `json:"digest,omitempty"`
	Bytes    int64     `json:"bytes"`
	Limit    int64     `json:"limit,omitempty"`
	Entries  []Entry   `json:"entries,omitempty"`
	Metadata *Metadata `json:"metadata,omitempty"`
}

// Snapshot is a copied read set. Version does not change ruling edit versions.
type Snapshot struct {
	Version      int           `json:"version"`
	Observations []Observation `json:"observations"`
}

// Error retains a refusal's input and original cause. Fix the input and retry.
type Error struct {
	Path, Reason string
	Cause        error
}

func (e *Error) Error() string {
	detail := ""
	if e.Cause != nil {
		detail = ": " + causeText(e.Cause)
	}
	return fmt.Sprintf("Could not qualify input %q: %s%s; fix this input and retry", e.Path, e.Reason, detail)
}

func causeText(err error) string {
	switch cause := err.(type) {
	case *Error:
		return cause.Error()
	case *fs.PathError:
		return causeText(cause.Err)
	case interface{ Unwrap() []error }:
		parts := []string{}
		for _, child := range cause.Unwrap() {
			parts = append(parts, causeText(child))
		}
		return strings.Join(parts, "; ")
	case interface{ Unwrap() error }:
		if nested := cause.Unwrap(); nested != nil {
			return causeText(nested)
		}
		return err.Error()
	default:
		return err.Error()
	}
}

// Unwrap exposes the original provider error without replacing its cause.
func (e *Error) Unwrap() error { return e.Cause }

// A joined read/close failure is optional absence only when every cause is
// absence. errors.Is alone would hide a simultaneous provider failure.
func isMissing(err error) bool {
	switch cause := err.(type) {
	case interface{ Unwrap() []error }:
		children := cause.Unwrap()
		for _, child := range children {
			if !isMissing(child) {
				return false
			}
		}
		return len(children) > 0
	case interface{ Unwrap() error }:
		if nested := cause.Unwrap(); nested != nil {
			return isMissing(nested)
		}
	}
	return errors.Is(err, fs.ErrNotExist)
}

type captured struct {
	observation Observation
	data        []byte
	entries     []fs.DirEntry
	err         error
	info        *metadataInfo
}

// View memoizes reads from one logical filesystem; it does not own that FS.
// Unsupported operations refuse sealing rather than silently omit dependencies.
type View struct {
	base    fs.FS
	inputs  map[string]captured
	bytes   int64
	entries int
	fault   error
}

// New creates one synchronous read view: 8 MiB/file, 64 MiB captured file
// bytes, 4096 observations, 16384 directory entries total and 1024-byte paths.
// Provider writes are never exposed. Do not share a view between requests.
func New(base fs.FS) *View { return &View{base: base, inputs: map[string]captured{}} }

func (v *View) refuse(name, reason string, cause error) error {
	err := &Error{Path: name, Reason: reason, Cause: cause}
	if v.fault == nil {
		v.fault = err
	}
	return err
}

func (v *View) validate(name string) error {
	if v.fault != nil {
		return v.fault
	}
	if v.base == nil || !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) || len(name) > 1024 {
		return v.refuse(name, "unsupported provider or portable relative path", fs.ErrInvalid)
	}
	return nil
}

// Open refuses generic untracked streaming reads. Use ReadPrefix for bounded
// evidence reads; returning the underlying file here would falsely seal them.
func (v *View) Open(name string) (fs.File, error) {
	return nil, v.refuse(name, "streaming reads are not supported by this observation layer", fs.ErrInvalid)
}

func readFile(base fs.FS, name string) (data []byte, err error) {
	file, err := base.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closed := file.Close(); closed != nil {
			err = errors.Join(err, closed)
		}
	}()
	data, err = io.ReadAll(io.LimitReader(file, maximumFileBytes+1))
	if err == nil && len(data) > maximumFileBytes {
		return nil, &Error{Path: name, Reason: "file exceeds the byte limit"}
	}
	return data, err
}

func (v *View) retain(key string, value captured) error {
	if len(v.inputs) >= maximumObservations || v.bytes+int64(len(value.data)) > maximumTotalBytes {
		return v.refuse(value.observation.Path, "read set exceeds the observation or byte limit", nil)
	}
	if v.entries+len(value.observation.Entries) > maximumDirectoryEntries {
		return v.refuse(value.observation.Path, "read set exceeds the directory entry limit", nil)
	}
	v.inputs[key] = value
	v.bytes += int64(len(value.data))
	v.entries += len(value.observation.Entries)
	return nil
}

// ReadFile returns copied captured bytes. Optional absence is captured too.
func (v *View) ReadFile(name string) ([]byte, error) {
	if err := v.validate(name); err != nil {
		return nil, err
	}
	key := "file:" + name
	if value, ok := v.inputs[key]; ok {
		return slices.Clone(value.data), value.err
	}
	data, err := readFile(v.base, name)
	value := captured{observation: Observation{Path: name, Kind: "file"}, data: data, err: err}
	if err != nil {
		if !isMissing(err) {
			return nil, v.refuse(name, "file could not be read completely", err)
		}
		value.observation.Kind = "missing"
	} else {
		if stable := v.consistentBytes(name, data, true); stable != nil {
			return nil, stable
		}
		value.observation.Bytes = int64(len(data))
		value.observation.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	if retained := v.retain(key, value); retained != nil {
		return nil, retained
	}
	return slices.Clone(data), err
}

func readDirectory(base fs.FS, name string) (entries []fs.DirEntry, err error) {
	if provider, ok := base.(fs.ReadDirFS); ok {
		return provider.ReadDir(name)
	}
	file, err := base.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closed := file.Close(); closed != nil {
			err = errors.Join(err, closed)
		}
	}()
	reader, ok := file.(fs.ReadDirFile)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	return reader.ReadDir(-1)
}

func directory(base fs.FS, name string) ([]Entry, error) {
	entries, err := readDirectory(base, name)
	if err != nil {
		return nil, err
	}
	if len(entries) > maximumDirectoryEntries {
		return nil, &Error{Path: name, Reason: "directory exceeds the entry limit"}
	}
	values := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if !fs.ValidPath(entry.Name()) || entry.Name() == "." || strings.ContainsAny(entry.Name(), `\/:`) || len(path.Join(name, entry.Name())) > 1024 {
			return nil, &Error{Path: name, Reason: "directory has an unsupported portable entry name"}
		}
		kind := "file"
		if entry.IsDir() {
			kind = "directory"
		} else if entry.Type() != 0 {
			kind = "other"
		}
		values = append(values, Entry{Name: entry.Name(), Kind: kind, Type: uint32(entry.Type())})
	}
	slices.SortFunc(values, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return values, nil
}

type capturedEntry struct {
	entry Entry
	view  *View
	path  string
}

func (e capturedEntry) Name() string      { return e.entry.Name }
func (e capturedEntry) IsDir() bool       { return e.entry.Kind == "directory" }
func (e capturedEntry) Type() fs.FileMode { return fs.FileMode(e.entry.Type) }
func (e capturedEntry) Info() (fs.FileInfo, error) {
	if e.Type()&fs.ModeSymlink != 0 {
		return nil, e.view.refuse(e.path, "symbolic-link entry metadata is unsupported; use a no-symlink source snapshot", fs.ErrInvalid)
	}
	return e.view.Stat(e.path)
}

// ReadDir captures the whole membership, including an empty or absent folder.
func (v *View) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := v.validate(name); err != nil {
		return nil, err
	}
	key := "directory:" + name
	if value, ok := v.inputs[key]; ok {
		return slices.Clone(value.entries), value.err
	}
	values, err := directory(v.base, name)
	entries := make([]fs.DirEntry, 0, len(values))
	for _, entry := range values {
		entries = append(entries, capturedEntry{entry: entry, view: v, path: path.Join(name, entry.Name)})
	}
	value := captured{observation: Observation{Path: name, Kind: "directory", Entries: values}, entries: entries, err: err}
	if err != nil {
		if !isMissing(err) {
			return nil, v.refuse(name, "directory could not be read completely", err)
		}
		value.observation.Kind = "missing"
	}
	if retained := v.retain(key, value); retained != nil {
		return nil, retained
	}
	return slices.Clone(entries), err
}

// Seal revalidates every captured observation and returns a deep copy. It is
// optimistic validation, not a transaction over an arbitrary mutable provider.
func (v *View) Seal() (Snapshot, error) {
	if v.fault != nil {
		return Snapshot{}, v.fault
	}
	keys := make([]string, 0, len(v.inputs))
	for key := range v.inputs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	result := Snapshot{Version: 1, Observations: []Observation{}}
	for _, key := range keys {
		value := v.inputs[key]
		var err error
		matches := false
		switch {
		case strings.HasPrefix(key, "file:"):
			var data []byte
			data, err = readFile(v.base, value.observation.Path)
			matches = err == nil && bytes.Equal(data, value.data)
		case strings.HasPrefix(key, "prefix:"):
			var data []byte
			data, err = readPrefix(v.base, value.observation.Path, value.observation.Limit)
			matches = err == nil && bytes.Equal(data, value.data)
		case strings.HasPrefix(key, "stat:"):
			var info fs.FileInfo
			info, err = stat(v.base, value.observation.Path)
			matches = err == nil && value.info != nil && value.info.matches(info)
		default:
			var entries []Entry
			entries, err = directory(v.base, value.observation.Path)
			matches = err == nil && slices.Equal(entries, value.observation.Entries)
		}
		if value.observation.Kind == "missing" {
			matches = isMissing(err)
		}
		if !matches {
			return Snapshot{}, v.refuse(value.observation.Path, "source changed during the read", err)
		}
		observation := value.observation
		observation.Entries = slices.Clone(observation.Entries)
		if observation.Metadata != nil {
			metadata := *observation.Metadata
			observation.Metadata = &metadata
		}
		result.Observations = append(result.Observations, observation)
	}
	slices.SortFunc(result.Observations, func(a, b Observation) int {
		if order := strings.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		if order := strings.Compare(a.Kind, b.Kind); order != 0 {
			return order
		}
		if a.Limit < b.Limit {
			return -1
		}
		if a.Limit > b.Limit {
			return 1
		}
		return 0
	})
	result.Observations = slices.CompactFunc(result.Observations, func(a, b Observation) bool {
		return a.Kind == "missing" && b.Kind == "missing" && a.Path == b.Path
	})
	return result, nil
}
