// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/records"
)

const pin = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6"

// baseRuling is a ruled base ruling with a cell for web and ios.
const baseRuling = `---
id: no-accent
noun: No accent
status: ruled
owner: system
cells:
  web: "Grey."
  ios: "Grey."
assertions:
  - {kind: unit-test, ref: grey, platform: web}
---
Colour is for content.
`

// baseFiles is a base's folder: its gantry.yaml and one ruling.
func baseFiles() MemFS {
	return MemFS{
		"gantry.yaml":                        []byte("version: 1\nplatforms:\n  web: {}\n  ios: {}\n"),
		"docs/design/rulings/no-accent.md":   []byte(baseRuling),
		"docs/design/rulings/notes.txt":      []byte("not a ruling"),
		"docs/design/rulings/sub/nested.md":  []byte("a folder, not a ruling"),
		"docs/design/defects/D-0001.md":      []byte("not read"),
		"docs/design/generated/ledger.md":    []byte("not read"),
		"docs/design/rulings/.md":            []byte("no stem"),
		"docs/design/rulings/README.txt.bak": []byte("x"),
	}
}

// fakeSource serves fsys as the repository at the pin.
type fakeSource struct {
	fsys fs.FS
	info BaseInfo
	ds   []diag.Diagnostic
}

func (f fakeSource) Base(fs.FS, *config.Extends) (fs.FS, BaseInfo, []diag.Diagnostic) {
	return f.fsys, f.info, f.ds
}

// extending is an app's gantry.yaml that extends base suite, with more
// added to the block.
func extending(more string) string {
	return "version: 1\nextends:\n  name: suite\n  repo: https://example.com/suite.git\n  commit: " + pin + "\n" + more +
		"platforms:\n  web: {}\n"
}

func appFS(cfg string) MemFS {
	return MemFS{"gantry.yaml": []byte(cfg), "docs/design/rulings/.keep": nil}
}

func TestLoadBaseMergesRulings(t *testing.T) {
	p, ds, err := LoadWith(appFS(extending("")), fakeSource{fsys: baseFiles()})
	require.NoError(t, err)
	assert.Empty(t, ds)
	r := p.Rulings["no-accent"]
	require.NotNil(t, r)
	assert.Equal(t, "suite", r.Base)
	assert.True(t, IsBase(r))
	assert.Equal(t, "extends/suite/docs/design/rulings/no-accent.md", r.File)
	assert.Equal(t, ".gantry/base/suite/docs/design/rulings/no-accent.md", SourceFile(r))
	require.NotNil(t, p.Extends)
	assert.Equal(t, []string{"docs/design/rulings/no-accent.md", "gantry.yaml"}, sortedKeys(p.Extends.Files))
	assert.Equal(t, BaseDigest(p.Extends.Files), p.Extends.Digest)
	assert.Equal(t, []byte(baseRuling), p.Source(r.File))
	assert.Nil(t, p.Source("extends/suite/missing.md"))
	assert.Equal(t, []byte(extending("")), p.Source("gantry.yaml"))
	assert.NotContains(t, p.RecordFiles(), r.File, "a base ruling is not one of the project's files")
	own := &records.Ruling{ID: "x", File: "docs/design/rulings/x.md"}
	assert.Equal(t, own.File, SourceFile(own))
	assert.False(t, p.Exempted(own, ""))
}

func sortedKeys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestLoadBaseInAFolder(t *testing.T) {
	repo := MemFS{}
	for k, v := range baseFiles() {
		repo["app-design/"+k] = v
	}
	p, ds, err := LoadWith(appFS(extending("  path: app-design\n")), fakeSource{fsys: repo})
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Contains(t, p.Rulings, "no-accent")
	assert.Equal(t, "base \"suite\" (path app-design)", p.Config.Extends.Label())

	_, ds, err = LoadWith(appFS(extending("  path: elsewhere\n")), fakeSource{fsys: repo})
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, config.ExtendsInvalid, ds[0].Rule)
	assert.Contains(t, ds[0].Message, "no folder elsewhere in https://example.com/suite.git at commit "+pin)
	assert.Equal(t, 2, ds[0].Line)
}

