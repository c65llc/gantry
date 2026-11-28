// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package lintrun assembles the lint.Options that need a project and its
// files, so the CLI and the core build them one way.
package lintrun

import (
	"io/fs"
	"slices"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/symbols"
)

// Options is the lint options for the project p in fsys, loaded with the
// diagnostics ds, but for the history fields (Base, Ancestor, BaseRequested,
// BaseEmpty), which are the caller's. p is nil when gantry.yaml did not load:
// then there is nothing to generate or index, and only the baseline is read.
// A project with an error in ds is not generated from (LoadErrors), as
// gantry generate refuses one. It returns the first error from the baseline
// or the symbol index, unwrapped.
func Options(p *project.Project, ds []diag.Diagnostic, fsys fs.FS, strict bool) (lint.Options, error) {
	opts := lint.Options{Strict: strict}
	switch {
	case p == nil:
	case HasErrors(ds):
		opts.LoadErrors = true
	default:
		opts.Generated = generate.All(p)
	}
	var err error
	if opts.Baseline, err = baseline.Load(fsys); err != nil {
		return opts, err
	}
	if p != nil {
		if opts.Symbols, err = symbols.Build(fsys, TestGlobs(p.Config)); err != nil {
			return opts, err
		}
	}
	return opts, nil
}

// HasErrors reports whether ds holds an error.
func HasErrors(ds []diag.Diagnostic) bool {
	return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Error })
}

// TestGlobs is each platform's test globs, with core's under "core".
func TestGlobs(cfg *config.Config) map[string][]string {
	globs := map[string][]string{}
	for name, pf := range cfg.Platforms {
		globs[name] = pf.Tests
	}
	if cfg.Core != nil {
		globs["core"] = cfg.Core.Tests
	}
	return globs
}

// EmptyProject is a project with head's configuration and no records: the
// history rules' base when the base holds no gantry project.
func EmptyProject(head *project.Project) *project.Project {
	return &project.Project{
		Config:   head.Config,
		Rulings:  map[string]*records.Ruling{},
		Defects:  map[string]*records.Defect{},
		Primers:  map[string]*records.Primer{},
		Passes:   map[string]*records.Pass{},
		Manifest: &records.Manifest{},
		Sources:  map[string][]byte{},
	}
}
