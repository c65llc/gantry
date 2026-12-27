// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package generate

import (
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/mdlinks"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden.md from the fixture")

const sliceConfig = `version: 1
platforms:
  web: {label: Web}
  ios: {label: iOS}
apps: [slides, tasks]
defects:
  severities: [blocking, polish, future]
  classes:
    unruled: {owes: {anyOf: [amendment]}}
    mistranslated: {owes: {anyOf: [primer]}}
`

// sliceFiles is a fixture shaped like the spec's §6.3 slice: three rulings,
// one open defect, and an iOS primer line that cites it.
func sliceFiles() map[string]string {
	return map[string]string{
		"gantry.yaml": sliceConfig,
		"docs/design/rulings/mobile-tab-bar.md": `---
id: mobile-tab-bar
noun: Mobile tab bar
status: ruled
owner: split
cells:
  web: "n/a: web has no tab bar"
  ios:
    default: Bottom tab bar, five items.
    apps:
      tasks: Bottom tab bar, four items.
assertions:
  - {kind: ui-test, ref: TabBarTests.testFive, platform: ios}
  - {kind: unit-test, ref: tabs_test, platform: core}
amendments:
  - date: 2026-08-01
    summary: Five items, not four.
    change: answer
    replaces: none
  - date: 2026-09-15
    summary: Tasks keeps four | because of the inbox.
    change: scope
    replaces: none
---
Body.
`,
		"docs/design/rulings/editability.md": `---
id: editability
noun: Editability
status: ruled
owner: os
cells:
  web: Click to edit.
  ios: Tap to edit.
assertions:
  - {kind: ui-test, ref: EditTests.testTap, platform: ios}
---
Body.
`,
		"docs/design/rulings/naming-labels.md": `---
id: naming-labels
noun: Naming labels
status: proposed
owner: system
cells:
  web: Spaced prose.
  ios: Spaced prose.
---
Body.
`,
		"docs/design/defects/D-042.md": `---
id: D-042
title: Tab bar clips on iPhone SE
severity: blocking
class: unruled
status: open
platforms: [ios]
rulings: [mobile-tab-bar]
---
Body.
`,
		"docs/design/defects/D-043.md": `---
id: D-043
title: Label is lower case
severity: polish
class: mistranslated
status: fixed
platforms: [ios, web]
rulings: [naming-labels]
---
Body.
`,
		"docs/design/defects/D-044.md": `---
id: D-044
title: Closed one
severity: polish
class: mistranslated
status: closed
platforms: [ios]
rulings: [naming-labels]
---
Body.
`,
		"docs/design/primers/ios.md": `---
platform: ios
lines:
  - id: tab-bar-safe-area
    wrong: Pin the tab bar to the screen edge.
    right: Pin it to the safe area.
    reference: shells/apple/Tabs.swift
    why: The home indicator overlaps it.
    defect: D-042
  - id: bare
    wrong: Do the wrong thing.
    right: Do the right thing.
---
`,
	}
}

func memFS(files map[string]string, reverse bool) project.MemFS {
	m := project.MemFS{}
	names := slices.Sorted(maps.Keys(files))
	if reverse {
		slices.Reverse(names)
	}
	for _, n := range names {
		m[n] = []byte(files[n])
	}
	return m
}

func loadFiles(t *testing.T, files map[string]string, reverse bool) *project.Project {
	t.Helper()
	p, ds, err := project.Load(memFS(files, reverse))
	require.NoError(t, err)
	require.Empty(t, ds)
	return p
}

// golden compares got with testdata/<name>.golden.md, rewriting it under -update.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	file := filepath.Join("testdata", name+".golden.md")
	if *update {
		require.NoError(t, os.WriteFile(file, got, 0o600))
	}
	want, err := os.ReadFile(file) //nolint:gosec // a fixed testdata path
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// exampleProject loads examples/reference-slice, the project the goldens are
// written from, so that the examples and the generator cannot drift apart.
func exampleProject(t *testing.T) *project.Project {
	t.Helper()
	p, ds, err := project.Load(os.DirFS(filepath.Join("..", "..", "examples", "reference-slice")))
	require.NoError(t, err)
	require.Empty(t, ds)
	return p
}