func TestLoadBaseProblems(t *testing.T) {
	withCfg := func(cfg string) MemFS {
		m := baseFiles()
		m["gantry.yaml"] = []byte(cfg)
		return m
	}
	badRuling := baseFiles()
	badRuling["docs/design/rulings/no-accent.md"] = []byte("---\nid: no-accent\nnoun: X\nstatus: nope\n---\n")
	misnamed := baseFiles()
	misnamed["docs/design/rulings/other.md"] = []byte(strings.Replace(baseRuling, "id: no-accent", "id: elsewhere", 1))
	noConfig := baseFiles()
	delete(noConfig, "gantry.yaml")
	for _, tc := range []struct {
		name string
		src  BaseSource
		want string
	}{
		{"source error", fakeSource{ds: []diag.Diagnostic{{Rule: ExtendsUnavailable, Severity: diag.Error}}}, ExtendsUnavailable},
		{"no fs", fakeSource{}, "the base could not be read"},
		{"no gantry.yaml", fakeSource{fsys: noConfig}, "no gantry.yaml in https://example.com/suite.git"},
		{"bad config", fakeSource{fsys: withCfg("version: 2\n")}, "extends/suite/gantry.yaml"},
		{"extends itself", fakeSource{fsys: withCfg(extending(""))}, `it extends "suite" itself`},
		{"bad content", fakeSource{fsys: withCfg("version: 1\ncontent: ../x\nplatforms: {web: {}}\n")}, "its content ../x is not a folder inside the base"},
		{"bad ruling", fakeSource{fsys: badRuling}, "extends/suite/docs/design/rulings/no-accent.md:4: status"},
		{"misnamed ruling", fakeSource{fsys: misnamed}, "(record-file-mismatch)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, ds, err := LoadWith(appFS(extending("")), tc.src)
			require.NoError(t, err)
			require.NotEmpty(t, ds)
			assert.Contains(t, ds[0].Rule+": "+ds[0].Message, tc.want)
			assert.Nil(t, p.Extends)
			assert.NotContains(t, p.Rulings, "no-accent")
		})
	}
}

func TestLoadBaseEmptyBase(t *testing.T) {
	// A base with no rulings folder loads, with no rulings.
	p, ds, err := LoadWith(appFS(extending("")), fakeSource{fsys: MemFS{"gantry.yaml": []byte("version: 1\nplatforms: {web: {}}\n")}})
	require.NoError(t, err)
	assert.Empty(t, ds)
	require.NotNil(t, p.Extends)
	assert.Empty(t, p.Rulings)
}

func TestLoadBaseReadErrors(t *testing.T) {
	repo := MemFS{}
	for k, v := range baseFiles() {
		repo["app-design/"+k] = v
	}
	for _, fail := range []string{"app-design", "gantry.yaml", "docs/design/rulings", "docs/design/rulings/no-accent.md"} {
		cfg, fsys := extending(""), fs.FS(failFS{baseFiles(), fail})
		if fail == "app-design" {
			cfg, fsys = extending("  path: app-design\n"), failFS{repo, fail}
		}
		_, _, err := LoadWith(appFS(cfg), fakeSource{fsys: fsys})
		require.Error(t, err, fail)
		assert.Contains(t, err.Error(), "boom")
	}
	// The app's vendored copy cannot be read.
	app := appFS(extending(""))
	app[".gantry/base/suite/gantry.yaml"] = []byte("x")
	_, _, err := LoadWith(failFS{app, ".gantry/base/suite/gantry.yaml"}, fakeSource{fsys: baseFiles()})
	require.Error(t, err)
}

func TestLoadBaseOverridesAndExemptions(t *testing.T) {
	more := `  overrides:
    - {ruling: no-accent, reason: The kiosk is branded.}
    - {ruling: missing, reason: x}
    - {ruling: unstated, reason: x}
  exempt:
    - {ruling: no-accent, reason: x}
    - {ruling: nothing, reason: x}
    - {ruling: second, platforms: [ios], reason: x}
`
	base := baseFiles()
	base["docs/design/rulings/second.md"] = []byte(strings.NewReplacer("no-accent", "second", "No accent", "Second").Replace(baseRuling))
	base["docs/design/rulings/unstated.md"] = []byte(strings.NewReplacer("no-accent", "unstated", "No accent", "Unstated").Replace(baseRuling))
	app := appFS(extending(more))
	app["docs/design/rulings/no-accent.md"] = []byte("---\nid: no-accent\nnoun: Own\nstatus: proposed\n---\n")
	p, ds, err := LoadWith(app, fakeSource{fsys: base})
	require.NoError(t, err)
	var msgs []string
	for _, d := range ds {
		assert.Equal(t, config.ExtendsInvalid, d.Rule)
		msgs = append(msgs, d.Path+": "+d.Message)
	}
	assert.ElementsMatch(t, []string{
		`extends.overrides: extends.overrides: base "suite" has no ruling missing`,
		"extends.overrides: extends.overrides: no ruling of this project restates unstated; add rulings/unstated.md, or remove the override",
		"extends.exempt: extends.exempt: no-accent is overridden, so this project's own ruling is followed; exempt it there or drop the override",
		`extends.exempt: extends.exempt: base "suite" has no ruling nothing`,
		"extends.exempt: extends.exempt: platform ios is not one gantry.yaml configures",
	}, msgs)
	assert.Equal(t, "Own", p.Rulings["no-accent"].Noun, "the override is the project's own ruling")
	assert.Equal(t, "suite", p.Rulings["second"].Base)
	assert.True(t, p.Exempted(p.Rulings["second"], "ios"))
	assert.False(t, p.Exempted(p.Rulings["second"], "web"))
	assert.False(t, p.Exempted(p.Rulings["second"], ""))
	assert.False(t, p.Exempted(p.Rulings["no-accent"], ""), "the project's own ruling is never exempt")
	_, ok := p.Extends.Exempted(p.Rulings["second"])
	assert.True(t, ok)
	_, ok = (*BaseInfo)(nil).Exempted(p.Rulings["second"])
	assert.False(t, ok)
}

