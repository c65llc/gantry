// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/readinputs"
)

type inputSource struct {
	ID               string                   `json:"id"`
	Provider         string                   `json:"provider"`
	Root             string                   `json:"root"`
	ProjectRoot      string                   `json:"projectRoot,omitempty"`
	Base             string                   `json:"base,omitempty"`
	Commit           string                   `json:"configuredCommit,omitempty"`
	RepositoryDigest string                   `json:"repositoryDigest,omitempty"`
	Observations     []readinputs.Observation `json:"observations"`
}

const maximumReadInputsJSONBytes = 8 << 20

type rulingReadContext struct {
	Ruling   string `json:"ruling"`
	Platform string `json:"platform"`
	App      string `json:"app"`
}

type modelInputs struct {
	Context *rulingReadContext `json:"context,omitempty"`
	Version int                `json:"version"`
	Sources []inputSource      `json:"sources"`
}

type rootedRead struct {
	*readinputs.View
	root string
}

func (r rootedRead) Root() string { return r.root }

type inputScope struct {
	source   inputSource
	view     *readinputs.View
	closer   io.Closer
	released bool
}

type heldBase struct {
	*readinputs.View
	scope *inputScope
}

// The loader releases its scope here; the request owns the actual provider
// until final revalidation so it cannot certify a read after closing it.
func (h heldBase) Close() error { h.scope.released = true; return nil }

// heldAlias keeps fs helper operations on the app's already observed view.
// Wrapping it in another byte reader would require an unsupported streaming
// Open and would falsely treat captured app data as a new physical provider.
type heldAlias struct {
	fs.FS
	scope *inputScope
}

func (h heldAlias) Close() error                               { h.scope.released = true; return nil }
func (h heldAlias) ReadFile(name string) ([]byte, error)       { return fs.ReadFile(h.FS, name) }
func (h heldAlias) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(h.FS, name) }
func (h heldAlias) Stat(name string) (fs.FileInfo, error)      { return fs.Stat(h.FS, name) }

type modelRead struct {
	own      rootedRead
	base     project.BaseSource
	scopes   []*inputScope
	checks   []func() error
	fault    error
	finished bool
}

func newModelRead(fsys fs.FS, base project.BaseSource) *modelRead {
	view := readinputs.New(fsys)
	r := &modelRead{own: rootedRead{View: view}, base: base}
	if original, ok := fsys.(interface{ Root() string }); ok {
		r.own.root = original.Root()
		r.checks = append(r.checks, func() error {
			if original.Root() != r.own.root {
				return inputFailure(".", "project root changed during the read", nil)
			}
			return nil
		})
	}
	r.scopes = []*inputScope{{source: inputSource{ID: "project", Provider: "project", Root: "."}, view: view}}
	return r
}

func inputFailure(name, reason string, cause error) error {
	return &readinputs.Error{Path: name, Reason: reason, Cause: cause}
}

func (r *modelRead) mountBase(files fs.FS, source inputSource) fs.FS {
	scope := &inputScope{source: source, view: readinputs.New(files)}
	r.scopes = append(r.scopes, scope)
	if closer, ok := files.(io.Closer); ok {
		scope.closer = closer
		return heldBase{View: scope.view, scope: scope}
	}
	return scope.view
}

// ownRejectedBase retains only cleanup ownership: a rejected provider must not
// contribute a partial observation set, but its handle still belongs to us.
func (r *modelRead) ownRejectedBase(files fs.FS, id string) {
	if closer, ok := files.(io.Closer); ok {
		r.scopes = append(r.scopes, &inputScope{source: inputSource{ID: id}, closer: closer, released: true})
	}
}

// Base preserves the actual supported provider. Unknown providers refuse the
// whole request instead of returning a model with incomplete observations.
func (r *modelRead) Base(app fs.FS, e *config.Extends) (fs.FS, project.BaseInfo, []diag.Diagnostic) {
	reader, supported := r.base.(project.BaseReader)
	selected := reflect.ValueOf(r.base)
	if !supported || selected.Kind() == reflect.Pointer && selected.IsNil() {
		r.fault = inputFailure("gantry.yaml", "unsupported base provider; use a provider implementing the read-only input contract", fs.ErrInvalid)
		return nil, project.BaseInfo{}, []diag.Diagnostic{project.OnExtends(e, project.ExtendsUnsupported, diag.Error, r.fault.Error())}
	}
	read, err := reader.ReadBase(app, e)
	files, info, ds := read.FS, read.Info, read.Diagnostics
	if read.Revalidate != nil {
		r.checks = append(r.checks, read.Revalidate)
	}
	if !kebab.MatchString(read.Provider) {
		err = errors.Join(err, inputFailure("extends/"+e.Name, "provider identity cannot be represented; fix the base provider and retry", fs.ErrInvalid))
	}

	if err != nil {
		r.ownRejectedBase(files, "extends/"+e.Name)
		for _, finding := range ds {
			if finding.Severity == diag.Error {
				err = errors.Join(err, &baseInputDiagnostic{Diagnostic: finding})
			}
		}
		r.fault = inputFailure("extends/"+e.Name, "base inputs are unavailable; check extends settings and prepare its cache or vendored copy before retrying", err)
		return nil, project.BaseInfo{}, []diag.Diagnostic{project.OnExtends(e, project.ExtendsUnavailable, diag.Error, r.fault.Error())}
	}
	if files == nil || slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Error }) {
		r.ownRejectedBase(files, "extends/"+e.Name)
		cause := error(fs.ErrInvalid)
		for _, finding := range ds {
			if finding.Severity == diag.Error {
				cause = errors.Join(cause, &baseInputDiagnostic{Diagnostic: finding})
			}
		}
		r.fault = inputFailure("extends/"+e.Name, "base provider refused its settings; run gantry lint, fix extends and retry", cause)
		return nil, info, ds
	}
	source := inputSource{ID: "extends/" + e.Name, Provider: read.Provider, Root: path.Clean(e.Path), Base: e.Name, Commit: e.Commit, RepositoryDigest: hash([]byte(e.Repo))}
	if info.Vendored != "" {
		// The app view already observes these physical reads through fs.Sub.
		// A separate empty alias makes the virtual-to-physical mount explicit.
		source.Root, source.ProjectRoot, source.Observations = ".", info.Vendored, []readinputs.Observation{}
		if closer, owned := files.(io.Closer); owned {
			scope := &inputScope{source: source, closer: closer}
			r.scopes = append(r.scopes, scope)
			return heldAlias{FS: files, scope: scope}, info, ds
		}
		r.scopes = append(r.scopes, &inputScope{source: source})
		return files, info, ds
	}
	return r.mountBase(files, source), info, ds
}