func TestExampleIsCurrent(t *testing.T) {
	p := exampleProject(t)
	for name, want := range All(p) {
		got, err := os.ReadFile(filepath.Join("..", "..", "examples", "reference-slice", filepath.FromSlash(name))) //nolint:gosec // a fixed example path
		require.NoError(t, err, name)
		assert.Equal(t, string(want), string(got), name)
	}
}

func TestLedgerGolden(t *testing.T) {
	golden(t, "ledger", All(exampleProject(t))["docs/design/generated/ledger.md"])
}

func TestDefectsGolden(t *testing.T) {
	golden(t, "defects", All(exampleProject(t))["docs/design/generated/defects.md"])
}

func TestPlatformIOSGolden(t *testing.T) {
	golden(t, "platform-ios", All(exampleProject(t))["docs/design/generated/platforms/ios.md"])
}

func TestPlatformPrimerAnchors(t *testing.T) {
	got := All(loadFiles(t, sliceFiles(), false))
	ios := string(got["docs/design/generated/platforms/ios.md"])
	assert.Contains(t, ios, `- <a id="primer-ios-tab-bar-safe-area"></a>**tab-bar-safe-area**`)
	assert.Contains(t, ios, `- <a id="primer-ios-bare"></a>**bare**`)
	assert.NotContains(t, string(got["docs/design/generated/platforms/web.md"]), "primer-ios-")
}

func TestFileSet(t *testing.T) {
	got := All(loadFiles(t, sliceFiles(), false))
	assert.Equal(t, []string{
		"docs/design/generated/defects.md",
		"docs/design/generated/ledger.md",
		"docs/design/generated/platforms/ios.md",
		"docs/design/generated/platforms/web.md",
	}, slices.Sorted(maps.Keys(got)))
	for name, data := range got {
		s := string(data)
		assert.True(t, strings.HasPrefix(s, "<!-- Generated by gantry generate. Do not edit. -->\n"), name)
		assert.True(t, strings.HasSuffix(s, "\n"), name)
		assert.False(t, strings.HasSuffix(s, "\n\n"), name)
		assert.NotContains(t, s, "\r", name)
	}
}

func TestGenerateDeterministic(t *testing.T) {
	a := All(loadFiles(t, sliceFiles(), false))
	b := All(loadFiles(t, sliceFiles(), true))
	require.Equal(t, slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Keys(b)))
	for name := range a {
		assert.Equal(t, string(a[name]), string(b[name]), name)
	}
	for range 10 {
		c := All(loadFiles(t, sliceFiles(), false))
		for name := range a {
			require.Equal(t, string(a[name]), string(c[name]), name)
		}
	}
}

func TestEmptyProject(t *testing.T) {
	p := loadFiles(t, map[string]string{
		"gantry.yaml":       "version: 1\nplatforms:\n  web: {}\n",
		"docs/design/.keep": "",
	}, false)
	got := All(p)
	ledger := string(got["docs/design/generated/ledger.md"])
	assert.Contains(t, ledger, "No rulings yet.\n")
	assert.NotContains(t, ledger, "## Ruled")
	assert.Contains(t, string(got["docs/design/generated/defects.md"]), "No open defects.\n")
	web := string(got["docs/design/generated/platforms/web.md"])
	assert.Contains(t, web, "No rulings yet.\n")
	assert.Contains(t, web, "No primer lines.\n")
	assert.Contains(t, web, "No open defects.\n")
}

