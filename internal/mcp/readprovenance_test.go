// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/core"
	configpkg "github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/readinputs"
)

func TestObservedModelRetainsActualVendoredBaseMapping(t *testing.T) {
	files := withBase(t)
	expected, expectedModel, err := (&server{fsys: files}).model()
	require.NoError(t, err)
	loaded, model, inputs, err := modelWithInputs(files, project.Vendored{})
	require.NoError(t, err)
	assert.Equal(t, expectedModel, model)
	assert.Equal(t, recordVersion(expected, "extends/suite/docs/design/rulings/no-accent.md"), recordVersion(loaded, "extends/suite/docs/design/rulings/no-accent.md"))
	assert.Equal(t, 1, inputs.Version)
	require.Len(t, inputs.Sources, 2)
	base := inputs.Sources[0]
	assert.Equal(t, "extends/suite", base.ID)
	assert.Equal(t, "vendored", base.Provider)
	assert.Equal(t, ".gantry/base/suite", base.ProjectRoot)
	assert.Equal(t, ".", base.Root)
	assert.NotEmpty(t, base.RepositoryDigest)
	own := inputs.Sources[1]
	assert.Equal(t, "project", own.ID)
	found := false
	for _, observation := range own.Observations {
		if observation.Path == ".gantry/base/suite/docs/design/rulings/no-accent.md" && observation.Kind == "file" {
			found = true
		}
	}
	assert.True(t, found, "virtual base rulings must map to actual observed physical files")
}

type unknownBase struct{ calls *int }

func (b unknownBase) Base(fs.FS, *configpkg.Extends) (fs.FS, project.BaseInfo, []diag.Diagnostic) {
	*b.calls++
	return nil, project.BaseInfo{}, nil
}

func TestObservedModelRefusesUnknownOrUnavailableBaseWithoutPartialInputs(t *testing.T) {
	files := withBase(t)
	count := 0
	_, _, inputs, err := modelWithInputs(files, unknownBase{calls: &count})
	require.ErrorContains(t, err, "unsupported")
	assert.Zero(t, count, "an unsupported provider must not run outside the observation contract")
	assert.Empty(t, inputs.Sources)
	delete(files, ".gantry/base/suite/gantry.yaml")
	_, _, inputs, err = modelWithInputs(files, project.Vendored{})
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Empty(t, inputs.Sources)
	assert.Contains(t, err.Error(), "retry")
}

type ownedBaseFS struct {
	project.MemFS
	closed     bool
	closes     int
	closeError error
}

func (f *ownedBaseFS) Open(name string) (fs.File, error) {
	if f.closed {
		return nil, fs.ErrClosed
	}
	return f.MemFS.Open(name)
}
func (f *ownedBaseFS) Close() error { f.closed = true; f.closes++; return f.closeError }

func TestBaseScopeIsRevalidatedBeforeItsOwnedProviderCloses(t *testing.T) {
	request := newModelRead(project.MemFS{}, nil)
	owned := &ownedBaseFS{MemFS: project.MemFS{"ruling.md": []byte("native")}}
	mounted := request.mountBase(owned, inputSource{ID: "extends/suite", Provider: "git-tree", Root: "."})
	_, err := fs.ReadFile(mounted, "ruling.md")
	require.NoError(t, err)
	require.NoError(t, mounted.(io.Closer).Close())
	assert.Zero(t, owned.closes, "the loader releases its scope; final validation still needs the provider")
	inputs, err := request.finish()
	require.NoError(t, err)
	require.Len(t, inputs.Sources, 2)
	assert.Equal(t, 1, owned.closes)
}

func TestBaseScopeFailuresAlwaysCloseAndRefusePartialMetadata(t *testing.T) {
	for _, change := range []bool{false, true} {
		request := newModelRead(project.MemFS{}, nil)
		cause := errors.New("base provider close stopped")
		owned := &ownedBaseFS{MemFS: project.MemFS{"ruling.md": []byte("native")}, closeError: cause}
		mounted := request.mountBase(owned, inputSource{ID: "extends/suite", Provider: "local-directory", Root: "."})
		_, err := fs.ReadFile(mounted, "ruling.md")
		require.NoError(t, err)
		require.NoError(t, mounted.(io.Closer).Close())
		if change {
			owned.MemFS["ruling.md"] = []byte("newer")
		}
		inputs, err := request.finish()
		require.ErrorIs(t, err, cause)
		assert.Empty(t, inputs.Sources)
		assert.Equal(t, 1, owned.closes)
		if change {
			assert.Contains(t, err.Error(), "changed")
		}
	}
}

