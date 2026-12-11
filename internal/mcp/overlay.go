// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/project"
)

// overlay is the project as a write would leave it: base with files
// replaced or added, and nothing written. A preview lints it, so the
// findings it reports are exactly those the write would.
type overlay struct {
	base  fs.FS
	files project.MemFS
}

func (o overlay) Open(name string) (fs.File, error) {
	if _, ok := o.files[name]; ok {
		return o.files.Open(name)
	}
	return o.base.Open(name)
}

// ReadDir lists base's entries for name with the overlay's files in it
// added, so a new flow file is found where the loader looks.
func (o overlay) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(o.base, name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	found := err == nil
	for file := range o.files {
		if path.Dir(file) != name {
			continue
		}
		found = true
		base := path.Base(file)
		if slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == base }) {
			continue
		}
		info, _ := fs.Stat(o.files, file) // the file is in o.files, so Stat cannot fail
		entries = append(entries, fs.FileInfoToDirEntry(info))
	}
	if !found {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

// WriteFile records a write in the overlay, leaving base alone, so a
// preview can run the same code a write does.
func (o overlay) WriteFile(name string, data []byte) error { return o.files.WriteFile(name, data) }

// errPreviewRemove is what a preview returns for a removal, which no write
// tool makes.
var errPreviewRemove = errors.New("a preview cannot remove files")

// Remove and RemoveEmptyDir are refused: no write tool removes a file.
func (o overlay) Remove(string) error { return errPreviewRemove }

func (o overlay) RemoveEmptyDir(string) error { return errPreviewRemove }

var _ project.WriteFS = overlay{}

// Root is base's folder when base knows it, as the project's own folder
// does, so that a base gantry.yaml's extends names by a relative path is
// found from a preview too; "" otherwise.
func (o overlay) Root() string {
	if r, ok := o.base.(interface{ Root() string }); ok {
		return r.Root()
	}
	return ""
}
