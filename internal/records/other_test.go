// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePrimer(t *testing.T) {
	p, ds := ParsePrimer("primers/ios.md", []byte(`---
platform: ios
lines:
  - id: frontmatter-hit-test
    wrong: Drawing the door and hoping taps reach it
    right: Probe the hit target
    reference: "@ruling:editability"
    why: The drawn bar eats clicks
    defect: D-0042
  - { id: second, wrong: a, right: b }
---
Free prose about iOS.
`))
	require.Empty(t, ds)
	assert.Equal(t, "ios", p.Platform)
	assert.Equal(t, "primers/ios.md", p.File)
	assert.Equal(t, "Free prose about iOS.\n", string(p.Body))
	require.Len(t, p.Lines, 2)
	assert.Equal(t, PrimerLine{
		ID: "frontmatter-hit-test", Wrong: "Drawing the door and hoping taps reach it", Right: "Probe the hit target",
		Reference: "@ruling:editability", Why: "The drawn bar eats clicks", Defect: "D-0042",
	}, p.Lines[0])
	assert.Equal(t, "", p.Lines[1].Defect)
}

func TestParsePrimerSchemaViolations(t *testing.T) {
	tests := []struct{ name, fm, path, contains string }{
		{"no platform", "lines: []", "", "platform"},
		{"line without wrong", "platform: ios\nlines: [{id: a, right: b}]", "lines[0]", "wrong"},
		{"line bad id", "platform: ios\nlines: [{id: Not Kebab, wrong: a, right: b}]", "lines[0].id", "does not match"},
		{"line unknown key", "platform: ios\nlines: [{id: a, wrong: a, right: b, x: y}]", "lines[0].x", "unknown key"},
		{"unknown key", "platform: ios\ncolour: red", "colour", "unknown key"},
	}
	for _, tt := range tests {
		p, ds := ParsePrimer("p.md", []byte("---\n"+tt.fm+"\n---\n"))
		assert.Nil(t, p, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, "schema-invalid", ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
	}
	_, ds := ParsePrimer("p.md", []byte("platform: ios\n"))
	require.Len(t, ds, 1)
	assert.Equal(t, "frontmatter-invalid", ds[0].Rule)
}

func TestParsePass(t *testing.T) {
	p, ds := ParsePass("passes/037-editor-iphone/pass.md", []byte(`---
id: "037"
title: Editor iPhone
date: 2026-09-15
apps: [edit]
platforms: [ios]
appearances: [light, dark]
status: landed
rulings: [mobile-tab-bar]
defects: [D-0042]
---
The README.
`))
	require.Empty(t, ds)
	assert.Equal(t, Pass{
		ID: "037", Title: "Editor iPhone", Date: "2026-09-15", Status: "landed",
		Apps: []string{"edit"}, Platforms: []string{"ios"}, Appearances: []string{"light", "dark"},
		Rulings: []string{"mobile-tab-bar"}, Defects: []string{"D-0042"},
		Body: []byte("The README.\n"), BodyLine: 12, File: "passes/037-editor-iphone/pass.md",
		Lines: p.Lines,
	}, *p)
	assert.Equal(t, 5, p.Lines["apps[0]"])
}

func TestParsePassSchemaViolations(t *testing.T) {
	tests := []struct{ name, fm, path, contains string }{
		{"missing status", "id: \"1\"\ntitle: t\ndate: 2026-01-01", "", "status"},
		{"bad status", "id: \"1\"\ntitle: t\ndate: 2026-01-01\nstatus: done", "status", "must be one of"},
		{"numeric id", "id: 37\ntitle: t\ndate: 2026-01-01\nstatus: open", "id", "string"},
		{"bad date", "id: \"1\"\ntitle: t\ndate: soon\nstatus: open", "date", "does not match"},
	}
	for _, tt := range tests {
		p, ds := ParsePass("p.md", []byte("---\n"+tt.fm+"\n---\n"))
		assert.Nil(t, p, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, "schema-invalid", ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
	}
	_, ds := ParsePass("p.md", nil)
	require.Len(t, ds, 1)
	assert.Equal(t, "frontmatter-invalid", ds[0].Rule)
}

const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParseManifest(t *testing.T) {
	m, ds := ParseManifest("evidence/manifest.yaml", []byte(`frames:
  - id: 037-ios-01-places
    sha256: `+sha+`
    bytes: 1024
    mime: image/png
    width: 1206
    height: 2622
    platform: ios
    device: iPhone 17 Pro
    appearance: dark
    app: edit
    pass: "037"
    commit: abc1234
    dirty: true
    note: first
  - { id: other, sha256: `+sha+`, bytes: 1, mime: image/png }
`))
	require.Empty(t, ds)
	assert.Equal(t, "evidence/manifest.yaml", m.File)
	require.Len(t, m.Frames, 2)
	assert.Equal(t, Frame{
		ID: "037-ios-01-places", SHA256: sha, MIME: "image/png", Platform: "ios", Device: "iPhone 17 Pro",
		Appearance: "dark", App: "edit", Pass: "037", Commit: "abc1234", Note: "first",
		Bytes: 1024, Width: 1206, Height: 2622, Dirty: true,
	}, m.Frames[0])
	assert.False(t, m.Frames[1].Dirty)
}

func TestParseManifestEmpty(t *testing.T) {
	m, ds := ParseManifest("m.yaml", []byte("frames: []\n"))
	require.Empty(t, ds)
	assert.Empty(t, m.Frames)
}

func TestParseManifestViolations(t *testing.T) {
	tests := []struct {
		name, src, rule, path, contains string
	}{
		{"empty file", "", "schema-invalid", "", "frames"},
		{"no sha", "frames: [{id: a, bytes: 1, mime: x}]", "schema-invalid", "frames[0]", "sha256"},
		{"short sha", "frames: [{id: a, sha256: abc, bytes: 1, mime: x}]", "schema-invalid", "frames[0].sha256", "does not match"},
		{"upper sha", "frames: [{id: a, sha256: " + "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789" + ", bytes: 1, mime: x}]", "schema-invalid", "frames[0].sha256", "does not match"},
		{"negative bytes", "frames: [{id: a, sha256: " + sha + ", bytes: -1, mime: x}]", "schema-invalid", "frames[0].bytes", "minimum"},
		{"unknown key", "frames: [{id: a, sha256: " + sha + ", bytes: 1, mime: x, colour: y}]", "schema-invalid", "frames[0].colour", "unknown key"},
		{"top unknown", "frames: []\nextra: 1", "schema-invalid", "extra", "unknown key"},
		{"alias", "frames: []\nx: &a 1", "yaml-alias-not-allowed", "", "anchors"},
		{"syntax", "frames: [", "yaml-syntax", "", ""},
		{"duplicate key", "frames: []\nframes: []", "schema-invalid", "", "already defined"},
	}
	for _, tt := range tests {
		m, ds := ParseManifest("m.yaml", []byte(tt.src))
		assert.Nil(t, m, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, tt.rule, ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
	}
}

func TestParseManifestFigmaProvenance(t *testing.T) {
	m, ds := ParseManifest("evidence/manifest.yaml", []byte(`frames:
  - {id: captured, sha256: `+sha+`, bytes: 1, mime: image/png, platform: web}
  - id: designed
    sha256: `+sha+`
    bytes: 2
    mime: image/png
    source: figma
    figma: {file: ExampleKey, node: "1:2", version: "123", scale: 2}
    pass: "037"
`))
	require.Empty(t, ds)
	require.Len(t, m.Frames, 2)
	assert.Empty(t, m.Frames[0].Source, "older manifests retain the implicit capture source")
	assert.Nil(t, m.Frames[0].Figma)
	assert.Equal(t, "figma", m.Frames[1].Source)
	assert.Equal(t, &FigmaProvenance{File: "ExampleKey", Node: "1:2", Version: "123", Scale: 2}, m.Frames[1].Figma)
	assert.Empty(t, m.Frames[1].Platform)
	assert.Empty(t, m.Frames[1].Device)
}

func TestParseManifestRejectsInvalidFigmaProvenance(t *testing.T) {
	base := "frames: [{id: f, sha256: " + sha + ", bytes: 1, mime: image/png, "
	for _, fields := range []string{
		"source: figma",
		"source: figma, figma: {file: ExampleKey, node: '1:2'}",
		"figma: {file: ExampleKey, node: '1:2', version: '123'}",
		"source: capture, figma: {file: ExampleKey, node: '1:2', version: '123'}",
		"source: figma, figma: {file: 'https://figma.com/file/Example', node: '1:2', version: '123'}",
		"source: figma, figma: {file: ExampleKey, node: '1-2', version: '123'}",
		"source: figma, figma: {file: ExampleKey, node: '1:2', version: ''}",
		"source: figma, figma: {file: ExampleKey, node: '1:2', version: '123', scale: 5}",
		"source: figma, kind: clip, figma: {file: ExampleKey, node: '1:2', version: '123'}",
		"source: other",
	} {
		t.Run(fields, func(t *testing.T) {
			m, ds := ParseManifest("evidence/manifest.yaml", []byte(base+fields+"}]"))
			assert.Nil(t, m)
			require.NotEmpty(t, ds)
			assert.Equal(t, "schema-invalid", ds[0].Rule)
		})
	}
}
