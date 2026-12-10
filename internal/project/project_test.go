// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

const minimalConfig = "version: 1\nplatforms:\n  web: {}\n  ios: {}\n"

const rulingSrc = `---
id: tab-bar
noun: Tab bar
status: ruled
apps: all
owner: split
cells:
  web: "a bar"
  ios: "a capsule"
assertions:
  - { kind: ui-test, ref: T.testA, platform: ios }
---
Body.
`

const defectSrc = `---
id: D-0001
title: First
platforms: [ios]
rulings: [tab-bar]
severity: blocking
class: unruled
status: open
---
`

const primerSrc = `---
platform: ios
lines: []
---
Prose.
`

const roundSrc = `---
id: "001"
title: First
date: 2026-11-01
status: open
apps: []
platforms: [ios]
appearances: [light]
rulings: [tab-bar]
defects: [D-0001]
---
`

// base is a project with one of each record.
func base() MemFS {
	return MemFS{
		"gantry.yaml":                          []byte(minimalConfig),
		"docs/design/rulings/tab-bar.md":       []byte(rulingSrc),
		"docs/design/defects/D-0001.md":        []byte(defectSrc),
		"docs/design/primers/ios.md":           []byte(primerSrc),
		"docs/design/passes/001-first/pass.md": []byte(roundSrc),
	}
}

func rules(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Rule)
	}
	return out
}

func TestLoadMinimal(t *testing.T) {
	p, ds, err := Load(base())
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Len(t, p.Rulings, 1)
	assert.Len(t, p.Defects, 1)
	assert.NotNil(t, p.Primers["ios"])
	assert.NotNil(t, p.Passes["001"])
	assert.NotNil(t, p.Manifest, "a missing manifest is an empty one")
	assert.Empty(t, p.Manifest.Frames)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", p.Rulings["tab-bar"].File)
	assert.Contains(t, p.Sources, "gantry.yaml")
	assert.Equal(t, []byte(rulingSrc), p.Sources["docs/design/rulings/tab-bar.md"])
	assert.Equal(t, []string{
		"docs/design/defects/D-0001.md",
		"docs/design/passes/001-first/pass.md",
		"docs/design/primers/ios.md",
		"docs/design/rulings/tab-bar.md",
	}, p.RecordFiles())
}

func TestLoadManifestPresent(t *testing.T) {
	m := base()
	m["docs/design/evidence/manifest.yaml"] = []byte("frames: []\n")
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Contains(t, p.RecordFiles(), "docs/design/evidence/manifest.yaml")

	m["docs/design/evidence/manifest.yaml"] = []byte("frames: 3\n")
	_, ds, err = Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"schema-invalid"}, rules(ds))
	assert.Equal(t, "docs/design/evidence/manifest.yaml", ds[0].File)
}

func TestLoadIDFileMismatch(t *testing.T) {
	m := base()
	delete(m, "docs/design/rulings/tab-bar.md")
	m["docs/design/rulings/a.md"] = []byte(rulingSrc[:0] + "---\nid: b" + rulingSrc[len("---\nid: tab-bar"):])
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"record-file-mismatch"}, rules(ds))
	assert.Equal(t, "docs/design/rulings/a.md", ds[0].File)
	assert.Contains(t, p.Rulings, "b", "keyed by front-matter id")
}

func TestLoadDefectProblems(t *testing.T) {
	m := base()
	m["docs/design/defects/X-1.md"] = []byte("---\nid: X-1" + defectSrc[len("---\nid: D-0001"):])
	m["docs/design/defects/D-0002.md"] = []byte("---\nid: D-0003" + defectSrc[len("---\nid: D-0001"):])
	p, ds, err := Load(m)
	require.NoError(t, err)
	got := map[string]string{}
	for _, d := range ds {
		got[d.File+" "+d.Rule] = d.Message
	}
	assert.Contains(t, got, "docs/design/defects/X-1.md defect-id-invalid")
	assert.Contains(t, got, "docs/design/defects/D-0002.md record-file-mismatch")
	assert.Len(t, ds, 2)
	assert.Contains(t, p.Defects, "D-0003")
}

func TestLoadFirstRecordWinsAKey(t *testing.T) {
	m := base()
	m["docs/design/rulings/a.md"] = []byte(rulingSrc) // id tab-bar again
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"record-file-mismatch"}, rules(ds))
	assert.Equal(t, "docs/design/rulings/a.md", p.Rulings["tab-bar"].File, "sorted order: a.md first")
}

func TestLoadUnknownPlatformPrimer(t *testing.T) {
	m := base()
	m["docs/design/primers/beos.md"] = []byte("---\nplatform: beos\nlines: []\n---\n")
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"unknown-platform"}, rules(ds))
	assert.Equal(t, "docs/design/primers/beos.md", ds[0].File)
	assert.NotContains(t, p.Primers, "beos")
}

