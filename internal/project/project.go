// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package project loads a Gantry project (gantry.yaml and the records under
// its content directory) from any fs.FS, detects the Starboard and Airframe
// siblings beside it, and defines WriteFS, the small interface every command
// that changes files writes through.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// ErrNoProject is returned when there is no gantry.yaml to load.
var ErrNoProject = errors.New("no gantry.yaml found; run `gantry init`")

// WriteFS is a file system that can also write and remove files. Names are
// slash paths valid under fs.ValidPath. Remove of a missing file is not an
// error, and Remove never removes a directory. RemoveEmptyDir removes the
// directory at name only when it is empty; a missing name, a directory
// with entries, or anything that is not a directory (a symbolic link
// included) is left, and is not an error.
type WriteFS interface {
	fs.FS
	WriteFile(name string, data []byte) error
	Remove(name string) error
	RemoveEmptyDir(name string) error
}

// Project is a loaded project. Every map is non-nil and Manifest is never
// nil: a missing evidence/manifest.yaml is an empty manifest. Rulings,
// Defects and Passes are keyed by front-matter id, Primers by the platform
// the file is named for; when two files share an id the map keeps the first.
// PassList holds every pass that parsed, in directory order, duplicates
// included. A record that failed to parse is absent from its map (its
// diagnostics say why) but its file is still in RecordFiles. Sources
// holds the raw bytes of gantry.yaml and every record file, keyed by slash
// path from the project root.
type Project struct {
	FS       fs.FS
	Config   *config.Config
	Rulings  map[string]*records.Ruling
	Defects  map[string]*records.Defect
	Primers  map[string]*records.Primer
	Passes   map[string]*records.Pass
	PassList []*records.Pass
	Manifest *records.Manifest
	Siblings Siblings
	Sources  map[string][]byte
	// Extends is the base gantry.yaml's extends names, as it was read; nil
	// when there is none, or when it could not be read (the load
	// diagnostics say why). Its rulings are in Rulings, each with Base set.
	Extends *BaseInfo

	files []string
}

// NoPass is the message for a pass ID the project does not have. A pass's
// folder is named for its ID and slug (001-dogfood), so when id names a
// folder it says which ID to use instead.
func (p *Project) NoPass(id string) string {
	for _, ps := range p.PassList {
		if path.Base(path.Dir(ps.File)) == id {
			return fmt.Sprintf("no pass %s; that is the folder of pass %s, so use %s", id, ps.ID, ps.ID)
		}
	}
	return "no pass " + id
}

// RecordFiles returns the project-relative paths of every record file read,
// sorted.
func (p *Project) RecordFiles() []string {
	out := slices.Clone(p.files)
	slices.Sort(out)
	return out
}

