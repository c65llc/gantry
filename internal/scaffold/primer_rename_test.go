// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

const (
	renamePrimer = "docs/design/primers/ios.md"
	renameDefect = "docs/design/defects/D-10.md"
	renameSource = "src/framing.go"
	renamePage   = "docs/design/generated/platforms/ios.md"
)

func renameFixture() project.MemFS {
	return project.MemFS{
		"gantry.yaml":     []byte(cfgWidth3 + "lint:\n  citations: ['src/**/*.go']\n"),
		renamePrimer:      []byte("---\nplatform: ios\nlines:\n  - {id: edge, wrong: Too close, right: Inset}\n  - {id: taken, wrong: T, right: R}\n---\nSee primer:ios:edge.\n"),
		renameDefect:      []byte("---\nid: D-10\ntitle: T\nstatus: open\nowes:\n  - {kind: primer, ref: {platform: ios, line: edge}}\n  - {kind: primer, ref: {platform: web, line: edge}}\n---\n"),
		renameSource:      []byte("// @primer:ios:edge and primer:web:edge\n// Ignore primer:ios:edge-long and xprimer:ios:edge.\n// See docs/design/generated/platforms/ios.md#primer-ios-edge.\n"),
		"src/binary.go":   []byte("primer:ios:edge\x00"),
		"docs/ignored.md": []byte("primer:ios:edge"),
	}
}

func TestRenamePrimerLine(t *testing.T) {
	m := renameFixture()
	r, err := RenamePrimerLine(load(t, m), "ios", "edge", "use-inset")
	require.NoError(t, err)
	assert.Equal(t, []string{renameDefect, renamePage, renamePrimer, renameSource}, r.Files())
	assert.Contains(t, string(m[renamePrimer]), "primer:ios:edge.")
	require.NoError(t, r.Apply(m))
	assert.Contains(t, string(m[renamePrimer]), "id: use-inset")
	assert.Contains(t, string(m[renamePrimer]), "primer:ios:use-inset.")
	assert.Contains(t, string(m[renameDefect]), "platform: ios, line: use-inset")
	assert.Contains(t, string(m[renameDefect]), "platform: web, line: edge")
	assert.Contains(t, string(m[renameSource]), "@primer:ios:use-inset and primer:web:edge")
	assert.Contains(t, string(m[renameSource]), "#primer-ios-use-inset.")
	assert.Contains(t, string(m[renameSource]), "primer:ios:edge-long and xprimer:ios:edge")
	assert.Contains(t, string(m[renamePage]), "#")
	assert.Contains(t, string(m[renamePage]), "primer-ios-use-inset")
	assert.Contains(t, string(m["src/binary.go"]), "primer:ios:edge")
	assert.Contains(t, string(m["docs/ignored.md"]), "primer:ios:edge")
}

func TestRenamePrimerValidation(t *testing.T) {
	p := load(t, renameFixture())
	for _, tc := range []struct{ platform, old, next, message string }{
		{"ios", "edge", "BAD", "kebab-case"},
		{"other", "edge", "new", "no primer"},
		{"ios", "unknown", "new", "expected one"},
		{"ios", "edge", "taken", "already exists"},
		{"ios", "edge", "edge", "same as"},
	} {
		_, err := RenamePrimerLine(p, tc.platform, tc.old, tc.next)
		assert.ErrorContains(t, err, tc.message)
	}
	for _, input := range []string{"primer:ios:", "primer:io/s:edge", "primer:ios/edge", "defect:D-10", "primer:ios:Edge", "primer:ios:edge:more"} {
		_, _, ok := PrimerAddress(input)
		assert.False(t, ok, input)
	}
	pf, id, ok := PrimerAddress("primer:ios:use-inset")
	assert.True(t, ok)
	assert.Equal(t, "ios", pf)
	assert.Equal(t, "use-inset", id)
}

type renameWrites struct{ project.MemFS }

