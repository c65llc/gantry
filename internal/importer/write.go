// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package importer

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/project"
)

type overlay struct {
	fs.FS
	files project.MemFS
}

func (o overlay) Open(name string) (fs.File, error) {
	f, err := o.files.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return o.FS.Open(name)
	}
	return f, err
}

func (o overlay) ReadDir(name string) ([]fs.DirEntry, error) {
	base, berr := fs.ReadDir(o.FS, name)
	if berr != nil && !errors.Is(berr, fs.ErrNotExist) {
		return nil, berr
	}
	extra, eerr := fs.ReadDir(o.files, name)
	if eerr != nil && !errors.Is(eerr, fs.ErrNotExist) {
		return nil, eerr
	}
	if berr != nil && eerr != nil {
		return nil, berr
	}
	byName := map[string]fs.DirEntry{}
	for _, e := range base {
		byName[e.Name()] = e
	}
	for _, e := range extra {
		byName[e.Name()] = e
	}
	out := make([]fs.DirEntry, 0, len(byName))
	for _, key := range slices.Sorted(maps.Keys(byName)) {
		out = append(out, byName[key])
	}
	return out, nil
}

type snapshot struct {
	exists bool
	data   []byte
}

// Migration holds the bytes validated in Prepare and their originals.
type Migration struct {
	patch  overlay
	old    map[string]snapshot
	stubs  []string
	report Report
}

// Report gives the prepared migration’s coverage and baseline counts.
func (m *Migration) Report() Report { return m.report }

func (m *Migration) stage(file string, data []byte, overwrite bool) error {
	original, err := snapshotFile(m.patch.FS, file)
	if err != nil {
		return err
	}
	if original.exists && !overwrite && !bytes.Equal(original.data, data) {
		return fmt.Errorf("import would overwrite %s", file)
	}
	m.old[file] = original
	m.patch.files[file] = data
	return nil
}

func snapshotFile(fsys fs.FS, file string) (snapshot, error) {
	data, err := fs.ReadFile(fsys, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return snapshot{}, nil
	case err != nil:
		return snapshot{}, err
	default:
		return snapshot{exists: true, data: data}, nil
	}
}

// Apply checks the original bytes again, writes stubs last, and rolls back
// completed writes if a later file fails.
func (m *Migration) Apply(fsys project.WriteFS) error {
	order := slices.Sorted(maps.Keys(m.patch.files))
	isStub := map[string]bool{}
	for _, file := range m.stubs {
		isStub[file] = true
	}
	order = append(slices.DeleteFunc(order, func(file string) bool { return isStub[file] }), m.stubs...)
	for _, file := range order {
		have, err := snapshotFile(fsys, file)
		old := m.old[file]
		if err != nil {
			return err
		}
		if have.exists != old.exists || !bytes.Equal(have.data, old.data) {
			return fmt.Errorf("%s changed after the migration was prepared", file)
		}
	}
	var written []string
	for _, file := range order {
		if old := m.old[file]; old.exists && bytes.Equal(old.data, m.patch.files[file]) {
			continue
		}
		if err := fsys.WriteFile(file, m.patch.files[file]); err != nil {
			return errors.Join(err, m.rollback(fsys, written))
		}
		written = append(written, file)
	}
	return nil
}

func (m *Migration) rollback(fsys project.WriteFS, files []string) error {
	var errs []error
	for _, file := range slices.Backward(files) {
		var err error
		if old := m.old[file]; old.exists {
			err = fsys.WriteFile(file, old.data)
		} else {
			err = fsys.Remove(file)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to restore %s: %w", file, err))
		}
	}
	return errors.Join(errs...)
}

func relative(source, dest string) string {
	dir, rest := strings.Split(path.Dir(source), "/"), strings.Split(dest, "/")
	if path.Dir(source) == "." {
		return dest
	}
	for len(dir) > 0 && len(rest) > 0 && dir[0] == rest[0] {
		dir, rest = dir[1:], rest[1:]
	}
	return strings.Join(append(slices.Repeat([]string{".."}, len(dir)), rest...), "/")
}
