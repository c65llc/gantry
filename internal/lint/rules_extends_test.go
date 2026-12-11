// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/symbols"
)

const basePin = "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6"

// baseConfig is a base's gantry.yaml: three platforms, its own apps and
// owners, so that a base ruling can name what the project does not.
const baseConfig = "version: 1\nplatforms:\n  web: {}\n  ios: {}\n  android: {}\napps: [suite-app]\nrulings:\n  owners: [design]\n  required: [noun, owner, cells, assertion, box]\n"

// baseRule is a base ruling: ruled, with a cell on all three platforms,
// the base's own owner and box field, a ref the project cannot resolve, and
// assertions on web, ios and android.
func baseRule(id, noun string) string {
	return `---
id: ` + id + `
noun: ` + noun + `
status: ruled
apps: [suite-app]
owner: design
cells:
  web: {default: "Grey.", apps: {suite-app: "Greyer."}}
  ios: "Grey."
  android: "Grey."
box: 44
assertions:
  - {kind: unit-test, ref: chrome is grey, platform: web}
  - {kind: ui-test, ref: T.grey, platform: ios}
  - {kind: ui-test, ref: G.grey, platform: android}
refs: ["@screen:app.open"]
---
See @ruling:nowhere and [the spec](../spec.md).
`
}

// extended is clean() extending base suite, vendored with rulings (by ID),
// with more lines added to the extends block.
func extended(t *testing.T, rulings map[string]string, more string) project.MemFS {
	t.Helper()
	fsys := clean()
	fsys["gantry.yaml"] = []byte("version: 1\nextends:\n  name: suite\n  repo: https://example.com/suite.git\n  commit: " + basePin + "\n" + more +
		"platforms:\n  web:\n    tests: [w/*]\n  ios:\n    tests: [i/*]\napps: [slides, tasks]\n")
	files := map[string][]byte{"gantry.yaml": []byte(baseConfig)}
	for id, src := range rulings {
		files["docs/design/rulings/"+id+".md"] = []byte(src)
	}
	for name, data := range files {
		fsys[project.VendorPath("suite")+"/"+name] = data
	}
	fsys[project.LockFile] = project.Lock(&project.BaseInfo{Name: "suite", Repo: "https://example.com/suite.git", Commit: basePin, Digest: project.BaseDigest(files)})
	return fsys
}

func TestBaseRulingsHeldToTheProjectsTests(t *testing.T) {
	fsys := extended(t, map[string]string{"no-accent": baseRule("no-accent", "No accent")}, "")
	p, ds := load(t, fsys)
	require.Empty(t, ds)
	require.True(t, project.IsBase(p.Rulings["no-accent"]))
	idx := symbols.Index{"web": {}, "ios": {"T.a": true}}
	res := Run(p, ds, Options{Symbols: idx})
	unresolved := only(res, "assertion-unresolved")
	require.Len(t, unresolved, 2, "web and ios, the project's platforms; not android")
	for _, d := range unresolved {
		assert.Equal(t, "extends/suite/docs/design/rulings/no-accent.md", d.File)
		assert.Contains(t, d.Message, `base ruling no-accent: `)
		assert.Contains(t, d.Message, `this project follows base "suite"`)
	}
	// The base's own owners, apps, profile fields and refs are not the
	// project's to hold.
	for _, rule := range []string{"unknown-owner", "unknown-app", "ruling-field-missing", "ref-unresolved", "link-unresolved",
		"ruling-cell-blank", "cell-platform-unknown", "not-formatted", "cell-unasserted"} {
		assert.Empty(t, only(res, rule), rule)
	}

	// With the tests there, it is clean.
	idx = symbols.Index{"web": {"chrome is grey": true}, "ios": {"T.a": true, "T.grey": true}}
	res = Run(p, ds, Options{Symbols: idx})
	assert.Empty(t, only(res, "assertion-unresolved"))
}

func TestBaseRulingExemptions(t *testing.T) {
	rulings := map[string]string{"no-accent": baseRule("no-accent", "No accent"), "no-footer": baseRule("no-footer", "No footer")}
	fsys := extended(t, rulings, "  exempt:\n    - {ruling: no-accent, platforms: [ios], reason: iOS uses the system tint.}\n    - {ruling: no-footer, reason: The app has a status bar.}\n")
	p, ds := load(t, fsys)
	require.Empty(t, ds)
	res := Run(p, ds, Options{Symbols: symbols.Index{"web": {}, "ios": {"T.a": true}}})
	unresolved := only(res, "assertion-unresolved")
	require.Len(t, unresolved, 1, "no-accent on web only")
	assert.Contains(t, unresolved[0].Message, "unit-test chrome is grey")
	assert.Equal(t, "extends/suite/docs/design/rulings/no-accent.md", unresolved[0].File)
}