func (m renameWrites) WriteFile(file string, data []byte) error {
	if file == renameSource {
		return errors.New("failed to write code")
	}
	return m.MemFS.WriteFile(file, data)
}

func TestRenameRefusesStaleSnapshotAndRestoresPriorWrites(t *testing.T) {
	m := renameFixture()
	r, err := RenamePrimerLine(load(t, m), "ios", "edge", "use-inset")
	require.NoError(t, err)
	orig := m[renameSource]
	m[renameSource] = []byte("// unrelated edit")
	assert.ErrorContains(t, r.Apply(m), "changed after")
	m[renameSource] = orig
	assert.ErrorContains(t, r.Apply(renameWrites{m}), "failed to write code")
	assert.Equal(t, renameFixture(), m)
}

func TestRewritePrimerTokenBoundaries(t *testing.T) {
	src := "primer:ios:edge. primer:ios:edge.extra fake@primer:ios:edge @primer:ios:edge"
	assert.Equal(t, "primer:ios:gap. primer:ios:edge.extra fake@primer:ios:edge @primer:ios:gap",
		rewritePrimerToken(src, "primer:ios:edge", "primer:ios:gap", func(i int) bool { return !continuesAddressBefore(src, i) }))
}

func TestRenameRefusesInvalidCitationGlob(t *testing.T) {
	p := load(t, renameFixture())
	p.Config.Citations = []string{"["}
	_, err := RenamePrimerLine(p, "ios", "edge", "use-inset")
	assert.ErrorContains(t, err, "citation glob")
}

func TestRenameRefusesProjectLoadErrorsBeforeWriting(t *testing.T) {
	m := renameFixture()
	m["docs/design/rulings/bad.md"] = []byte("bad record")
	_, err := RenamePrimerLine(load(t, m), "ios", "edge", "use-inset")
	assert.ErrorContains(t, err, "frontmatter-invalid")
}

func TestPrimerRenameLeavesSameFragmentOnOtherPages(t *testing.T) {
	m := renameFixture()
	m["gantry.yaml"] = []byte("version: 1\nplatforms:\n  ios: {}\n  ios-pro: {}\nlint:\n  citations: ['README.md']\n")
	m[renamePrimer] = []byte("---\nplatform: ios\nlines:\n  - {id: pro-edge, wrong: Too close, right: Inset}\n---\n")
	m["docs/design/primers/ios-pro.md"] = []byte("---\nplatform: ios-pro\nlines:\n  - {id: edge, wrong: Too close, right: Inset}\n---\n")
	m["README.md"] = []byte("[change](docs/design/generated/platforms/ios.md#primer-ios-pro-edge)\n" +
		"[keep](docs/design/generated/platforms/ios-pro.md#primer-ios-pro-edge)\n" +
		"[keep](https://example.com/docs/design/generated/platforms/ios.md#primer-ios-pro-edge)\n" +
		"[keep](#primer-ios-pro-edge)\n")
	r, err := RenamePrimerLine(load(t, m), "ios", "pro-edge", "safe-area")
	require.NoError(t, err)
	require.NoError(t, r.Apply(m))
	assert.Contains(t, string(m["README.md"]), "[change](docs/design/generated/platforms/ios.md#primer-ios-safe-area)")
	assert.Contains(t, string(m["README.md"]), "[keep](docs/design/generated/platforms/ios-pro.md#primer-ios-pro-edge)")
	assert.Contains(t, string(m["README.md"]), "https://example.com/docs/design/generated/platforms/ios.md#primer-ios-pro-edge")
	assert.Contains(t, string(m["README.md"]), "[keep](#primer-ios-pro-edge)")
	assert.True(t, linksToPlatform("link /docs/design/generated/platforms/ios.md", "README.md", renamePage))
	assert.True(t, linksToPlatform("see ../generated/platforms/ios.md", renamePrimer, renamePage))
}
