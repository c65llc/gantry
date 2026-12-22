// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package core is Gantry's public, pure API: every function takes a
// project as Files, a map from project-relative slash path to contents,
// and returns values that marshal to JSON with lowerCamelCase field names,
// lists and maps never null. The field names are part of the API: the
// WebAssembly bundle and the web app read them. core never touches the
// operating system, so it compiles to js/wasm.
//
// Every function that takes Files returns ErrInvalidPath for a key that is
// not a project-relative slash path, except Scope, which ignores one, and
// ErrNoProject when Files has no gantry.yaml. Refs and Symbols read one
// text, not a project, and never fail.
package core

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/scaffold"
)

// Files is a project: file contents keyed by project-relative slash path,
// such as "gantry.yaml" or "docs/adr/0001.md".
type Files map[string]string

// The errors core returns. ErrInvalidPath is wrapped with the name it is
// about. Test for them with errors.Is.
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
	// ErrReadOnly: the edit would change a base ruling, or a file of the
	// vendored copy of a base (.gantry/base/), which the project follows
	// but does not own.
	ErrReadOnly = scaffold.ErrBaseRuling
	// ErrInvalidRulingChange: an answer/cell update names an invalid target or
	// would leave a blank platform/app answer. The error names the input to fix.
	ErrInvalidRulingChange = scaffold.ErrInvalidRulingChange
	// ErrRulingNotReady: an answer op marks a ruling as ruled that still
	// lacks an answer, a platform's rule or a required owner; it lists them.
	ErrRulingNotReady = scaffold.ErrNotReady
	// ErrRulingSettled: an answer op names a ruling that is not proposed.
	ErrRulingSettled = scaffold.ErrSettled
)

// validName reports whether name is a project-relative slash path: no
// leading or trailing slash, no "." or ".." element, no backslash, no colon
// anywhere (a drive or an alternate data stream on Windows) and no NUL. It
// is as strict as osfs on its strictest OS, so a name core accepts can be
// written on every host.
func validName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\:\x00")
}

// load checks f's names and loads it as a project. p is nil when
// gantry.yaml does not parse; ds then says why.
func load(f Files) (project.MemFS, *project.Project, []diag.Diagnostic, error) {
	if err := checkNames(f); err != nil {
		return nil, nil, nil, err
	}
	fsys := project.MemFS{}
	for name, data := range f {
		fsys[name] = []byte(data)
	}
	// f has no folder or git behind it: a base is read from its vendored
	// copy, whatever host core runs in.
	p, ds, err := project.LoadWith(fsys, project.Vendored{})
	return fsys, p, ds, err
}

// checkNames returns ErrInvalidPath, wrapped with the name, for the first
// key of f in sorted order that is not a project-relative slash path, so
// every run names the same one.
func checkNames(f Files) error {
	for _, name := range slices.Sorted(maps.Keys(f)) {
		if !validName(name) {
			return fmt.Errorf("%w: %q", ErrInvalidPath, name)
		}
	}
	return nil
}

// loadClean is load, refusing a project with any load error, as
// `gantry generate` does: generating from a partly read project would drop
// the pages of whatever was not read.
func loadClean(f Files) (project.MemFS, *project.Project, error) {
	fsys, p, ds, err := load(f)
	if err != nil {
		return nil, nil, err
	}
	if p == nil || lintrun.HasErrors(ds) {
		return nil, nil, ErrNotLoaded
	}
	return fsys, p, nil
}

// LintOptions are lint's options. Strict fails on warnings as well as
// errors. Base is the project at the ref the history rules compare with,
// as `gantry lint --base` reads it: nil skips those rules ("no --base"),
// and files with no gantry.yaml that loads are an empty base (base-empty).
// Ancestor is the project at the merge-base of the base and HEAD, empty,
// like Base, when it has no gantry.yaml that loads. A nil Ancestor, for a
// caller that knows no merge-base, makes the base the fork point: a defect
// retitled since the base is then an edit, never a defect-id-collision, so
// such a caller sees no false collisions and is told of no real ones. The
// CLI always passes the merge-base. Of
// each, only gantry.yaml, the lint baseline and the content directory are
// read, as the CLI reads them from git.
type LintOptions struct {
	Strict   bool  `json:"strict"`
	Base     Files `json:"base"`
	Ancestor Files `json:"ancestor"`
	// Paths is a file inventory for checking links to files the host did not read.
	// A nil inventory keeps the fallback for callers that only supply contents.
	Paths []string `json:"paths,omitempty"`
}

// linkInventory includes listed files and their parent directories. Ignore
// names the host may list but core cannot use (as Scope does).
func linkInventory(files []string) map[string]bool {
	out := make(map[string]bool, len(files))
	for _, name := range files {
		if !validName(name) {
			continue
		}
		for name != "." && !out[name] {
			out[name] = true
			name = path.Dir(name)
		}
	}
	return out
}

