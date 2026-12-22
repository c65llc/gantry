// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package format

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
)

const cfgSrc = `version: 1
platforms:
  web: {}
  ios: {}
  android: {}
rulings:
  required: [noun, owner, cells, assertion, touch, box]
`

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, ds := config.Load([]byte(cfgSrc))
	require.Empty(t, ds)
	return cfg
}

const shuffledRuling = `---
amendments:
  - evidence: [a-1]
    summary: "New"
    by: the owner
    pass: "037"
    date: 2026-09-15
    change: answer
    replaces: { section: "Rule 4", pass: "034", ruling: tab-bar }
    assertions: [ { platform: ios, ref: T.a, kind: ui-test } ]
refs: ["@component:tab-bar"]
assertions:
  - { platform: ios, ref: T.a, kind: ui-test }
box: { relaxed: 54, compact: 54 }
touch: 44
cells:
  android: "b"
  web: "c"
  ios: "a"
owner: split
apps: [slides, tasks]
noun: Tab bar
status: ruled
id: tab-bar
---
Body.
`

const canonicalRuling = `---
id: tab-bar
noun: Tab bar
status: ruled
apps: [slides, tasks]
owner: split
cells:
  web: "c"
  ios: "a"
  android: "b"
touch: 44
box: {relaxed: 54, compact: 54}
assertions:
  - {kind: ui-test, ref: T.a, platform: ios}
refs: ["@component:tab-bar"]
amendments:
  - date: 2026-09-15
    pass: "037"
    by: the owner
    summary: "New"
    change: answer
    replaces: {ruling: tab-bar, pass: "034", section: "Rule 4"}
    assertions:
      - {kind: ui-test, ref: T.a, platform: ios}
    evidence: [a-1]
---
Body.
`

const commentedRuling = `---
id: tab-bar   # the id
noun: Tab bar
status: ruled # proposed | ruled
owner: split
cells:        # every platform
  web: "c"
  ios: "a"
  android: "b"
touch: 44
box: { relaxed: 54 }
assertions:
  - kind: ui-test
    ref: T.a
    platform: ios
  # - { kind: gate-check, ref: "chrome#x", platform: web }
---
Why.
`

const shuffledDefect = `---
owes: [ { ref: chrome#x, kind: gate } ]
issue: 12
frames: [f-2, f-1]
status: open
class: unruled
severity: blocking
rulings: [tab-bar, alpha]
apps: [tasks, slides]
platforms: [web, ios]
title: First
id: D-0001
---
`

const shuffledPass = //nolint:gosec // G101: a pass record, not a credential
`---
defects: [D-0002, D-0001]
rulings: [b, a]
appearances: [light]
platforms: [web]
apps: []
status: open
date: 2026-11-01
title: First
id: "001"
---
`

const shuffledPrimer = `---
lines:
  - why: because
    right: r
    wrong: w
    id: one
platform: ios
---
Prose.
`

const shuffledManifest = `frames:
  - { mime: image/png, bytes: 2, sha256: bbbb, id: b-2 }
  - mime: image/png
    note: n
    dirty: false
    bytes: 1
    id: a-1
    sha256: aaaa
`

const shuffledConfig = `lint:
  rules: {}
platforms:
  web: { tests: ["**/*.ts"], label: Web }
content: docs/design
version: 1
`

func TestFormatRulingKeyOrder(t *testing.T) {
	got, err := File("docs/design/rulings/tab-bar.md", []byte(shuffledRuling), testConfig(t))
	require.NoError(t, err)
	assert.Equal(t, canonicalRuling, string(got))
}

func TestFormatCellsPlatformOrder(t *testing.T) {
	got, err := File("docs/design/rulings/tab-bar.md", []byte(shuffledRuling), testConfig(t))
	require.NoError(t, err)
	assert.Contains(t, string(got), "cells:\n  web: \"c\"\n  ios: \"a\"\n  android: \"b\"\n")
	// A platform the config does not know stays after the known ones.
	src := "---\ncells:\n  zzz: z\n  ios: a\n  web: w\n---\n"
	got, err = File("rulings/x.md", []byte(src), testConfig(t))
	require.NoError(t, err)
	assert.Equal(t, "---\ncells:\n  web: w\n  ios: a\n  zzz: z\n---\n", string(got))
}

func TestFormatCellWithApps(t *testing.T) {
	src := "---\ncells:\n  ios: { apps: { b: y, a: x }, default: d }\n---\n"
	got, err := File("rulings/x.md", []byte(src), testConfig(t))
	require.NoError(t, err)
	assert.Equal(t, "---\ncells:\n  ios: {default: d, apps: {b: y, a: x}}\n---\n", string(got))
}

