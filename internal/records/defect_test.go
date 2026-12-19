// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// specDefect is the design spec's section 6.3 defect, verbatim.
const specDefect = `---
id: D-0042
title: The frontmatter door is not reachable on iOS
platforms: [ios]
apps: [edit]             # optional
rulings: [editability, naming-labels]
severity: blocking
class: unseen
status: open             # open | fixed (code landed) | closed (owes discharged) | wontfix (with reason)
frames: ["031-ios-06-metadata-sheet"]
issue: 2451              # optional
owes:
  - kind: assertion      # gate | primer | assertion | amendment
    ref: { kind: ui-test, ref: FrontmatterDoorIOSTests.testHitProbeReachesTheDoor, platform: ios }
  - kind: primer
    ref: { platform: ios, line: frontmatter-hit-test }
  # a gate owe names a CHECK inside a gate, never just the gate: { kind: gate, ref: "chrome#pattern-has-row" }
---
What the frame shows and what the ruling says instead. Root cause.
`

func TestParseDefectSpecExample(t *testing.T) {
	d, ds := ParseDefect("defects/D-0042.md", []byte(specDefect))
	require.Empty(t, ds)
	require.NotNil(t, d)
	assert.Equal(t, "D-0042", d.ID)
	assert.Equal(t, "The frontmatter door is not reachable on iOS", d.Title)
	assert.Equal(t, []string{"ios"}, d.Platforms)
	assert.Equal(t, []string{"edit"}, d.Apps)
	assert.Equal(t, []string{"editability", "naming-labels"}, d.Rulings)
	assert.Equal(t, "blocking", d.Severity)
	assert.Equal(t, "unseen", d.Class)
	assert.Equal(t, "open", d.Status)
	assert.Equal(t, []string{"031-ios-06-metadata-sheet"}, d.Frames)
	assert.Equal(t, "2451", d.Issue)
	assert.Equal(t, "defects/D-0042.md", d.File)
	assert.Equal(t, "What the frame shows and what the ruling says instead. Root cause.\n", string(d.Body))

	require.Len(t, d.Owes, 2)
	assert.Equal(t, "assertion", d.Owes[0].Kind)
	assert.Equal(t, &Assertion{Kind: "ui-test", Ref: "FrontmatterDoorIOSTests.testHitProbeReachesTheDoor", Platform: "ios"}, d.Owes[0].Assertion)
	assert.Nil(t, d.Owes[0].Primer)
	assert.Equal(t, "primer", d.Owes[1].Kind)
	assert.Equal(t, &PrimerRef{Platform: "ios", Line: "frontmatter-hit-test"}, d.Owes[1].Primer)
	assert.Nil(t, d.Owes[1].Assertion)

	assert.Equal(t, 14, d.Lines["owes[0].ref.ref"])
	assert.Equal(t, 15, d.Lines["owes[1]"])
	assert.Positive(t, d.Lines["class"])
}

func TestParseDefectGateOwe(t *testing.T) {
	d, ds := ParseDefect("d.md", []byte(`---
id: D-1
title: t
status: closed
owes:
  - { kind: gate, ref: "chrome#pattern-has-row" }
  - { kind: amendment, ref: "mobile-tab-bar@2026-09-15" }
---
`))
	require.Empty(t, ds)
	assert.Equal(t, "chrome#pattern-has-row", d.Owes[0].Gate)
	assert.Equal(t, "gate", d.Owes[0].Kind)
	assert.Equal(t, "mobile-tab-bar@2026-09-15", d.Owes[1].Amendment)
}

func TestParseDefectLegacyAndWontfix(t *testing.T) {
	d, ds := ParseDefect("d.md", []byte("---\nid: D-249b\ntitle: t\nstatus: wontfix\nwontfixReason: by design\nlegacyDuplicateOf: D-249\n---\n"))
	require.Empty(t, ds)
	assert.Equal(t, "by design", d.WontfixReason)
	assert.Equal(t, "D-249", d.LegacyDuplicateOf)
}