func (r *modelRead) finish() (result modelInputs, err error) {
	if r.finished {
		return modelInputs{}, inputFailure(".", "read request was already finalized", fs.ErrClosed)
	}
	r.finished = true
	defer func() {
		for _, scope := range r.scopes {
			if scope.closer != nil {
				if !scope.released {
					err = errors.Join(err, inputFailure(scope.source.ID, "base loader did not release its provider", fs.ErrInvalid))
				}
				if closed := scope.closer.Close(); closed != nil {
					err = errors.Join(err, inputFailure(scope.source.ID, "base provider could not close", closed))
				}
			}
		}
		if err != nil {
			result = modelInputs{}
		}
	}()
	if r.fault != nil {
		return modelInputs{}, r.fault
	}
	result = modelInputs{Version: 1, Sources: []inputSource{}}
	for _, scope := range r.scopes {
		source := scope.source
		if scope.view != nil {
			snapshot, sealed := scope.view.Seal()
			if sealed != nil {
				return modelInputs{}, sealed
			}
			source.Observations = snapshot.Observations
		}
		result.Sources = append(result.Sources, source)
	}
	for _, check := range r.checks {
		if changed := check(); changed != nil {
			return modelInputs{}, inputFailure("gantry.yaml", "source provider validation refused; check base settings and retry", changed)
		}
	}
	slices.SortFunc(result.Sources, func(a, b inputSource) int { return strings.Compare(a.ID, b.ID) })
	return result, nil
}

// baseInputDiagnostic retains the exact loader finding for programmatic
// inspection. Error exposes its rule and portable file, not provider host paths
// or source text; the existing lint tool fences the complete diagnostic.
type baseInputDiagnostic struct{ Diagnostic diag.Diagnostic }

func (e *baseInputDiagnostic) Error() string {
	return e.Diagnostic.Rule + " in " + e.Diagnostic.File + "; run gantry lint to inspect and fix the base diagnostic"
}

func modelWithInputs(fsys fs.FS, base project.BaseSource) (*project.Project, core.ModelResult, modelInputs, error) {
	request := newModelRead(fsys, base)
	p, ds, readError := project.LoadWith(request.own, request)
	if readError == nil && p == nil {
		readError = failf("gantry.yaml does not parse; gantry_lint reports why: fix that, then retry")
	}
	if request.fault == nil {
		for _, d := range ds {
			if d.Severity == diag.Error && strings.HasPrefix(d.Rule, "extends-") {
				request.fault = errors.Join(request.fault, inputFailure("gantry.yaml", "base inputs did not load completely; fix the named base diagnostic and retry", &baseInputDiagnostic{Diagnostic: d}))
			}
		}
	}
	var model core.ModelResult
	if readError == nil && request.fault == nil {
		p, model, readError = modelFor(p, request.own, ds)
	}
	inputs, sealed := request.finish()
	if err := errors.Join(readError, sealed); err != nil {
		return nil, core.ModelResult{}, modelInputs{}, err
	}
	if p.Config.Extends != nil && p.Extends == nil {
		return nil, core.ModelResult{}, modelInputs{}, inputFailure("gantry.yaml", "base was not loaded completely; run gantry lint, fix extends and retry", fs.ErrInvalid)
	}
	return p, model, inputs, nil
}

// baseDiagnostics preserves every original finding in quoted audit data, while
// public errors expose only server-written categories and recovery guidance.
func baseDiagnostics(err error) []diag.Diagnostic {
	switch cause := err.(type) {
	case *baseInputDiagnostic:
		return []diag.Diagnostic{cause.Diagnostic}
	case interface{ Unwrap() []error }:
		result := []diag.Diagnostic{}
		for _, child := range cause.Unwrap() {
			result = append(result, baseDiagnostics(child)...)
		}
		return result
	case interface{ Unwrap() error }:
		return baseDiagnostics(cause.Unwrap())
	default:
		return nil
	}
}