func TestLoadRecordParseErrorsCarryRootRelativeFile(t *testing.T) {
	m := base()
	m["docs/design/rulings/bad.md"] = []byte("no front matter\n")
	m["docs/design/defects/bad.md"] = []byte("no front matter\n")
	m["docs/design/primers/web.md"] = []byte("no front matter\n")
	m["docs/design/passes/002-bad/pass.md"] = []byte("no front matter\n")
	p, ds, err := Load(m)
	require.NoError(t, err)
	require.Len(t, ds, 4)
	for _, d := range ds {
		assert.Contains(t, d.File, "docs/design/")
	}
	assert.Len(t, p.Rulings, 1)
	assert.Len(t, p.Defects, 1)
	assert.Len(t, p.Passes, 1)
	assert.NotContains(t, p.Primers, "web")
	assert.Contains(t, p.RecordFiles(), "docs/design/rulings/bad.md")
}

func TestLoadIgnoresStrays(t *testing.T) {
	m := base()
	m["docs/design/rulings/README.txt"] = []byte("x")
	m["docs/design/rulings/sub/deep.md"] = []byte("x")
	m["docs/design/passes/README.md"] = []byte("x")
	m["docs/design/passes/003-nopass/notes.md"] = []byte("x")
	_, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
}

func TestLoadContentMissing(t *testing.T) {
	p, ds, err := Load(MemFS{"gantry.yaml": []byte(minimalConfig)})
	require.NoError(t, err)
	require.NotNil(t, p)
	require.Len(t, ds, 1)
	assert.Equal(t, "content-missing", ds[0].Rule)
	assert.Equal(t, diag.Error, ds[0].Severity)
	assert.Equal(t, "gantry.yaml", ds[0].File)
	assert.Equal(t, "content", ds[0].Path)
	assert.Equal(t, diag.DocsURL("content-missing"), ds[0].Docs)
	assert.Empty(t, p.Rulings)
	assert.NotNil(t, p.Manifest)
}

func TestLoadContentPathInvalid(t *testing.T) {
	for _, c := range []string{"../out", "/abs", `a\b`} {
		p, ds, err := Load(MemFS{"gantry.yaml": []byte(minimalConfig + "content: '" + c + "'\n")})
		require.NoError(t, err, c)
		require.NotNil(t, p, c)
		assert.Equal(t, []string{"path-invalid"}, rules(ds), c)
	}
}

func TestLoadNoProject(t *testing.T) {
	_, _, err := Load(MemFS{})
	require.ErrorIs(t, err, ErrNoProject)
}

func TestLoadBadConfig(t *testing.T) {
	p, ds, err := Load(MemFS{"gantry.yaml": []byte("version: [\n")})
	require.NoError(t, err)
	assert.Nil(t, p)
	assert.NotEmpty(t, ds)
}

func TestLoadSiblingsStarboard(t *testing.T) {
	m := base()
	m["starboard.yaml"] = []byte("version: 1\n")
	m["docs/flows/screens.yaml"] = []byte(`screens:
  trip.timeline:
    layout:
      - name: header
        children:
          - { name: add }
      - name: list
        item: { name: row }
    layouts:
      web-wide:
        - name: sidebar
  trip.empty: {}
widgets:
  price-card:
    layout:
      - region: card
        children:
          - {region: choose}
        item: {region: row}
`)
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]map[string]bool{"price-card": {"card": true, "choose": true, "row": true}}, p.Siblings.Widgets)
	require.NotNil(t, p.Siblings.Screens)
	assert.True(t, p.Siblings.Screens["trip.timeline"]["add"])
	assert.True(t, p.Siblings.Screens["trip.timeline"]["row"], "item regions count")
	assert.True(t, p.Siblings.Screens["trip.timeline"]["sidebar"], "layout overrides count")
	assert.False(t, p.Siblings.Screens["trip.timeline"]["nope"])
	assert.NotNil(t, p.Siblings.Screens["trip.empty"], "a screen with no regions is still a screen")
	assert.False(t, p.Siblings.Airframe)
	assert.Contains(t, p.Sources, "docs/flows/screens.yaml")
}

func TestLoadSiblingsContentOverride(t *testing.T) {
	m := base()
	m["starboard.yaml"] = []byte("version: 1\ncontent: docs/sb\n")
	m["docs/sb/screens.yaml"] = []byte("screens:\n  a.b:\n    layout: [{name: x}]\n")
	p, _, err := Load(m)
	require.NoError(t, err)
	assert.True(t, p.Siblings.Screens["a.b"]["x"])
}

