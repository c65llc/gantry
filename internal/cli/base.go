// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"errors"
	"fmt"
	"path"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// baseInfo is what loading --base yields: the project at the ref, the
// project at the merge-base of the ref and HEAD (what the branch started
// from), whether the base holds no gantry project at all, and the findings.
type baseInfo struct {
	Base, Ancestor *project.Project
	Empty          bool
	Diags          []diag.Diagnostic
}

// baseLoader loads the --base projects for lint. Base is nil when the ref
// cannot be read.
type baseLoader func(head *project.Project) baseInfo

// Rule IDs the CLI itself reports while loading the base. They are not
// rules: they say the history rules could not run, or ran against nothing.
const (
	ruleBaseUnavailable = lint.BaseUnavailable
	ruleBaseEmpty       = lint.BaseEmpty
)

// gitBase loads the project at ref in the git repository at root, and the
// project at the merge-base of ref and HEAD. A ref that cannot be read is
// base-unavailable, an error. A ref that holds no loadable gantry.yaml (a new
// project's first PR) gives an empty base and an info finding, base-empty, so
// that the history rules have nothing to compare and nothing fails. With no
// merge-base (unrelated histories) the ancestor is empty.
func gitBase(root, ref string) baseLoader {
	return func(head *project.Project) baseInfo {
		base, err := projectAt(root, ref)
		if err != nil {
			return baseInfo{Diags: unavailable(ref, err)}
		}
		info := baseInfo{Base: base}
		if base == nil {
			info.Base, info.Empty = emptyProject(head), true
			info.Diags = []diag.Diagnostic{{
				Rule: ruleBaseEmpty, Severity: diag.Info, File: config.FileName,
				Message: ref + " has no gantry.yaml that loads, so the history rules compared against an empty base",
			}}
		}
		sha, err := hostexec.MergeBase(root, ref, "HEAD")
		if errors.Is(err, hostexec.ErrNoMergeBase) {
			info.Ancestor = emptyProject(head)
			return info
		}
		if err != nil {
			return baseInfo{Diags: unavailable(ref, err)}
		}
		anc, err := projectAt(root, sha)
		if err != nil {
			return baseInfo{Diags: unavailable(ref, err)}
		}
		if anc == nil {
			anc = emptyProject(head)
		}
		info.Ancestor = anc
		return info
	}
}

// projectAt loads the project as it was at ref: gantry.yaml and the lint
// baseline, then the content directory gantry.yaml names. It is nil when there is no gantry.yaml at ref
// that loads.
func projectAt(root, ref string) (*project.Project, error) {
	snap, err := hostexec.Snapshot(root, ref, []string{config.FileName, baseline.File})
	if err != nil {
		return nil, err
	}
	cfg, _ := config.Load(snap[config.FileName])
	if cfg == nil {
		return nil, nil
	}
	more, err := hostexec.Snapshot(root, ref, []string{path.Clean(cfg.Content)})
	if err != nil {
		return nil, err
	}
	for name, data := range more {
		snap[name] = data
	}
	// The config loaded and the snapshot is memory, so Load cannot fail.
	p, _, _ := project.Load(snap)
	return p, nil
}

// unavailable is the base-unavailable finding for a ref git could not read.
func unavailable(ref string, err error) []diag.Diagnostic {
	return []diag.Diagnostic{{
		Rule: ruleBaseUnavailable, Severity: diag.Error, File: config.FileName,
		Message: fmt.Sprintf("cannot read --base %s: %v. In CI, check out with fetch-depth: 0.", ref, err),
	}}
}

// emptyProject is a project with no records.
func emptyProject(head *project.Project) *project.Project {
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

// baseFailed reports whether ds holds the base-unavailable finding.
func baseFailed(ds []diag.Diagnostic) (string, bool) {
	for _, d := range ds {
		if d.Rule == ruleBaseUnavailable {
			return d.Message, true
		}
	}
	return "", false
}
