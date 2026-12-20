// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package osfs is the one package under internal/ that touches the operating
// system. Dir is a writable file system over a directory, built on os.Root, so the
// operating system itself keeps every read, write and removal inside the
// directory: a symbolic link that leads outside it, or any absolute link, is
// refused, never followed.
package osfs

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/project"
)

// Dir is an open directory tree. Create one with Open and Close it when done.
type Dir struct {
	root *os.Root
	fsys fs.FS
}

// Open opens the directory at root.
func Open(root string) (*Dir, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &Dir{root: r, fsys: r.FS()}, nil
}

// Close releases the directory.
func (d *Dir) Close() error { return d.root.Close() }

// Root is the directory's path, as Open was given it.
func (d *Dir) Root() string { return d.root.Name() }

// Open opens name for reading. A name that is not a valid slash path, or
// that resolves outside the directory through a symbolic link, is refused.
func (d *Dir) Open(name string) (fs.File, error) { return d.fsys.Open(name) }

// Stat describes name without opening it, so a pipe or device can be told
// from a file before anything blocks on it. A link out of the directory is
// refused as Open refuses it.
func (d *Dir) Stat(name string) (fs.FileInfo, error) { return fs.Stat(d.fsys, name) }

// Lstat describes name without following its final symbolic link.
func (d *Dir) Lstat(name string) (fs.FileInfo, error) { return fs.Lstat(d.fsys, name) }

// ReadLink returns the target of a symbolic link without opening it.
func (d *Dir) ReadLink(name string) (string, error) { return fs.ReadLink(d.fsys, name) }

// OpenRegular opens name for reading without blocking, so a pipe swapped in
// for a file cannot hold the caller: the open returns at once, and the
// caller checks the handle's own Stat before reading. Links are resolved
// inside the directory only.
func (d *Dir) OpenRegular(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return d.root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|nonblock, 0)
}

// InGitDir reports whether name is, or lies under, the project's own .git
// (a directory, or the file a linked work tree has), by identity rather than
// by name, so a spelling the operating system resolves to it (a short name,
// a trailing dot, a link) is caught. The .git sought is the first one at the
// directory or at an ancestor of it.
func (d *Dir) InGitDir(name string) (bool, error) {
	if !fs.ValidPath(name) {
		return false, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	var gits []fs.FileInfo
	for dir := d.root.Name(); ; {
		if info, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			gits = append(gits, info)
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if len(gits) == 0 {
		return false, nil
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		info, err := d.root.Stat(filepath.FromSlash(strings.Join(parts[:i+1], "/")))
		if err != nil {
			return false, err
		}
		if os.SameFile(info, gits[0]) {
			return true, nil
		}
	}
	return false, nil
}

// maxLinks is the most symbolic links ResolvePath follows.
const maxLinks = 40

// ResolvePath is name's location after every symbolic link in it is
// followed, as a slash path relative to the directory. A link that leads
// outside the directory is an error, as for Open.
func (d *Dir) ResolvePath(name string) (string, error) {
	if !fs.ValidPath(name) {
		return "", &fs.PathError{Op: "resolve", Path: name, Err: fs.ErrInvalid}
	}
	links := 0
	for {
		parts := strings.Split(name, "/")
		changed := false
		for i := range parts {
			cur := strings.Join(parts[:i+1], "/")
			info, err := d.root.Lstat(filepath.FromSlash(cur))
			if err != nil {
				return "", err
			}
			if info.Mode()&fs.ModeSymlink == 0 {
				continue
			}
			if links++; links > maxLinks {
				return "", &fs.PathError{Op: "resolve", Path: name, Err: errors.New("too many links")}
			}
			target, err := d.root.Readlink(filepath.FromSlash(cur))
			if err != nil {
				return "", err
			}
			target = filepath.ToSlash(target)
			if strings.HasPrefix(target, "/") {
				return "", &fs.PathError{Op: "resolve", Path: name, Err: fs.ErrInvalid}
			}
			next := path.Join(path.Dir(cur), target)
			if next == ".." || strings.HasPrefix(next, "../") {
				return "", &fs.PathError{Op: "resolve", Path: name, Err: fs.ErrInvalid}
			}
			name = path.Join(append([]string{next}, parts[i+1:]...)...)
			changed = true
			break
		}
		if !changed {
			return name, nil
		}
	}
}

// WriteFile writes data to name with mode 0644, creating parent directories.
// The write is atomic: data goes to a temporary file in the same directory,
// which is then renamed over name. A symbolic link at name is replaced, not
// followed.
func (d *Dir) WriteFile(name string, data []byte) error {
	return d.installFile(name, data, d.root.Rename)
}

// CreateFile atomically installs a regular file only when name is absent.
// Concurrent writers and existing symbolic links are never overwritten.
func (d *Dir) CreateFile(name string, data []byte) error {
	return d.installFile(name, data, d.root.Link)
}

// installFile stages the complete contents before the final filesystem operation.
func (d *Dir) installFile(name string, data []byte, install func(string, string) error) error {
	if err := check("write", name); err != nil {
		return err
	}
	dir := path.Dir(name)
	if dir != "." {
		if err := d.root.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: project directories are ordinary source directories
			return err
		}
	}
	tmp := path.Join(dir, "."+path.Base(name)+".tmp-"+rand.Text())
	f, err := d.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	err = errors.Join(werr, f.Close())
	if err == nil {
		err = d.root.Chmod(tmp, 0o644) //nolint:gosec // G302: project files are ordinary, world-readable source files
	}
	if err == nil {
		err = install(tmp, name)
	}
	// A link installation retains the temporary name; a rename consumes it.
	_ = d.root.Remove(tmp)
	return err
}

// Remove removes the file at name. A missing file is not an error, nor is
// a name under a file, on every OS; a directory is. A symbolic link is removed itself, never followed.
func (d *Dir) Remove(name string) error {
	if err := check("remove", name); err != nil {
		return err
	}
	fi, err := d.root.Lstat(name)
	// Under a file nothing can exist: Unix says ENOTDIR, Windows not-exist.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return &fs.PathError{Op: "remove", Path: name, Err: errors.New("is a directory")}
	}
	return d.root.Remove(name)
}