func TestStatusSectionsAndSupersededOrder(t *testing.T) {
	files := sliceFiles()
	files["docs/design/rulings/old.md"] = "---\nid: old\nnoun: Aardvark\nstatus: superseded\nsupersededBy: editability\nowner: os\ncells:\n  web: w\n  ios: i\n---\n"
	files["docs/design/rulings/gone.md"] = "---\nid: gone\nnoun: Gone\nstatus: retired\nowner: os\ncells:\n  web: w\n  ios: i\n---\n"
	ledger := string(All(loadFiles(t, files, false))["docs/design/generated/ledger.md"])
	order := []string{"## Ruled", "## Proposed", "## Superseded", "## Retired"}
	last := -1
	for _, h := range order {
		i := strings.Index(ledger, h)
		require.Greater(t, i, last, h)
		last = i
	}
	// Sorted by noun inside a section.
	assert.Less(t, strings.Index(ledger, "[Editability]"), strings.Index(ledger, "[Mobile tab bar]"))
}

func TestCellsAreEscapedInTables(t *testing.T) {
	files := sliceFiles()
	files["docs/design/rulings/editability.md"] = strings.Replace(files["docs/design/rulings/editability.md"],
		"  web: Click to edit.\n", "  web: \"n/a: has | pipe\\nand newline\"\n", 1)
	got := All(loadFiles(t, files, false))
	ledger := string(got["docs/design/generated/ledger.md"])
	// The summary row shows n/a, and the heading keeps the text verbatim.
	assert.Contains(t, ledger, "| [Editability](../rulings/editability.md) | os | n/a | ✓ | 1 | - |\n")
	assert.Contains(t, ledger, "has | pipe\n")
	web := string(got["docs/design/generated/platforms/web.md"])
	assert.Contains(t, web, "n/a: has | pipe")
	// A pipe in an amendment summary is escaped in nothing but tables; the
	// mobile-tab-bar summary is in a heading section, verbatim.
	assert.Contains(t, ledger, "Tasks keeps four | because of the inbox.")
}

func TestTableCellEscape(t *testing.T) {
	assert.Equal(t, `a \| b c`, tableCell("a | b\nc"))
	assert.Equal(t, "a b", tableCell("a\r\nb"))
}

func TestMissingCellAndUnknownSeverityOrdering(t *testing.T) {
	files := sliceFiles()
	files["docs/design/rulings/editability.md"] = strings.Replace(files["docs/design/rulings/editability.md"], "  ios: Tap to edit.\n", "", 1)
	files["docs/design/defects/D-9.md"] = "---\nid: D-9\ntitle: Odd\nstatus: open\n---\n"
	files["docs/design/defects/D-10.md"] = "---\nid: D-10\ntitle: Odd two\nstatus: open\nseverity: weird\nclass: unruled\n---\n"
	files["docs/design/defects/D-5.md"] = "---\nid: D-5\ntitle: Early\nstatus: open\nseverity: blocking\nclass: unruled\n---\n"
	got := All(loadFiles(t, files, false))
	ledger := string(got["docs/design/generated/ledger.md"])
	assert.Contains(t, ledger, "| [Editability](../rulings/editability.md) | os | · | ✓ | 1 | - |\n")
	defects := string(got["docs/design/generated/defects.md"])
	i5, i42 := strings.Index(defects, "[D-5]"), strings.Index(defects, "[D-042]")
	iw, in := strings.Index(defects, "## weird"), strings.Index(defects, "## (no severity)")
	assert.Positive(t, i5)
	assert.Less(t, i5, i42)
	assert.Less(t, i42, iw)
	assert.Less(t, iw, in)
	assert.Contains(t, defects, "- [D-9](../defects/D-9.md) · Odd · - · -\n")
	// Platform page: a ruling without a cell for the platform is left out.
	assert.NotContains(t, string(got["docs/design/generated/platforms/ios.md"]), "Editability")
}

func TestDir(t *testing.T) {
	p := loadFiles(t, sliceFiles(), false)
	dir, ok := Dir(p)
	assert.True(t, ok)
	assert.Equal(t, "docs/design/generated", dir)
	p.Config.Content = "../escape"
	_, ok = Dir(p)
	assert.False(t, ok)
	assert.Nil(t, All(p))
}