func TestLoadBaseOverrideMissing(t *testing.T) {
	app := appFS(extending(""))
	app["docs/design/rulings/no-accent.md"] = []byte("---\nid: no-accent\nnoun: Own\nstatus: proposed\n---\n")
	p, ds, err := LoadWith(app, fakeSource{fsys: baseFiles()})
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, ExtendsOverrideMissing, ds[0].Rule)
	assert.Equal(t, "docs/design/rulings/no-accent.md", ds[0].File)
	assert.Equal(t, 2, ds[0].Line)
	assert.Equal(t, "Own", p.Rulings["no-accent"].Noun)
}

func TestLoadBaseExemptAll(t *testing.T) {
	p, ds, err := LoadWith(appFS(extending("  exempt:\n    - {ruling: no-accent, reason: x}\n")), fakeSource{fsys: baseFiles()})
	require.NoError(t, err)
	assert.Empty(t, ds)
	r := p.Rulings["no-accent"]
	assert.True(t, p.Exempted(r, ""))
	assert.True(t, p.Exempted(r, "web"))
}

func TestLoadNilSourceSkipsTheBase(t *testing.T) {
	p, ds, err := LoadWith(appFS(extending("")), nil)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Nil(t, p.Extends)
	assert.Empty(t, p.Rulings)
}

// vendored is an app with a vendored copy of baseFiles' rulings and a lock
// recording its digest.
func vendored(t *testing.T) MemFS {
	t.Helper()
	app := appFS(extending(""))
	p, _, err := LoadWith(app, fakeSource{fsys: baseFiles()})
	require.NoError(t, err)
	for name, data := range p.Extends.Files {
		app[VendorPath("suite")+"/"+name] = data
	}
	app[LockFile] = Lock(p.Extends)
	return app
}

func TestVendoredSource(t *testing.T) {
	app := vendored(t)
	p, ds, err := Load(app) // DefaultBase is Vendored
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, ".gantry/base/suite", p.Extends.Vendored)
	assert.Contains(t, p.Rulings, "no-accent")
	assert.Contains(t, string(app[LockFile]), `"digest": "sha256:`)
	assert.NotContains(t, string(app[LockFile]), `"path"`, "a base at the root has no path")

	// Without a copy, a build with no git cannot read the base.
	_, ds, err = Load(appFS(extending("")))
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, ExtendsUnsupported, ds[0].Rule)
	assert.Contains(t, ds[0].Message, "run gantry extends vendor and commit .gantry/base/suite/ and gantry.lock.json")
}