func TestBaseRulingCells(t *testing.T) {
	noIOS := strings.Replace(baseRule("no-accent", "No accent"), "  ios: \"Grey.\"\n", "", 1)
	noIOS = strings.Replace(noIOS, "  - {kind: ui-test, ref: T.grey, platform: ios}\n", "", 1)
	blank := strings.Replace(baseRule("blank", "Blank"), `ios: "Grey."`, `ios: ""`, 1)
	unasserted := strings.Replace(baseRule("unasserted", "Unasserted"), "  - {kind: ui-test, ref: T.grey, platform: ios}\n", "", 1)
	fsys := extended(t, map[string]string{"no-accent": noIOS, "blank": blank, "unasserted": unasserted}, "")
	res := lintFS(t, fsys)
	var msgs []string
	for _, d := range only(res, "ruling-cell-blank") {
		msgs = append(msgs, d.File+": "+d.Message)
	}
	assert.ElementsMatch(t, []string{
		`extends/suite/docs/design/rulings/no-accent.md: base ruling no-accent has no cell for ios, a platform of this project; rule it in base "suite", or exempt ios in extends.exempt`,
		"extends/suite/docs/design/rulings/blank.md: cells.ios is blank; write the answer, or n/a: <reason>",
	}, msgs)
	unassertedCells := only(res, "cell-unasserted")
	require.Len(t, unassertedCells, 1)
	assert.Equal(t, "extends/suite/docs/design/rulings/unasserted.md", unassertedCells[0].File)
	assert.Contains(t, unassertedCells[0].Message, "the ios cell")

	// Exempting the platform drops the cell findings.
	fsys = extended(t, map[string]string{"no-accent": noIOS}, "  exempt:\n    - {ruling: no-accent, platforms: [ios], reason: x}\n")
	assert.Empty(t, only(lintFS(t, fsys), "ruling-cell-blank"))
}

func TestBaseRulingDuplicateNoun(t *testing.T) {
	// A project ruling that repeats a base ruling's noun is the finding,
	// whatever the IDs' order.
	fsys := extended(t, map[string]string{"zz-chrome": baseRule("zz-chrome", "Tab bar"), "aa-other": baseRule("aa-other", "Tab bar")}, "")
	dups := only(lintFS(t, fsys), "ruling-duplicate-noun")
	require.Len(t, dups, 1, "two base rulings that repeat a noun are the base's to fix")
	assert.Equal(t, "docs/design/rulings/tab-bar.md", dups[0].File)
}

func TestExtendsRulesAreRegistered(t *testing.T) {
	for _, id := range []string{"extends-invalid", "extends-unavailable", "extends-unsupported", "extends-vendor-stale", "extends-override-missing", "extends-local"} {
		i := -1
		for j, r := range Rules() {
			if r.ID == id {
				i = j
			}
		}
		require.GreaterOrEqual(t, i, 0, id)
		r := Rules()[i]
		assert.Nil(t, r.Run, "%s is found while loading", id)
		assert.Equal(t, id != "extends-local", r.Correctness, id)
	}
	// A stale copy is reported, as an error, through lint.
	fsys := extended(t, map[string]string{"no-accent": baseRule("no-accent", "No accent")}, "")
	fsys[".gantry/base/suite/extra.md"] = []byte("x")
	res := lintFS(t, fsys)
	stale := only(res, "extends-vendor-stale")
	require.Len(t, stale, 1)
	assert.Equal(t, "https://gantry.uijig.com/rules/extends-vendor-stale/", stale[0].Docs)
	assert.Equal(t, 1, res.Errors)
}

func TestVendoredCopyIsNotTheProjectsSource(t *testing.T) {
	fsys := extended(t, map[string]string{"no-accent": baseRule("no-accent", "No accent")}, "")
	assert.False(t, IsCitationSource("docs/design", ".gantry/base/suite/docs/design/rulings/no-accent.md"))
	assert.True(t, IsCitationSource("docs/design", ".gantry/lint.baseline.json"))
	files, err := defaultCitationFiles(fsys, "docs/design")
	require.NoError(t, err)
	for _, f := range files {
		assert.False(t, project.InVendor(f), f)
	}
}