func TestRel(t *testing.T) {
	assert.Equal(t, "../rulings/x.md", mdlinks.Relative("docs/design/generated/ledger.md", "docs/design/rulings/x.md"))
	assert.Equal(t, "../../rulings/x.md", mdlinks.Relative("docs/design/generated/platforms/ios.md", "docs/design/rulings/x.md"))
	assert.Equal(t, "x.md", mdlinks.Relative("a/b.md", "a/x.md"))
}

func TestOrphans(t *testing.T) {
	m := memFS(sliceFiles(), false)
	m["docs/design/generated/ledger.md"] = []byte("x\n")
	m["docs/design/generated/platforms/old.md"] = []byte("x\n")
	m["docs/design/generated/a.txt"] = []byte("x\n")
	m["docs/design/other.md"] = []byte("x\n")
	p, _, err := project.Load(m)
	require.NoError(t, err)
	assert.Equal(t, []string{"docs/design/generated/a.txt", "docs/design/generated/platforms/old.md"}, Orphans(p, All(p)))
	assert.Empty(t, Orphans(loadFiles(t, sliceFiles(), false), All(p)))
	p.Config.Content = "../x"
	assert.Nil(t, Orphans(p, nil))
}

func TestGenerateRebasesRecordLinks(t *testing.T) {
	files := sliceFiles()
	files["docs/design/primers/ios.md"] = strings.Replace(files["docs/design/primers/ios.md"],
		"Pin it to the safe area.", "Use the [guide](../../guide.md#insets).", 1)
	loaded := loadFiles(t, files, false)
	r := loaded.Rulings["editability"]
	r.Cells["ios"] = records.Cell{Default: "[Design guide](../../guide.md)", Apps: map[string]string{"edit": "[Example](example.md)"}}
	r.Noun = "The [guide](../../guide.md)"
	output := All(loaded)
	ledger := string(output["docs/design/generated/ledger.md"])
	ios := string(output["docs/design/generated/platforms/ios.md"])
	assert.Contains(t, ledger, "[Design guide](../../guide.md)")
	assert.Contains(t, ledger, "[Example](../rulings/example.md)")
	assert.Contains(t, ios, "[Design guide](../../../guide.md)")
	assert.Contains(t, ios, "[Example](../../rulings/example.md)")
	assert.Contains(t, ios, "[guide](../../../guide.md#insets)")
	assert.Contains(t, ios, "### The [guide](../../../guide.md) ([ruling](../../rulings/editability.md))")
}

func TestPrimerProseAnchorsAndLinks(t *testing.T) {
	files := sliceFiles()
	name := "docs/design/primers/ios.md"
	files[name] += "\n    first code block\n\n<!-- gantry:section floors -->\n### Renamed heading\n\nSee [the guide](../../guide.md).\n"
	page := string(All(loadFiles(t, files, false))["docs/design/generated/platforms/ios.md"])
	assert.Contains(t, page, "\n    first code block\n")
	assert.Contains(t, page, "<a id=\"section-ios-floors\"></a>\n\n### Renamed heading")
	assert.Contains(t, page, "[the guide](../../../guide.md)")
	assert.Contains(t, page, "<a id=\"primer-ios-tab-bar-safe-area\"></a>")
}