func TestFormatOtherRecordsKeyOrder(t *testing.T) {
	cfg := testConfig(t)
	cases := []struct{ path, src, want string }{
		{"docs/design/defects/D-0001.md", shuffledDefect,
			"---\nid: D-0001\ntitle: First\nplatforms: [web, ios]\napps: [tasks, slides]\nrulings: [tab-bar, alpha]\n" +
				"severity: blocking\nclass: unruled\nstatus: open\nframes: [f-2, f-1]\nissue: 12\n" +
				"owes:\n  - {kind: gate, ref: chrome#x}\n---\n"},
		{"docs/design/passes/001-first/pass.md", shuffledPass,
			"---\nid: \"001\"\ntitle: First\ndate: 2026-11-01\nstatus: open\napps: []\nplatforms: [web]\n" +
				"appearances: [light]\nrulings: [b, a]\ndefects: [D-0002, D-0001]\n---\n"},
		{"docs/design/primers/ios.md", shuffledPrimer,
			"---\nplatform: ios\nlines:\n  - id: one\n    wrong: w\n    right: r\n    why: because\n---\nProse.\n"},
		{"docs/design/evidence/manifest.yaml", shuffledManifest,
			"frames:\n  - id: a-1\n    sha256: aaaa\n    bytes: 1\n    mime: image/png\n    dirty: false\n    note: n\n" +
				"  - id: b-2\n    sha256: bbbb\n    bytes: 2\n    mime: image/png\n"},
		{"gantry.yaml", shuffledConfig,
			"version: 1\ncontent: docs/design\nplatforms:\n  web:\n    label: Web\n    tests: [\"**/*.ts\"]\nlint:\n  rules: {}\n"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			got, err := File(c.path, []byte(c.src), cfg)
			require.NoError(t, err)
			assert.Equal(t, c.want, string(got))
		})
	}
}

func TestFormatManifestSortsFramesByID(t *testing.T) {
	src := "frames:\n  - { id: c, sha256: x, bytes: 1, mime: m }\n  - { id: a, sha256: x, bytes: 1, mime: m }\n  - { id: b, sha256: x, bytes: 1, mime: m }\n"
	got, err := File("evidence/manifest.yaml", []byte(src), nil)
	require.NoError(t, err)
	assert.Less(t, strings.Index(string(got), "id: a"), strings.Index(string(got), "id: b"))
	assert.Less(t, strings.Index(string(got), "id: b"), strings.Index(string(got), "id: c"))
}

func TestFormatKeepsAuthorOrderOfIDLists(t *testing.T) {
	got, err := File("defects/D-1.md", []byte(shuffledDefect), nil)
	require.NoError(t, err)
	assert.Contains(t, string(got), "platforms: [web, ios]")
	assert.Contains(t, string(got), "frames: [f-2, f-1]")
}

func TestFormatKeepsComments(t *testing.T) {
	got, err := File("rulings/tab-bar.md", []byte(commentedRuling), testConfig(t))
	require.NoError(t, err)
	for _, c := range []string{"# the id", "# proposed | ruled", "# every platform",
		`# - { kind: gate-check, ref: "chrome#x", platform: web }`} {
		assert.Contains(t, string(got), c)
	}
}

func TestFormatIdempotent(t *testing.T) {
	cfg := testConfig(t)
	fixtures := []struct{ path, src string }{
		{"rulings/a.md", shuffledRuling},
		{"rulings/b.md", commentedRuling},
		{"rulings/c.md", canonicalRuling},
		{"defects/D-1.md", shuffledDefect},
		{"passes/001/pass.md", shuffledPass},
		{"primers/ios.md", shuffledPrimer},
		{"evidence/manifest.yaml", shuffledManifest},
		{"gantry.yaml", shuffledConfig},
		{"rulings/empty.md", "---\n---\n"},
		{"rulings/blank.md", "---\nid: x\n---\n\n\nBody  \n\n\n"},
	}
	for _, f := range fixtures {
		once, err := File(f.path, []byte(f.src), cfg)
		require.NoError(t, err, f.path)
		twice, err := File(f.path, once, cfg)
		require.NoError(t, err, f.path)
		assert.Equal(t, string(once), string(twice), f.path)
	}
}

