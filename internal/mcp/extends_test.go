// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/project"
)

// withBase is minimal extending base suite, read from its vendored copy,
// whose one ruling, no-accent, the project does not follow on android.
func withBase(t *testing.T) project.MemFS {
	t.Helper()
	old := project.DefaultBase
	project.DefaultBase = project.Vendored{}
	t.Cleanup(func() { project.DefaultBase = old })
	const pin = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6"
	base := map[string][]byte{
		"gantry.yaml":                      []byte("version: 1\nplatforms: {web: {}, ios: {}}\n"),
		"docs/design/rulings/no-accent.md": []byte("---\nid: no-accent\nnoun: No accent\nstatus: proposed\ncells:\n  ios: Grey.\n---\n"),
	}
	fsys := minimal(t)
	fsys["gantry.yaml"] = []byte(strings.Replace(string(fsys["gantry.yaml"]), "version: 1\n",
		"version: 1\nextends:\n  name: suite\n  repo: https://example.com/suite.git\n  commit: "+pin+"\n"+
			"  exempt:\n    - {ruling: no-accent, platforms: [android], reason: The system draws it.}\n", 1))
	for name, data := range base {
		fsys[project.VendorPath("suite")+"/"+name] = data
	}
	fsys[project.LockFile] = project.Lock(&project.BaseInfo{Name: "suite", Repo: "https://example.com/suite.git", Commit: pin, Digest: project.BaseDigest(base)})
	return fsys
}

func TestBaseRulingForPlatform(t *testing.T) {
	fsys := withBase(t)
	var got rulingForPlatform
	ok(t, fsys, "gantry_ruling_for_platform", map[string]any{"ruling": "no-accent", "platform": "ios"}, &got)
	assert.Equal(t, "suite", got.Ruling.Base)
	assert.Equal(t, ".gantry/base/suite/docs/design/rulings/no-accent.md", got.Ruling.Source)
	require.NotNil(t, got.Ruling.Exempt)
	assert.Equal(t, []string{"android"}, got.Ruling.Exempt.Platforms)
	assert.Equal(t, "Grey.", got.Value)
	assert.NotEmpty(t, got.RecordVersion, "a base ruling has a version, from the base")

	var shown struct {
		Base string `json:"base"`
		File string `json:"file"`
	}
	raw := ok(t, fsys, "gantry_show", map[string]any{"ref": "no-accent"}, &json.RawMessage{})
	require.NoError(t, json.Unmarshal([]byte(raw), &shown))
	assert.Equal(t, "suite", shown.Base)
}

func TestBaseRulingAmendRefused(t *testing.T) {
	fsys := withBase(t)
	before := maps.Clone(fsys)
	msg := refused(t, fsys, writeOpts, "gantry_ruling_amend", map[string]any{"ruling": "no-accent", "summary": "S", "replaces": "none"})
	assert.Contains(t, msg, `ruling no-accent is base "suite"'s`)
	assert.Contains(t, msg, "gantry extends update")
	msg = refused(t, fsys, writeOpts, "gantry_ruling_new", map[string]any{"id": "no-accent", "noun": "N"})
	assert.Contains(t, msg, "extends.overrides")
	assert.Equal(t, before, fsys)
}

type rootedFS struct{ project.MemFS }

func (rootedFS) Root() string { return "/app" }

func TestOverlayRoot(t *testing.T) {
	assert.Equal(t, "", overlay{base: project.MemFS{}}.Root())
	assert.Equal(t, "/app", overlay{base: rootedFS{}}.Root())
}

func TestEditErrorReadOnly(t *testing.T) {
	err := editError(fmt.Errorf("op 0: %w", core.ErrReadOnly), "ruling \"x\"")
	assert.ErrorContains(t, err, "read-only here")
}