func TestObservedModelInputEncodingUsesPortableNames(t *testing.T) {
	_, _, inputs, err := modelWithInputs(minimal(t), project.Vendored{})
	require.NoError(t, err)
	encoded, err := json.Marshal(inputs)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"version":1`)
	assert.Contains(t, string(encoded), `"path":"gantry.yaml"`)
	assert.NotContains(t, string(encoded), `"Path"`)
	assert.NotContains(t, string(encoded), "/Users/")
}

func TestObservedLocalBaseRetainsItsOwnSourceAndRejectsSelectionChanges(t *testing.T) {
	files := withBase(t)
	baseRoot := t.TempDir()
	for name, data := range files {
		if relative, ok := strings.CutPrefix(name, ".gantry/base/suite/"); ok {
			full := filepath.Join(baseRoot, filepath.FromSlash(relative))
			require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
			require.NoError(t, os.WriteFile(full, data, 0o600))
		}
	}
	t.Setenv(hostexec.ExtendsDirEnv, baseRoot)
	_, model, inputs, err := modelWithInputs(files, hostexec.ExtendsSource{})
	require.NoError(t, err)
	require.NotEmpty(t, model.Rulings)
	require.Len(t, inputs.Sources, 2)
	assert.Equal(t, "local-directory", inputs.Sources[0].Provider)
	assert.Empty(t, inputs.Sources[0].ProjectRoot)
	assert.NotEmpty(t, inputs.Sources[0].Observations)
	encoded, err := json.Marshal(inputs)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), baseRoot)
	request := newModelRead(files, hostexec.ExtendsSource{})
	_, _, err = modelFrom(request.own, request)
	require.NoError(t, err)
	t.Setenv(hostexec.ExtendsDirEnv, filepath.Join(baseRoot, "other"))
	inputs, err = request.finish()
	require.ErrorContains(t, err, "settings changed")
	assert.Empty(t, inputs.Sources)
}

type movableRoot struct {
	project.MemFS
	root *string
}

func (m movableRoot) Root() string { return *m.root }
func TestObservedProjectRootCannotChangeBeforeFinalValidation(t *testing.T) {
	root := "/owned/first"
	request := newModelRead(movableRoot{MemFS: project.MemFS{}, root: &root}, nil)
	assert.Equal(t, root, request.own.Root())
	root = "/owned/second"
	_, err := request.finish()
	require.ErrorContains(t, err, "root changed")
}

func TestUnreleasedBaseRefusesAndStillClosesExactlyOnce(t *testing.T) {
	request := newModelRead(project.MemFS{}, nil)
	owned := &ownedBaseFS{MemFS: project.MemFS{}}
	request.mountBase(owned, inputSource{ID: "extends/suite", Provider: "local-directory", Root: "."})
	_, err := request.finish()
	require.ErrorContains(t, err, "did not release")
	assert.Equal(t, 1, owned.closes)
	_, err = request.finish()
	require.ErrorIs(t, err, fs.ErrClosed)
	assert.Equal(t, 1, owned.closes)
}

func TestObservedModelRefusesAStaleVendoredBaseWithItsDiagnosticCause(t *testing.T) {
	files := withBase(t)
	files[".gantry/base/suite/docs/design/rulings/no-accent.md"] = []byte(strings.ReplaceAll(string(files[".gantry/base/suite/docs/design/rulings/no-accent.md"]), "Grey.", "Changed."))
	_, _, inputs, err := modelWithInputs(files, project.Vendored{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), project.ExtendsVendorStale)
	var cause *baseInputDiagnostic
	require.ErrorAs(t, err, &cause)
	assert.Contains(t, cause.Diagnostic.Message, "gantry.lock.json")
	assert.Empty(t, inputs.Sources)
}

func provenanceGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: only the test's own repository and fixed arguments
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return strings.TrimSpace(string(output))
}

func TestObservedGitBasePreservesThePinnedSubdirectoryAndRootContext(t *testing.T) {
	files := withBase(t)
	repository := t.TempDir()
	ownRoot := filepath.Join(repository, "app")
	require.NoError(t, os.MkdirAll(ownRoot, 0o750))
	for name, data := range files {
		if relative, ok := strings.CutPrefix(name, ".gantry/base/suite/"); ok {
			full := filepath.Join(repository, "base", filepath.FromSlash(relative))
			require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
			require.NoError(t, os.WriteFile(full, data, 0o600))
			delete(files, name)
		}
	}
	delete(files, project.LockFile)
	provenanceGit(t, repository, "init", "-q", "-b", "main")
	provenanceGit(t, repository, "add", "base")
	provenanceGit(t, repository, "commit", "-q", "-m", "base")
	pin := provenanceGit(t, repository, "rev-parse", "HEAD")
	config := string(files["gantry.yaml"])
	config = strings.ReplaceAll(config, "https://example.com/suite.git", ".")
	config = strings.ReplaceAll(config, "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6", pin+"\n  path: base")
	files["gantry.yaml"] = []byte(config)
	t.Setenv(hostexec.ExtendsDirEnv, "")
	_, model, inputs, err := modelWithInputs(movableRoot{MemFS: files, root: &ownRoot}, hostexec.ExtendsSource{})
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(model.Rulings, func(r core.Ruling) bool { return r.ID == "no-accent" }))
	require.Len(t, inputs.Sources, 2)
	base := inputs.Sources[0]
	assert.Equal(t, "git-tree", base.Provider)
	assert.Equal(t, "base", base.Root)
	assert.Equal(t, pin, base.Commit)
	_, pointerModel, pointerInputs, err := modelWithInputs(movableRoot{MemFS: files, root: &ownRoot}, &hostexec.ExtendsSource{})
	require.NoError(t, err)
	assert.Equal(t, model, pointerModel)
	assert.Equal(t, inputs, pointerInputs)
	files["gantry.yaml"] = []byte(strings.Replace(config, "path: base", "path: app", 1))
	_, _, refused, err := modelWithInputs(movableRoot{MemFS: files, root: &ownRoot}, hostexec.ExtendsSource{})
	require.ErrorContains(t, err, configpkg.ExtendsInvalid)
	var diagnostic *baseInputDiagnostic
	require.ErrorAs(t, err, &diagnostic)
	assert.Contains(t, diagnostic.Diagnostic.Message, "cannot extend itself")
	assert.Empty(t, refused.Sources)
	assert.True(t, slices.ContainsFunc(base.Observations, func(o readinputs.Observation) bool { return o.Path == "base/gantry.yaml" && o.Kind == "file" }))
}

func TestObservedModelUncachedBaseAndInvalidConfigurationReturnNoPartialInputs(t *testing.T) {
	t.Setenv(hostexec.ExtendsDirEnv, "")
	t.Setenv(hostexec.CacheEnv, filepath.Join(t.TempDir(), "absent-cache"))
	_, _, inputs, err := modelWithInputs(withBase(t), hostexec.ExtendsSource{})
	require.ErrorIs(t, err, hostexec.ErrOffline)
	assert.Empty(t, inputs.Sources)
	for _, files := range []project.MemFS{{}, {"gantry.yaml": []byte("version: [\n")}} {
		_, _, inputs, err = modelWithInputs(files, project.Vendored{})
		require.Error(t, err)
		assert.Empty(t, inputs.Sources)
	}
}

func TestObservedModelAcceptsPointerFormsOfSupportedProviders(t *testing.T) {
	_, _, inputs, err := modelWithInputs(withBase(t), &project.Vendored{})
	require.NoError(t, err)
	assert.Equal(t, "vendored", inputs.Sources[0].Provider)
}

func TestObservedModelRefusesUnloadedBaseAndDirectoryConfiguration(t *testing.T) {
	files := withBase(t)
	for name := range files {
		if strings.HasPrefix(name, "docs/design/") {
			delete(files, name)
		}
	}
	_, _, inputs, err := modelWithInputs(files, project.Vendored{})
	require.ErrorContains(t, err, "base was not loaded completely")
	assert.Empty(t, inputs.Sources)
	files = withBase(t)
	delete(files, ".gantry/base/suite/gantry.yaml")
	files[".gantry/base/suite/gantry.yaml/child"] = []byte("not a configuration file")
	_, _, inputs, err = modelWithInputs(files, project.Vendored{})
	require.ErrorIs(t, err, fs.ErrInvalid)
	assert.Empty(t, inputs.Sources)
}

func TestObservedModelRefusesNilSupportedProviderPointers(t *testing.T) {
	var vendored *project.Vendored
	var hosted *hostexec.ExtendsSource
	for _, provider := range []project.BaseSource{vendored, hosted} {
		require.NotPanics(t, func() {
			_, _, inputs, err := modelWithInputs(withBase(t), provider)
			require.ErrorIs(t, err, fs.ErrInvalid)
			assert.Empty(t, inputs.Sources)
		})
	}
}

type suppliedBaseRead struct {
	read  project.BaseRead
	cause error
}

func (s suppliedBaseRead) Base(fs.FS, *configpkg.Extends) (fs.FS, project.BaseInfo, []diag.Diagnostic) {
	return nil, project.BaseInfo{}, nil
}
func (s suppliedBaseRead) ReadBase(fs.FS, *configpkg.Extends) (project.BaseRead, error) {
	return s.read, s.cause
}

func TestRejectedReadContractStillClosesItsReturnedProvider(t *testing.T) {
	for _, kind := range []string{"provider-error", "diagnostic-error", "invalid-identity"} {
		t.Run(kind, func(t *testing.T) {
			closeCause := errors.New("rejected base close stopped")
			readCause := errors.New("base read stopped")
			owned := &ownedBaseFS{MemFS: project.MemFS{}, closeError: closeCause}
			source := suppliedBaseRead{read: project.BaseRead{FS: owned, Provider: "owned-fixture"}}
			switch kind {
			case "provider-error":
				source.cause = readCause
			case "diagnostic-error":
				source.read.Diagnostics = []diag.Diagnostic{{Rule: project.ExtendsUnavailable, Severity: diag.Error, File: "gantry.yaml", Message: "original provider details"}}
			case "invalid-identity":
				source.read.Provider = "bad/provider"
			}
			_, _, inputs, err := modelWithInputs(withBase(t), source)
			require.ErrorIs(t, err, closeCause)
			if source.cause != nil {
				require.ErrorIs(t, err, readCause)
			}
			assert.Equal(t, 1, owned.closes)
			assert.Empty(t, inputs.Sources)
		})
	}
}

type closingAliasFS struct {
	fs.FS
	closes *int
}

func (f closingAliasFS) Close() error                               { *f.closes++; return nil }
func (f closingAliasFS) ReadFile(name string) ([]byte, error)       { return fs.ReadFile(f.FS, name) }
func (f closingAliasFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(f.FS, name) }
func (f closingAliasFS) Stat(name string) (fs.FileInfo, error)      { return fs.Stat(f.FS, name) }

type ownedAliasSource struct {
	project.Vendored
	closes *int
}

func (s ownedAliasSource) ReadBase(app fs.FS, e *configpkg.Extends) (project.BaseRead, error) {
	read, err := s.Vendored.ReadBase(app, e)
	if err == nil {
		read.FS = closingAliasFS{FS: read.FS, closes: s.closes}
	}
	return read, err
}

func TestOwnedVendoredAliasRetainsMappingAndClosesAfterRevalidation(t *testing.T) {
	closes := 0
	_, _, inputs, err := modelWithInputs(withBase(t), ownedAliasSource{closes: &closes})
	require.NoError(t, err)
	assert.Equal(t, 1, closes)
	require.Len(t, inputs.Sources, 2)
	assert.Equal(t, ".gantry/base/suite", inputs.Sources[0].ProjectRoot)
	assert.Empty(t, inputs.Sources[0].Observations, "alias reads belong to the project authority")
	assert.True(t, slices.ContainsFunc(inputs.Sources[1].Observations, func(o readinputs.Observation) bool {
		return o.Path == ".gantry/base/suite/docs/design/rulings/no-accent.md" && o.Kind == "file"
	}))
}

func TestObservedModelKeepsInheritedRulesWithoutOwnRecordFiles(t *testing.T) {
	files := withBase(t)
	for name := range files {
		if strings.HasPrefix(name, "docs/design/") {
			delete(files, name)
		}
	}
	files["docs/design/rulings/.keep"] = []byte{}
	loaded, findings, err := project.LoadWith(files, project.Vendored{})
	require.NoError(t, err)
	require.NotNil(t, loaded.Extends)
	require.Contains(t, loaded.Rulings, "no-accent")
	assert.Empty(t, findings)
	_, legacy, err := modelFrom(files, project.Vendored{})
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(legacy.Rulings, func(r core.Ruling) bool { return r.ID == "no-accent" }), "the actual loaded rule must not disappear in a second files-only load")
	_, observed, _, err := modelWithInputs(files, project.Vendored{})
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(observed.Rulings, func(r core.Ruling) bool { return r.ID == "no-accent" }))
	for _, mode := range []bool{false, true} {
		response := callTool(t, files, Options{ReadOnly: true}, "gantry_ruling_for_platform", map[string]any{"ruling": "no-accent", "platform": "ios", "includeInputs": mode})
		assert.False(t, response.IsError, response.Content[0].Text)
	}
}