// LintResult is a lint run: the sorted findings, the tally of what each
// rule examined, how many findings are errors, warnings and infos, and
// whether the run passed, which is what the CLI's exit status says: no
// errors and, when strict, no warnings.
type LintResult struct {
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
	Tally       []diag.TallyRow   `json:"tally"`
	Errors      int               `json:"errors"`
	Warnings    int               `json:"warnings"`
	Infos       int               `json:"infos"`
	Passed      bool              `json:"passed"`
	// Tests is the names an assertion on each platform (and core) resolves
	// to, sorted: every test found by that platform's test globs, by its
	// scoped name and by its bare one. A platform whose globs match no test
	// has an empty list, and a base, whose tests are its apps', has none.
	Tests map[string][]string `json:"tests"`
}

// Lint lints f as `gantry lint` does, and with opts.Base as
// `gantry lint --base` does. A gantry.yaml that does not parse is a
// finding, not an error. A lint baseline or test glob that cannot be read
// is an error, as the CLI refuses to lint then.
func Lint(f Files, opts LintOptions) (LintResult, error) {
	fsys, p, ds, err := load(f)
	if err != nil {
		return LintResult{}, err
	}
	lo, err := lintrun.Options(p, ds, fsys, opts.Strict)
	if err != nil {
		return LintResult{}, err
	}
	lo.ScopedFiles = true
	if opts.Paths != nil {
		lo.LinkPaths = linkInventory(opts.Paths)
	}
	lo.BaseRequested = opts.Base != nil
	if p != nil && opts.Base != nil {
		if lo.Base, err = historyProject(opts.Base); err != nil {
			return LintResult{}, err
		}
		if lo.Base == nil {
			lo.Base, lo.BaseEmpty = lintrun.EmptyProject(p), true
			ds = append(ds, diag.Diagnostic{
				Rule: lint.BaseEmpty, Severity: diag.Info, File: config.FileName,
				Message: "the base has no gantry.yaml that loads, so the history rules compared against an empty base",
			})
		}
		lo.Ancestor = lo.Base // no merge-base known: the base is the fork point
		if opts.Ancestor != nil {
			if lo.Ancestor, err = historyProject(opts.Ancestor); err != nil {
				return LintResult{}, err
			}
			if lo.Ancestor == nil {
				lo.Ancestor = lintrun.EmptyProject(p)
			}
		}
	}
	res := lint.Run(p, ds, lo)
	tests := make(map[string][]string, len(lo.Symbols))
	for platform, names := range lo.Symbols {
		if p.Config.Base {
			break // the apps that extend a base hold its rulings, with their own tests
		}
		tests[platform] = append([]string{}, slices.Sorted(maps.Keys(names))...)
	}
	return LintResult{
		Diagnostics: res.Diagnostics,
		Tally:       res.Tally,
		Errors:      res.Errors,
		Warnings:    res.Warnings,
		Infos:       res.Infos,
		Passed:      res.Errors == 0 && (!opts.Strict || res.Warnings == 0),
		Tests:       tests,
	}, nil
}

// historyProject loads f as the CLI loads the project at a git ref: only
// gantry.yaml, the lint baseline and the content directory gantry.yaml
// names. It is nil when f has no gantry.yaml that loads.
func historyProject(f Files) (*project.Project, error) {
	if err := checkNames(f); err != nil {
		return nil, err
	}
	cfg, _ := config.Load([]byte(f[config.FileName]))
	if cfg == nil {
		return nil, nil
	}
	content := path.Clean(cfg.Content)
	fsys := project.MemFS{}
	for name, data := range f {
		if name == config.FileName || name == baseline.File || under(name, content) {
			fsys[name] = []byte(data)
		}
	}
	// gantry.yaml loaded and fsys is memory, so Load cannot fail. The
	// history rules compare the project's own records: no base is read.
	p, _, _ := project.LoadWith(fsys, nil)
	return p, nil
}

// Format returns the files `gantry fmt` would rewrite (gantry.yaml and
// every record file), in their canonical form. Files already canonical are
// left out, and so are files that cannot be formatted, which the CLI names
// and leaves alone. When gantry.yaml does not parse, nothing is formatted.
func Format(f Files) (map[string]string, error) {
	_, p, _, err := load(f)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if p == nil {
		return out, nil
	}
	for _, name := range append([]string{config.FileName}, p.RecordFiles()...) {
		src := p.Sources[name]
		got, err := format.File(name, src, p.Config)
		if err != nil || format.Equal(got, src) {
			continue
		}
		out[name] = string(got)
	}
	return out, nil
}

// GenerateResult is what `gantry generate` would change: the generated
// files to write, keyed by project-relative path, and the sorted orphans
// under the generated directory to remove.
type GenerateResult struct {
	Write  map[string]string `json:"write"`
	Remove []string          `json:"remove"`
}

// Generate returns the changes `gantry generate` makes: every generated
// file that is missing from f or differs from it (a CRLF-only difference is
// current), and every file under the generated directory that generate
// would not write. It returns ErrNotLoaded for a project with load errors:
// generating from a partly read project would drop its pages.
func Generate(f Files) (GenerateResult, error) {
	_, p, err := loadClean(f)
	if err != nil {
		return GenerateResult{}, err
	}
	files := generate.All(p)
	res := GenerateResult{Write: map[string]string{}, Remove: []string{}}
	for name, data := range files {
		if have, ok := f[name]; !ok || !format.Equal([]byte(have), data) {
			res.Write[name] = string(data)
		}
	}
	res.Remove = append(res.Remove, generate.Orphans(p, files)...)
	return res, nil
}
