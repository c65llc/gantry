// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package sketchref

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// ReadFile reads a regular project-relative Sketch document through the
// supplied project filesystem. It refuses symbolic-link components and
// bounds the read before passing the bytes to the archive decoder.
func ReadFile(fsys fs.FS, name string) (Inventory, error) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || !strings.HasSuffix(strings.ToLower(name), ".sketch") {
		return Inventory{}, &Error{Problem: "invalid project-relative Sketch document path"}
	}
	parent := "."
	parts := strings.Split(name, "/")
	for index, part := range parts {
		entries, err := fs.ReadDir(fsys, parent)
		if err != nil {
			return Inventory{}, &Error{Problem: fmt.Sprintf("could not inspect %s", name), Cause: err}
		}
		found := false
		for _, entry := range entries {
			if entry.Name() != part {
				continue
			}
			found = true
			if entry.Type()&fs.ModeSymlink != 0 {
				return Inventory{}, &Error{Problem: fmt.Sprintf("Sketch document path %s contains a symlink", name)}
			}
			if index == len(parts)-1 && !entry.Type().IsRegular() || index < len(parts)-1 && !entry.IsDir() {
				return Inventory{}, &Error{Problem: fmt.Sprintf("Sketch document path %s is not a regular file", name)}
			}
			break
		}
		if !found {
			return Inventory{}, &Error{Problem: fmt.Sprintf("could not find %s", name), Cause: fs.ErrNotExist}
		}
		parent = path.Join(parent, part)
	}
	file, err := fsys.Open(name)
	if err != nil {
		return Inventory{}, &Error{Problem: fmt.Sprintf("could not open %s", name), Cause: err}
	}
	data, readError := io.ReadAll(io.LimitReader(file, archiveLimit+1))
	if err = errors.Join(readError, file.Close()); err != nil {
		return Inventory{}, &Error{Problem: fmt.Sprintf("could not read %s", name), Cause: err}
	}
	return ReadFrames(data)
}