func TestVendoredCopyChecks(t *testing.T) {
	stale := func(app MemFS, src BaseSource) string {
		t.Helper()
		_, ds, err := LoadWith(app, src)
		require.NoError(t, err)
		for _, d := range ds {
			if d.Rule == ExtendsVendorStale {
				return d.Message
			}
		}
		return ""
	}
	// Read from the copy: checked against the lock.
	app := vendored(t)
	assert.Empty(t, stale(app, Vendored{}))
	edited := vendored(t)
	edited[".gantry/base/suite/docs/design/rulings/no-accent.md"] = []byte(strings.Replace(baseRuling, "Grey.", "Blue.", 1))
	assert.Contains(t, stale(edited, Vendored{}), "a file there was edited, added or removed")
	added := vendored(t)
	added[".gantry/base/suite/extra.md"] = []byte("x")
	assert.Contains(t, stale(added, Vendored{}), "a file there was edited, added or removed")
	noLock := vendored(t)
	delete(noLock, LockFile)
	assert.Contains(t, stale(noLock, Vendored{}), "there is no gantry.lock.json")
	badLock := vendored(t)
	badLock[LockFile] = []byte("{")
	assert.Contains(t, stale(badLock, Vendored{}), "gantry.lock.json does not parse")
	otherPin := vendored(t)
	otherPin[LockFile] = []byte(strings.Replace(string(otherPin[LockFile]), pin, strings.Repeat("a", 40), 1))
	assert.Contains(t, stale(otherPin, Vendored{}), "gantry.lock.json was written for base \"suite\" (https://example.com/suite.git at commit aaaa")

	// Read from git at the pin: the copy is checked against the files read.
	assert.Empty(t, stale(vendored(t), fakeSource{fsys: baseFiles()}))
	assert.Contains(t, stale(edited, fakeSource{fsys: baseFiles()}), "is not the base at the pinned commit "+pin)
	// No copy: nothing to check.
	assert.Empty(t, stale(appFS(extending("")), fakeSource{fsys: baseFiles()}))
	// A working tree read in place of the pin checks nothing.
	assert.Empty(t, stale(edited, fakeSource{fsys: baseFiles(), info: BaseInfo{Local: "/src/suite"}}))
}

func TestVendoredSourceInAFolder(t *testing.T) {
	// A copy is the base's folder: the loader does not descend into path.
	app := vendored(t)
	app["gantry.yaml"] = []byte(extending("  path: app-design\n"))
	lock := strings.Replace(string(app[LockFile]), `"commit": "`+pin+`",`, `"commit": "`+pin+`",
    "path": "app-design",`, 1)
	app[LockFile] = []byte(lock)
	p, ds, err := Load(app)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Contains(t, p.Rulings, "no-accent")
}

func TestWhere(t *testing.T) {
	e := &config.Extends{Repo: "r", Commit: "c"}
	assert.Equal(t, "the vendored copy in .gantry/base/x/", where(e, BaseInfo{Vendored: ".gantry/base/x"}))
	assert.Equal(t, "the working tree at /w", where(e, BaseInfo{Local: "/w"}))
	assert.Equal(t, "r at commit c", where(e, BaseInfo{}))
	assert.Equal(t, "", pathNote(""))
	assert.Equal(t, ", path p", pathNote("p"))
}

func TestInVendorAndDigest(t *testing.T) {
	assert.True(t, InVendor(".gantry/base/suite/gantry.yaml"))
	assert.True(t, InVendor(".gantry/base"))
	assert.False(t, InVendor(".gantry/lint.baseline.json"))
	assert.False(t, InVendor("docs/.gantry/base/x"))
	// CRLF counts as LF, and the digest is of the paths and the contents.
	a := BaseDigest(map[string][]byte{"a": []byte("x\n")})
	assert.Equal(t, a, BaseDigest(map[string][]byte{"a": []byte("x\r\n")}))
	assert.NotEqual(t, a, BaseDigest(map[string][]byte{"b": []byte("x\n")}))
	assert.True(t, strings.HasPrefix(a, "sha256:"))
}

func TestVendoredFilesErrors(t *testing.T) {
	files, err := VendoredFiles(MemFS{}, "suite")
	require.NoError(t, err)
	assert.Nil(t, files)
	_, err = VendoredFiles(failFS{MemFS{".gantry/base/suite/a": []byte("x")}, ".gantry/base/suite/a"}, "suite")
	require.Error(t, err)
	// A file named like the folder is no copy.
	files, err = VendoredFiles(fstest.MapFS{".gantry/base/suite": {Data: []byte("x")}}, "suite")
	require.NoError(t, err)
	assert.Nil(t, files)
}

func TestReread(t *testing.T) {
	repo := MemFS{}
	for k, v := range baseFiles() {
		repo["app-design/"+k] = v
	}
	p, ds, err := LoadWith(appFS(extending("  path: app-design\n")), fakeSource{fsys: repo})
	require.NoError(t, err)
	require.Empty(t, ds)
	// The project's own files alone, in memory: no git, no copy, no lock.
	own := MemFS(maps.Clone(p.Sources))
	own["docs/design/rulings/.keep"] = nil
	again, ds, err := LoadWith(own, Reread(p))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Contains(t, again.Rulings, "no-accent")
	assert.Equal(t, p.Extends.Digest, again.Extends.Digest)

	plain, _, err := Load(appFS("version: 1\nplatforms:\n  web: {}\n"))
	require.NoError(t, err)
	assert.Nil(t, Reread(plain))
}
