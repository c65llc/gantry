// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"
	"path"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// baseLoader loads the --base project for lint. It returns the project, nil
// when the ref cannot be read, and the diagnostics that say so.
type baseLoader func(head *project.Project) (*project.Project, []diag.Diagnostic)

// Rule IDs the CLI itself reports while loading the base. They are not
// rules: they say the history rules could not run, or ran against nothing.
const (
	ruleBaseUnavailable = "base-unavailable"
	ruleBaseEmpty       = "base-empty"
)

// gitBase loads the project at ref in the git repository at root. A ref that
// cannot be read is base-unavailable, an error. A ref that holds no loadable
// gantry.yaml (a new project's first PR) gives an empty base and an info
// finding, base-empty, so that the history rules have nothing to compare and
// nothing fails.
func gitBase(root, ref string) baseLoader {
	return func(head *project.Project) (*project.Project, []diag.Diagnostic) {
		snap, err := hostexec.Snapshot(root, ref, []string{config.FileName})
		if err != nil {
			return nil, unavailable(ref, err)
		}
		cfg, _ := config.Load(snap[config.FileName])
		if cfg == nil {
			return emptyBase(head, ref, "has no gantry.yaml that loads")
		}
		more, err := hostexec.Snapshot(root, ref, []string{path.Clean(cfg.Content)})
		if err != nil {
			return nil, unavailable(ref, err)
		}
		for name, data := range more {
			snap[name] = data
		}
		// The config loaded and the snapshot is memory, so Load cannot fail.
		base, _, _ := project.Load(snap)
		return base, nil
	}
}

// unavailable is the base-unavailable finding for a ref git could not read.
func unavailable(ref string, err error) []diag.Diagnostic {
	return []diag.Diagnostic{{
		Rule: ruleBaseUnavailable, Severity: diag.Error, File: config.FileName,
		Message: fmt.Sprintf("cannot read --base %s: %v. In CI, check out with fetch-depth: 0.", ref, err),
	}}
}

// emptyBase is a project with no records, and the base-empty finding that
// says why the base is empty.
func emptyBase(head *project.Project, ref, why string) (*project.Project, []diag.Diagnostic) {
	empty := &project.Project{
		Config:   head.Config,
		Rulings:  map[string]*records.Ruling{},
		Defects:  map[string]*records.Defect{},
		Primers:  map[string]*records.Primer{},
		Passes:   map[string]*records.Pass{},
		Manifest: &records.Manifest{},
		Sources:  map[string][]byte{},
	}
	return empty, []diag.Diagnostic{{
		Rule: ruleBaseEmpty, Severity: diag.Info, File: config.FileName,
		Message: fmt.Sprintf("%s %s, so the history rules compared against an empty base", ref, why),
	}}
}

// baseFailed reports whether ds holds the base-unavailable finding.
func baseFailed(ds []diag.Diagnostic) (string, bool) {
	for _, d := range ds {
		if d.Rule == ruleBaseUnavailable {
			return d.Message, true
		}
	}
	return "", false
}