func TestLoadSiblingsStarboardWithoutRegistry(t *testing.T) {
	m := base()
	m["starboard.yaml"] = []byte("version: 1\n")
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Nil(t, p.Siblings.Screens, "no registry: nothing to resolve against")
}

func TestLoadSiblingsUnreadable(t *testing.T) {
	for name, files := range map[string]MemFS{
		"bad starboard.yaml": {"starboard.yaml": []byte("content: [\n")},
		"bad screens.yaml":   {"starboard.yaml": []byte("version: 1\n"), "docs/flows/screens.yaml": []byte("screens: [\n")},
		"wrong shape":        {"starboard.yaml": []byte("version: 1\n"), "docs/flows/screens.yaml": []byte("screens: 3\n")},
		"escaping content":   {"starboard.yaml": []byte("content: ../x\n")},
	} {
		t.Run(name, func(t *testing.T) {
			m := base()
			for k, v := range files {
				m[k] = v
			}
			p, ds, err := Load(m)
			require.NoError(t, err)
			require.Len(t, ds, 1)
			assert.Equal(t, "sibling-unreadable", ds[0].Rule)
			assert.Equal(t, diag.Info, ds[0].Severity)
			assert.Nil(t, p.Siblings.Screens)
		})
	}
}

func TestLoadNoSiblings(t *testing.T) {
	p, _, err := Load(base())
	require.NoError(t, err)
	assert.Nil(t, p.Siblings.Screens)
	assert.False(t, p.Siblings.Airframe)
}

func TestLoadAirframe(t *testing.T) {
	m := base()
	m["airframe.yaml"] = []byte("version: 1\n")
	p, _, err := Load(m)
	require.NoError(t, err)
	assert.True(t, p.Siblings.Airframe)
}

// failFS fails every read of one name with a non-ENOENT error.
type failFS struct {
	fs.FS
	name string
}

func (f failFS) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, errors.New("boom")
	}
	return f.FS.Open(name)
}

func TestLoadReadErrors(t *testing.T) {
	for _, name := range []string{
		"gantry.yaml", "docs/design", "docs/design/rulings", "docs/design/rulings/tab-bar.md",
		"docs/design/defects", "docs/design/primers", "docs/design/passes",
		"docs/design/passes/001-first/pass.md", "docs/design/evidence/manifest.yaml",
		"starboard.yaml", "docs/flows/screens.yaml", "airframe.yaml",
	} {
		t.Run(name, func(t *testing.T) {
			m := base()
			m["starboard.yaml"] = []byte("version: 1\n")
			m["docs/flows/screens.yaml"] = []byte("screens: {}\n")
			m["airframe.yaml"] = []byte("version: 1\n")
			m["docs/design/evidence/manifest.yaml"] = []byte("frames: []\n")
			p, _, err := Load(failFS{m, name})
			require.Error(t, err)
			assert.Nil(t, p)
		})
	}
}

func TestLoadFromFstest(t *testing.T) {
	m := fstest.MapFS{
		"gantry.yaml":                    {Data: []byte(minimalConfig)},
		"docs/design/rulings/tab-bar.md": {Data: []byte(rulingSrc)},
	}
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Len(t, p.Rulings, 1)
}

func TestLoadKeepsEveryPass(t *testing.T) {
	m := base()
	m["docs/design/passes/001-again/pass.md"] = []byte(roundSrc)
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	require.Len(t, p.PassList, 2, "a duplicate id stays in PassList")
	assert.Equal(t, "docs/design/passes/001-again/pass.md", p.PassList[0].File)
	assert.Equal(t, "docs/design/passes/001-first/pass.md", p.PassList[1].File)
	assert.Equal(t, "docs/design/passes/001-again/pass.md", p.Passes["001"].File, "the map keeps the first")
}

func TestDefectNames(t *testing.T) {
	m := base()
	m["docs/design/defects/D-0002.md"] = []byte("---\nid: D-0007\ntitle: T\nstatus: open\n---\n")
	m["docs/design/defects/D-0012b.md"] = []byte("---\nid: [\n---\n")
	m["docs/design/rulings/D-0099.md"] = []byte("not a defect\n")
	p, _, err := Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"D-0001", "D-0002", "D-0007", "D-0012b"}, p.DefectNames())
}

func TestStarboardRegistry(t *testing.T) {
	for cfg, want := range map[string]string{
		"":                 "docs/flows/screens.yaml",
		"content: ui/x/\n": "ui/x/screens.yaml",
	} {
		name, why := StarboardRegistry([]byte(cfg))
		assert.Empty(t, why)
		assert.Equal(t, want, name)
	}
	for _, cfg := range []string{"content: [\n", "content: ../x\n", "content: 'a\\b'\n"} {
		name, why := StarboardRegistry([]byte(cfg))
		assert.NotEmpty(t, why, cfg)
		assert.Empty(t, name)
	}
}