// DefectNames is every defect ID that loaded and the stem of every file in
// the defects directory, sorted and without duplicates: a file that did not
// load, or whose id differs from its name, still holds its number.
func (p *Project) DefectNames() []string {
	out := slices.Collect(maps.Keys(p.Defects))
	dir := path.Join(p.Config.Content, "defects")
	for name := range p.Sources {
		if stem, ok := strings.CutSuffix(name, ".md"); ok && path.Dir(name) == dir {
			out = append(out, path.Base(stem))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Load reads the project at the root of fsys. A missing gantry.yaml returns
// ErrNoProject. A gantry.yaml that cannot be parsed is a finding, not an
// error: Load returns its diagnostics and a nil Project. An absent content
// directory is the content-missing finding. Every diagnostic's File is
// relative to the project root, and the diagnostics are sorted. Any read
// failure other than a missing file is returned as the error.
//
// When gantry.yaml extends a base, its rulings are read through
// DefaultBase and added to Rulings (see LoadWith).
func Load(fsys fs.FS) (*Project, []diag.Diagnostic, error) {
	return load(fsys, DefaultBase)
}

func load(fsys fs.FS, src BaseSource) (*Project, []diag.Diagnostic, error) {
	data, err := fs.ReadFile(fsys, config.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ErrNoProject
	}
	if err != nil {
		return nil, nil, err
	}
	cfg, ds := config.Load(data)
	if cfg == nil {
		diag.Sort(ds)
		return nil, ds, nil
	}
	p := &Project{
		FS:       fsys,
		Config:   cfg,
		Rulings:  map[string]*records.Ruling{},
		Defects:  map[string]*records.Defect{},
		Primers:  map[string]*records.Primer{},
		Passes:   map[string]*records.Pass{},
		Manifest: &records.Manifest{},
		Sources:  map[string][]byte{config.FileName: data},
	}

	content := path.Clean(cfg.Content)
	if strings.Contains(content, `\`) || !fs.ValidPath(content) {
		ds = append(ds, problem("path-invalid", config.FileName, "content",
			fmt.Sprintf("content %s must be a relative path inside the project, written with /", cfg.Content)))
		diag.Sort(ds)
		return p, ds, nil
	}
	if _, err := fs.ReadDir(fsys, content); errors.Is(err, fs.ErrNotExist) {
		ds = append(ds, problem("content-missing", config.FileName, "content",
			fmt.Sprintf("the content directory %s does not exist", content)))
		diag.Sort(ds)
		return p, ds, nil
	} else if err != nil {
		return nil, nil, err
	}

	for _, load := range []func(string) ([]diag.Diagnostic, error){
		p.loadRulings, p.loadDefects, p.loadPrimers, p.loadPasses, p.loadManifest,
	} {
		more, err := load(content)
		if err != nil {
			return nil, nil, err
		}
		ds = append(ds, more...)
	}
	more, err := p.loadSiblings()
	if err != nil {
		return nil, nil, err
	}
	ds = append(ds, more...)
	if cfg.Extends != nil && src != nil {
		more, err := p.loadBase(src)
		if err != nil {
			return nil, nil, err
		}
		ds = append(ds, more...)
	}

	diag.Sort(ds)
	return p, ds, nil
}

// problem is an error diagnostic for file.
func problem(rule, file, at, msg string) diag.Diagnostic {
	return yamlschema.Problem(rule, file, 0, at, msg)
}

// mdFiles returns the names of the *.md files directly in dir, sorted, and
// nil when dir does not exist.
func (p *Project) mdFiles(dir string) ([]string, error) {
	entries, err := fs.ReadDir(p.FS, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if stem, ok := strings.CutSuffix(e.Name(), ".md"); ok && stem != "" && !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil // fs.ReadDir sorts by name
}

// read reads name and records it as a source and a record file.
func (p *Project) read(name string) ([]byte, error) {
	data, err := fs.ReadFile(p.FS, name)
	if err != nil {
		return nil, err
	}
	p.Sources[name] = data
	p.files = append(p.files, name)
	return data, nil
}

// each calls fn with the root-relative name, the stem and the contents of
// every *.md file directly in dir.
func (p *Project) each(dir string, fn func(name, stem string, data []byte)) error {
	names, err := p.mdFiles(dir)
	if err != nil {
		return err
	}
	for _, n := range names {
		name := path.Join(dir, n)
		data, err := p.read(name)
		if err != nil {
			return err
		}
		fn(name, strings.TrimSuffix(n, ".md"), data)
	}
	return nil
}

// mismatch is the record-file-mismatch finding when a record's id is not its
// file's stem.
func mismatch(name, stem, id string) []diag.Diagnostic {
	if id == stem {
		return nil
	}
	return []diag.Diagnostic{problem("record-file-mismatch", name, "id",
		fmt.Sprintf("id %s must match the file name %s", id, stem))}
}

// put adds v to m under key unless an earlier file already holds it.
func put[T any](m map[string]T, key string, v T) {
	if _, taken := m[key]; !taken {
		m[key] = v
	}
}

func (p *Project) loadRulings(content string) (ds []diag.Diagnostic, err error) {
	err = p.each(path.Join(content, "rulings"), func(name, stem string, data []byte) {
		r, rds := records.ParseRuling(name, data, p.Config.RequiredRulingFields)
		ds = append(ds, rds...)
		if r != nil {
			ds = append(ds, mismatch(name, stem, r.ID)...)
			put(p.Rulings, r.ID, r)
		}
	})
	return ds, err
}

func (p *Project) loadDefects(content string) (ds []diag.Diagnostic, err error) {
	err = p.each(path.Join(content, "defects"), func(name, stem string, data []byte) {
		d, dds := records.ParseDefect(name, data)
		ds = append(ds, dds...)
		if d != nil {
			ds = append(ds, mismatch(name, stem, d.ID)...)
			if _, _, ok := records.ParseDefectID(d.ID, p.Config.DefectID); !ok {
				ds = append(ds, problem("defect-id-invalid", name, "id",
					fmt.Sprintf("id %s is not %s followed by a number", d.ID, p.Config.DefectID.Prefix)))
			}
			put(p.Defects, d.ID, d)
		}
	})
	return ds, err
}

func (p *Project) loadPrimers(content string) (ds []diag.Diagnostic, err error) {
	err = p.each(path.Join(content, "primers"), func(name, stem string, data []byte) {
		pr, pds := records.ParsePrimer(name, data)
		ds = append(ds, pds...)
		if _, ok := p.Config.Platforms[stem]; !ok {
			ds = append(ds, problem("unknown-platform", name, "",
				fmt.Sprintf("%s is not a platform in %s", stem, config.FileName)))
			return
		}
		if pr != nil {
			p.Primers[stem] = pr
		}
	})
	return ds, err
}

func (p *Project) loadPasses(content string) ([]diag.Diagnostic, error) {
	dir := path.Join(content, "passes")
	entries, err := fs.ReadDir(p.FS, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ds []diag.Diagnostic
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := path.Join(dir, e.Name(), "pass.md")
		data, err := p.read(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		pass, pds := records.ParsePass(name, data)
		ds = append(ds, pds...)
		if pass != nil {
			p.PassList = append(p.PassList, pass)
			put(p.Passes, pass.ID, pass)
		}
	}
	return ds, nil
}

func (p *Project) loadManifest(content string) ([]diag.Diagnostic, error) {
	name := path.Join(content, "evidence", "manifest.yaml")
	data, err := p.read(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, ds := records.ParseManifest(name, data)
	if m != nil {
		p.Manifest = m
	}
	return ds, nil
}
