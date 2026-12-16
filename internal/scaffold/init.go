// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/project"
)

// The errors Init returns. Test for them with errors.Is.
var (
	// ErrProjectExists: the folder already has a gantry.yaml.
	ErrProjectExists = errors.New(config.FileName + " already exists; init does not overwrite a project")
	// ErrInvalidProfile: the profile is not a valid gantry.yaml.
	ErrInvalidProfile = errors.New("the profile is not a valid " + config.FileName)
	// ErrInitLoad: the new project does not load, so its pages cannot be generated.
	ErrInitLoad = errors.New("the new project does not load")
)

// InitFile is one file of a new project, in the order init writes it.
type InitFile struct {
	Name string
	Data []byte
}

// Init plans a new project in have, the folder as it is now: gantry.yaml
// from the profile src, a .gitkeep for each kind of record that lacks one,
// and the .gitattributes lines the folder is missing (kept lines stay, in
// order). It reads have and writes nothing; the caller writes the files in
// order, then writes InitPages of the result. Errors wrap ErrProjectExists
// or ErrInvalidProfile.
//
// Example: files, err := scaffold.Init(project.MemFS{}, profileBytes)
func Init(have fs.FS, src []byte) ([]InitFile, error) {
	if _, err := fs.Stat(have, config.FileName); err == nil {
		return nil, ErrProjectExists
	}
	formatted, err := format.File(config.FileName, src, nil)
	cfg, _ := config.Load(src)
	if err != nil || cfg == nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
	}
	content := path.Clean(cfg.Content)
	out := []InitFile{{config.FileName, formatted}}
	for _, d := range []string{"rulings", "defects", "primers", "passes"} {
		keep := path.Join(content, d, ".gitkeep")
		if _, err := fs.Stat(have, keep); err != nil {
			out = append(out, InitFile{keep, nil})
		}
	}
	if lines := MissingAttributes(have, content); len(lines) > 0 {
		kept, _ := fs.ReadFile(have, ".gitattributes") // absent is empty
		if len(kept) > 0 && !strings.HasSuffix(string(kept), "\n") {
			kept = append(kept, '\n')
		}
		out = append(out, InitFile{".gitattributes", append(kept, strings.Join(lines, "\n")+"\n"...)})
	}
	return out, nil
}

// MissingAttributes is the .gitattributes lines a project with its records
// under content needs and have lacks.
func MissingAttributes(have fs.FS, content string) []string {
	kept, _ := fs.ReadFile(have, ".gitattributes")
	present := map[string]bool{}
	for _, l := range strings.Split(string(kept), "\n") {
		present[strings.TrimSpace(l)] = true
	}
	var out []string
	for _, l := range []string{
		"* text=auto eol=lf",
		content + "/generated/** -text",
		content + "/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text",
	} {
		if !present[l] {
			out = append(out, l)
		}
	}
	return out
}

// InitPages is the generated pages of the project just written to fsys,
// sorted by name. The error wraps ErrInitLoad when it does not load.
func InitPages(fsys fs.FS) ([]InitFile, error) {
	p, _, err := project.Load(fsys)
	if err != nil || p == nil { // the profile's content path does not load
		return nil, fmt.Errorf("%w: %v", ErrInitLoad, err)
	}
	pages := generate.All(p)
	out := make([]InitFile, 0, len(pages))
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		out = append(out, InitFile{name, pages[name]})
	}
	return out, nil
}