func TestFormatBody(t *testing.T) {
	src := "---\nid: x\n---\n\n# Title   \n\ttabbed\t\n\n\n"
	got, err := File("rulings/x.md", []byte(src), nil)
	require.NoError(t, err)
	assert.Equal(t, "---\nid: x\n---\n\n# Title\n\ttabbed\n", string(got))

	got, err = File("rulings/x.md", []byte("---\nid: x\n---\n   \n\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, "---\nid: x\n---\n", string(got))
}

func TestFormatAcceptsCRLFAndBOM(t *testing.T) {
	cfg := testConfig(t)
	crlf := "\xef\xbb\xbf" + strings.ReplaceAll(canonicalRuling, "\n", "\r\n")
	got, err := File("rulings/tab-bar.md", []byte(crlf), cfg)
	require.NoError(t, err)
	assert.NotContains(t, string(got), "\r")
	assert.NotContains(t, string(got), "\xef\xbb\xbf")
	assert.True(t, Equal([]byte(canonicalRuling), []byte(crlf)))
	assert.True(t, Equal([]byte(canonicalRuling), got))
	assert.False(t, Equal([]byte(canonicalRuling), []byte(shuffledRuling)))

	// A BOM and CRLF in a bare YAML file too.
	y, err := File("gantry.yaml", []byte("\xef\xbb\xbfversion: 1\r\nplatforms:\r\n  web: {}\r\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, "version: 1\nplatforms:\n  web: {}\n", string(y))
}

func TestFormatErrors(t *testing.T) {
	cases := []struct{ name, path, src, want string }{
		{"unknown path", "README.md", "---\n---\n", "not a record file"},
		{"no front matter", "rulings/x.md", "Body\n", "front matter is missing"},
		{"unclosed", "rulings/x.md", "---\nid: x\n", "never closed"},
		{"bad yaml", "rulings/x.md", "---\nid: [\n---\n", ""},
		{"alias", "rulings/x.md", "---\na: &x 1\nb: *x\n---\n", "anchors"},
		{"bad yaml file", "gantry.yaml", "a: [\n", ""},
		{"second document", "gantry.yaml", "a: 1\n---\nb: 2\n", "one YAML document"},
		{"lone cr", "gantry.yaml", "a: 1\rb: 2\n", "lone CR"},
		{"not utf8", "gantry.yaml", "a: \xff\n", "UTF-8"},
		{"inner bom", "gantry.yaml", "a: \ufeff1\n", "byte order mark"},
		{"collection key", "gantry.yaml", "? [a]\n: 1\n", "keys must be scalars"},
		{"local tag", "gantry.yaml", "a: !x 1\n", "local tags"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := File(c.path, []byte(c.src), nil)
			require.Error(t, err)
			assert.Nil(t, got)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestFormatEmptyAndCommentOnlyYAML(t *testing.T) {
	got, err := File("gantry.yaml", []byte("# only a comment   \n\n\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, "# only a comment\n", string(got))
	got, err = File("gantry.yaml", nil, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestFormatNilConfigRecords(t *testing.T) {
	// Without a config a ruling has no platform order and no profile fields.
	got, err := File("rulings/x.md", []byte("---\nnoun: N\nid: x\ncells: {b: 1, a: 2}\n---\n"), nil)
	require.NoError(t, err)
	assert.Equal(t, "---\nid: x\nnoun: N\ncells:\n  b: 1\n  a: 2\n---\n", string(got))
}

func TestFormatShapesTolerateOddNodes(t *testing.T) {
	// Wrong-shaped values are left alone; the loader reports them.
	cfg := testConfig(t)
	for _, p := range []struct{ path, src string }{
		{"rulings/x.md", "---\ncells: [a]\nassertions: oops\namendments: [1, { replaces: none }]\nbox: 3\n---\n"},
		{"defects/D-1.md", "---\nowes: [1, { ref: { platform: ios, kind: ui-test, ref: T } }]\n---\n"},
		{"primers/ios.md", "---\nlines: [1]\n---\n"},
		{"evidence/manifest.yaml", "frames: [1, { id: b }, { id: a }]\n"},
		{"evidence/manifest.yaml", "frames: 3\n"},
		{"gantry.yaml", "platforms: 3\ngates: { g: { checks: [a], run: x } }\ncore: { tests: [], label: C }\n"},
		{"gantry.yaml", "- a\n- b\n"},
	} {
		got, err := File(p.path, []byte(p.src), cfg)
		require.NoError(t, err, p.src)
		again, err := File(p.path, got, cfg)
		require.NoError(t, err, p.src)
		assert.Equal(t, string(got), string(again), p.src)
	}
}

func TestFormatConfigExtends(t *testing.T) {
	src := "platforms: {web: {}}\nextends:\n  exempt:\n    - {reason: r, platforms: [web], ruling: b}\n  commit: c\n  overrides:\n    - {reason: r, ruling: a}\n  name: s\n  path: p\n  repo: x\nversion: 1\n"
	got, err := File("gantry.yaml", []byte(src), nil)
	require.NoError(t, err)
	assert.Equal(t, "version: 1\nextends:\n  name: s\n  repo: x\n  commit: c\n  path: p\n  overrides:\n    - ruling: a\n      reason: r\n  exempt:\n    - ruling: b\n      platforms: [web]\n      reason: r\nplatforms:\n  web: {}\n", string(got))
}

func TestFormatFigmaDesignAddresses(t *testing.T) {
	src := []byte(`---
id: tab-bar
design:
  - https://www.figma.com/design/KnownKey/Plans?node-id=01-002&t=share # design
  - "@screen:trip.timeline"
refs:
  - https://figma.com/file/KnownKey?node-id=3-4
  - "@component:tab-bar"
---
Body.
`)
	out, err := File("rulings/tab-bar.md", src, testConfig(t))
	require.NoError(t, err)
	assert.Contains(t, string(out), "@figma:KnownKey/01:002")
	assert.Contains(t, string(out), "@figma:KnownKey/3:4")
	assert.Contains(t, string(out), "# design")
	assert.Contains(t, string(out), "@screen:trip.timeline")
	assert.Contains(t, string(out), "@component:tab-bar")
	assert.NotContains(t, string(out), "t=share")
	again, err := File("rulings/tab-bar.md", out, testConfig(t))
	require.NoError(t, err)
	assert.Equal(t, out, again)
}

func TestFormatPreservesProseFollowingFigmaURL(t *testing.T) {
	prose := "https://figma.com/design/Key?node-id=1-2&t=compare @ruling:missing before shipping"
	src := []byte("---\nid: tab-bar\nrefs:\n  - \"" + prose + "\"\n---\nBody.\n")
	out, err := File("rulings/tab-bar.md", src, testConfig(t))
	require.NoError(t, err)
	assert.Contains(t, string(out), prose)
}

func TestFormatDefectPreservesCommentSource(t *testing.T) {
	const source = "---\nissue: 42\nsource: figma-comment:12345\nstatus: open\ntitle: Comment\nid: D-1\n---\nBody.\n"
	got, err := File("defects/D-1.md", []byte(source), nil)
	require.NoError(t, err)
	assert.Equal(t, "---\nid: D-1\ntitle: Comment\nstatus: open\nsource: figma-comment:12345\nissue: 42\n---\nBody.\n", string(got))
}

func TestFormatPenpotDesignAddressKeepsPageAndOtherProse(t *testing.T) {
	cfg := testConfig(t)
	cfg.PenpotBaseURL = "https://design.example.test:8443"
	const file = "12345678-1234-1234-1234-123456789abc"
	const page = "23456789-1234-1234-1234-123456789abc"
	const shape = "3456789a-1234-1234-1234-123456789abc"
	link := cfg.PenpotBaseURL + "/?screen=workspace&file-id=" + file + "&page-id=" + page + "&board-id=" + shape
	src := []byte("---\nid: tab-bar\ndesign:\n  - " + link + " # board\nrefs:\n  - \"" + link + " @ruling:tab-bar\"\n---\nBody.\n")
	out, err := File("rulings/tab-bar.md", src, cfg)
	require.NoError(t, err)
	assert.Contains(t, string(out), "@penpot:"+file+"/"+shape+"#"+page)
	assert.Contains(t, string(out), "# board")
	assert.Contains(t, string(out), link+" @ruling:tab-bar")
	again, err := File("rulings/tab-bar.md", out, cfg)
	require.NoError(t, err)
	assert.Equal(t, out, again)
}

func TestFormatManifestOrdersFigmaProvenance(t *testing.T) {
	src := "frames:\n  - figma: {scale: 2, version: '123', node: '1:2', file: ExampleKey}\n    source: figma\n    mime: image/png\n    bytes: 3\n    sha256: " + strings.Repeat("a", 64) + "\n    id: design\n"
	got, err := File("evidence/manifest.yaml", []byte(src), nil)
	require.NoError(t, err)
	text := string(got)
	assert.Less(t, strings.Index(text, "mime:"), strings.Index(text, "source:"))
	assert.Less(t, strings.Index(text, "source:"), strings.Index(text, "figma:"))
	assert.Less(t, strings.Index(text, "file:"), strings.Index(text, "node:"))
	assert.Less(t, strings.Index(text, "node:"), strings.Index(text, "version:"))
	assert.Less(t, strings.Index(text, "version:"), strings.Index(text, "scale:"))
	again, err := File("evidence/manifest.yaml", got, nil)
	require.NoError(t, err)
	assert.Equal(t, got, again)
}