func TestGeneratedFigmaCitationsLinkToNodes(t *testing.T) {
	files := sliceFiles()
	rulingPath := "docs/design/rulings/mobile-tab-bar.md"
	files[rulingPath] = strings.Replace(files[rulingPath], "assertions:", `design:
  - https://www.figma.com/design/DesignKey/Plans?node-id=01-002
refs: ["@figma:RefsKey/3:4"]
assertions:`, 1)
	files[rulingPath] = strings.Replace(files[rulingPath], "Bottom tab bar, five items.", "Bottom tab bar, see @figma:CellKey/7:8.", 1)
	files[rulingPath] = strings.Replace(files[rulingPath], "Body.\n", "Body cites @figma:BodyKey/5:6 and `@figma:CodeKey/1:2`.\n", 1)
	defectPath := "docs/design/defects/D-042.md"
	files[defectPath] = strings.Replace(files[defectPath], "Tab bar clips on iPhone SE", "Tab bar clips @figma:DefectTitle/1:2", 1)
	files[defectPath] = strings.Replace(files[defectPath], "Body.\n", "Designed in @figma:DefectBody/9:10. Invalid @figma:Wrong/bad.\n", 1)
	pages := All(loadFiles(t, files, false))
	ledger := string(pages["docs/design/generated/ledger.md"])
	platform := string(pages["docs/design/generated/platforms/ios.md"])
	defects := string(pages["docs/design/generated/defects.md"])
	for _, page := range []string{ledger, platform} {
		for _, link := range []string{
			"[@figma:DesignKey/01:002](https://www.figma.com/design/DesignKey?node-id=01-002)",
			"[@figma:RefsKey/3:4](https://www.figma.com/design/RefsKey?node-id=3-4)",
			"[@figma:BodyKey/5:6](https://www.figma.com/design/BodyKey?node-id=5-6)",
			"[@figma:CellKey/7:8](https://www.figma.com/design/CellKey?node-id=7-8)",
		} {
			assert.Contains(t, page, link)
		}
		assert.NotContains(t, page, "https://www.figma.com/design/CodeKey")
	}
	for _, page := range []string{defects, platform} {
		assert.Contains(t, page, "[@figma:DefectTitle/1:2](https://www.figma.com/design/DefectTitle?node-id=1-2)")
		assert.Contains(t, page, "[@figma:DefectBody/9:10](https://www.figma.com/design/DefectBody?node-id=9-10)")
		assert.NotContains(t, page, "https://www.figma.com/design/Wrong")
	}
}

func TestGeneratedPenpotCitationsUseConfiguredInstance(t *testing.T) {
	files := sliceFiles()
	const file = "12345678-1234-1234-1234-123456789abc"
	const page = "23456789-1234-1234-1234-123456789abc"
	const shape = "3456789a-1234-1234-1234-123456789abc"
	const base = "https://design.example.test:8443"
	files["gantry.yaml"] += "\npenpot:\n  baseUrl: " + base + "\n"
	ruling := "docs/design/rulings/mobile-tab-bar.md"
	link := base + "/?screen=workspace&file-id=" + file + "&page-id=" + page + "&board-id=" + shape
	citation := "@penpot:" + file + "/" + shape + "#" + page
	files[ruling] = strings.Replace(files[ruling], "assertions:", "design:\n  - "+link+"\nassertions:", 1)
	files[ruling] = strings.Replace(files[ruling], "Bottom tab bar, five items.", "See "+citation+".", 1)
	pages := All(loadFiles(t, files, false))
	want := "[" + citation + "](" + base + "/?board-id=" + shape + "&file-id=" + file + "&page-id=" + page + "&screen=workspace)"
	for _, file := range []string{"docs/design/generated/ledger.md", "docs/design/generated/platforms/ios.md"} {
		assert.Contains(t, string(pages[file]), want)
	}
}

func TestGeneratedSketchCitationsShowHumanFrameAndDocument(t *testing.T) {
	files := sliceFiles()
	ruling := "docs/design/rulings/mobile-tab-bar.md"
	files[ruling] = strings.Replace(files[ruling], "assertions:", "design:\n  - '@sketch:design/Review%20board.sketch#Probe%20Frame'\nassertions:", 1)
	pages := All(loadFiles(t, files, false))
	for _, file := range []string{"docs/design/generated/ledger.md", "docs/design/generated/platforms/ios.md"} {
		assert.Contains(t, string(pages[file]), "Sketch frame ` Probe Frame ` in ` design/Review board.sketch `")
		assert.NotContains(t, string(pages[file]), "[@sketch:design/Review%20board.sketch#Probe%20Frame]()")
	}
}