func TestParseDefectSchemaViolations(t *testing.T) {
	tests := []struct {
		name, fm, path, contains string
		line                     int
	}{
		{"missing title", "id: D-1\nstatus: open", "", "title", 0},
		{"missing status", "id: D-1\ntitle: t", "", "status", 0},
		{"bad status", "id: D-1\ntitle: t\nstatus: wip", "status", "must be one of", 4},
		{"unknown key", "id: D-1\ntitle: t\nstatus: open\ncolour: red", "colour", "unknown key", 5},
		{"empty title", "id: D-1\ntitle: \"\"\nstatus: open", "title", "minLength", 3},
		{"platforms scalar", "id: D-1\ntitle: t\nstatus: open\nplatforms: ios", "platforms", "array", 5},
		{"owe kind", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: nap, ref: x}]", "owes[0].kind", "must be one of", 5},
		{"owe no ref", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: gate}]", "owes[0]", "ref", 5},
		{"gate ref object", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: gate, ref: {a: b}}]", "owes[0].ref", "string", 5},
		{"assertion ref string", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: assertion, ref: x}]", "owes[0].ref", "object", 5},
		{"assertion ref kind", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: assertion, ref: {kind: vibes, ref: x, platform: ios}}]", "owes[0].ref.kind", "must be one of", 5},
		{"primer ref missing line", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: primer, ref: {platform: ios}}]", "owes[0].ref", "line", 5},
		{"primer ref unknown key", "id: D-1\ntitle: t\nstatus: open\nowes: [{kind: primer, ref: {platform: ios, line: a, x: y}}]", "owes[0].ref.x", "unknown key", 5},
		{"issue list", "id: D-1\ntitle: t\nstatus: open\nissue: [1]", "issue", "", 5},
	}
	for _, tt := range tests {
		d, ds := ParseDefect("d.md", []byte("---\n"+tt.fm+"\n---\n"))
		assert.Nil(t, d, tt.name)
		require.NotEmpty(t, ds, tt.name)
		assert.Equal(t, "schema-invalid", ds[0].Rule, tt.name)
		assert.Equal(t, tt.path, ds[0].Path, tt.name)
		assert.Contains(t, ds[0].Message, tt.contains, tt.name)
		if tt.line > 0 {
			assert.Equal(t, tt.line, ds[0].Line, tt.name)
		}
	}
}

func TestParseDefectBrokenFrontMatter(t *testing.T) {
	for name, src := range map[string]string{"none": "id: D-1\n", "unclosed": "---\nid: D-1\n"} {
		d, ds := ParseDefect("d.md", []byte(src))
		assert.Nil(t, d, name)
		require.Len(t, ds, 1, name)
		assert.Equal(t, "frontmatter-invalid", ds[0].Rule, name)
	}
}

func TestDefectFigmaCommentSource(t *testing.T) {
	const front = "---\nid: D-1\ntitle: t\nstatus: open\n"
	for _, source := range []string{"figma-comment:12345", "figma-comment:thread_5-6"} {
		d, ds := ParseDefect("d.md", []byte(front+"source: "+source+"\n---\n"))
		require.Empty(t, ds)
		assert.Equal(t, source, d.Source)
		assert.Positive(t, d.Lines["source"])
	}
	d, ds := ParseDefect("d.md", []byte(front+"---\n"))
	require.Empty(t, ds)
	assert.Empty(t, d.Source)
	for _, source := range []string{"figma-comment:", "figma-comment:person@example.com", "figma-comment:../unsafe", "unknown:123", "figma-comment:" + strings.Repeat("x", 129)} {
		d, ds := ParseDefect("d.md", []byte(front+"source: \""+source+"\"\n---\n"))
		require.Nil(t, d)
		require.NotEmpty(t, ds)
		assert.Equal(t, "source", ds[0].Path)
	}
}