// RemoveEmptyDir removes the directory at name when it has no entries. A
// missing name, a directory with entries, or anything that is not a
// directory (a symbolic link included, which is never followed) is left,
// and is not an error.
func (d *Dir) RemoveEmptyDir(name string) error {
	if err := check("remove", name); err != nil {
		return err
	}
	fi, err := d.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return nil
	}
	entries, err := fs.ReadDir(d.fsys, name)
	if err != nil || len(entries) > 0 {
		return err
	}
	return d.root.Remove(name)
}

// check refuses a name that is not a valid slash path (absolute, or with a
// ".." segment), is ".", contains a backslash, or on Windows contains a
// colon (a drive letter or an alternate data stream).
func check(op, name string) error {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, `\`) ||
		(runtime.GOOS == "windows" && strings.Contains(name, ":")) {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	return nil
}

// FindRoot walks up from start to the first directory holding a gantry.yaml
// file and returns it. It returns project.ErrNoProject when it reaches the
// file system root without finding one. A start that does not exist, or is
// not a directory, is an error on every OS.
func FindRoot(start string) (string, error) {
	fi, err := os.Stat(start)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a directory", start)
	}
	dir, err := abs(start)
	if err != nil {
		return "", err
	}
	for {
		fi, err := os.Stat(filepath.Join(dir, config.FileName))
		switch {
		case err == nil && !fi.IsDir():
			return dir, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return "", fmt.Errorf("looking for %s: %w", config.FileName, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", project.ErrNoProject
		}
		dir = parent
	}
}

// abs is filepath.Abs. It fails only when the working directory cannot be
// read, which tests cannot arrange, so they replace it.
var abs = filepath.Abs

// ProjectFile finds the Gantry project holding file, a path an agent's hook
// reported: absolute, or relative to cwd. The project is the one holding
// file's directory, else the one holding cwd. It returns the project root and
// file's slash path relative to it; ok is false when there is no such project
// or file is not inside it. Symbolic links are resolved when the plain paths
// do not match.
func ProjectFile(cwd, file string) (root, rel string, ok bool) {
	file = filepath.FromSlash(file)
	if !filepath.IsAbs(file) {
		file = filepath.Join(cwd, file)
	}
	file, err := abs(file)
	if err != nil {
		return "", "", false
	}
	if root, err = FindRoot(filepath.Dir(file)); err != nil {
		if root, err = FindRoot(cwd); err != nil {
			return "", "", false
		}
	}
	rel, ok = within(root, file)
	return root, rel, ok
}

// foldCase is whether paths that differ only in case name the same file, as
// they do by default on Windows and macOS.
var foldCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// within returns file's slash path relative to root, and whether it lies
// inside root. Where foldCase is set, root and file may differ in case.
// Symbolic links in either are resolved when the plain paths do not match.
func within(root, file string) (string, bool) {
	if rel, ok := inside(root, file); ok {
		return rel, true
	}
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	f, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", false
	}
	return inside(r, f)
}

// inside is within without resolving symbolic links.
func inside(root, file string) (string, bool) {
	rel, err := filepath.Rel(root, file)
	rel = filepath.ToSlash(rel)
	if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../") {
		return rel, true
	}
	if !foldCase {
		return "", false
	}
	root, file = filepath.Clean(root), filepath.Clean(file)
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	if len(file) <= len(root) || !strings.EqualFold(file[:len(root)], root) {
		return "", false
	}
	return filepath.ToSlash(file[len(root):]), true
}
