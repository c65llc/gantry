// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package core is Gantry's public, pure API: every function takes a
// project as Files, a map from project-relative slash path to contents,
// and returns values that marshal to JSON with lowerCamelCase field names,
// lists and maps never null. The field names are part of the API: the
// WebAssembly bundle and the web app read them. core never touches the
// operating system, so it compiles to js/wasm.
//
// Every function returns ErrInvalidPath for a key that is not a
// project-relative slash path and ErrNoProject when Files has no
// gantry.yaml.
package core

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// Files is a project: file contents keyed by project-relative slash path,
// such as "gantry.yaml" or "docs/adr/0001.md".
type Files map[string]string

// The errors core returns, each wrapped with the name it is about. Test
// for them with errors.Is.
var (
	// ErrNoProject: Files has no gantry.yaml.
	ErrNoProject = project.ErrNoProject
	// ErrInvalidPath: a key of Files is not a project-relative slash path.
	ErrInvalidPath = errors.New("file name must be a project-relative path written with /")
	// ErrNotLoaded: the project did not load cleanly enough for the
	// operation. Lint reports why.
	ErrNotLoaded = errors.New("the project has load errors; fix the errors lint reports, then retry")
	// ErrUnknownRecord: no record has the ID asked for.
	ErrUnknownRecord = errors.New("unknown record")
)

// validName reports whether name is a project-relative slash path: no
// leading or trailing slash, no "." or ".." element, no backslash and no
// drive colon.
func validName(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, `\`) {
		return false
	}
	return len(name) < 2 || name[1] != ':'
}

// load checks f's names and loads it as a project. p is nil when
// gantry.yaml does not parse; ds then says why.
func load(f Files) (project.MemFS, *project.Project, []diag.Diagnostic, error) {
	fsys := project.MemFS{}
	for name, data := range f {
		if !validName(name) {
			return nil, nil, nil, fmt.Errorf("%w: %q", ErrInvalidPath, name)
		}
		fsys[name] = []byte(data)
	}
	p, ds, err := project.Load(fsys)
	return fsys, p, ds, err
}

// loadClean is load, refusing a project with any load error, as the CLI's
// generate does: generating from a partly read project would drop the
// outputs of whatever was not read.
func loadClean(f Files) (project.MemFS, *project.Project, error) {
	fsys, p, ds, err := load(f)
	if err != nil {
		return nil, nil, err
	}
	if p == nil || hasErrors(ds) {
		return nil, nil, ErrNotLoaded
	}
	return fsys, p, nil
}

func hasErrors(ds []diag.Diagnostic) bool {
	return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Error })
}
