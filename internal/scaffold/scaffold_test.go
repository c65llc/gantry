// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const cfgWidth3 = "version: 1\nplatforms:\n  web: {}\n  ios:\n    tests: [\"ios/**/*.swift\"]\nids:\n  defect: {prefix: \"D-\", width: 3}\n  pass: {width: 3}\nrulings:\n  required: [noun, owner, cells, assertion, box]\napps: [slides, tasks]\n"

const cfgWidth4 = "version: 1\nplatforms:\n  web: {}\n"

const rulingFile = "---\n# keep me\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\ncells:\n  web: w\n  ios: i\n---\nBody text.\n"

const defectFile = "---\nid: %s\ntitle: T\nstatus: open\nclass: unseen\nseverity: blocking\n---\n"

func load(t *testing.T, files project.MemFS) *project.Project {
	t.Helper()
	p, _, err := project.Load(files)
	require.NoError(t, err)
	require.NotNil(t, p)
	return p
}

func defectFS(cfg string, ids ...string) project.MemFS {
	fsys := project.MemFS{"gantry.yaml": []byte(cfg)}
	for _, id := range ids {
		fsys["docs/design/defects/"+id+".md"] = []byte(strings.Replace(defectFile, "%s", id, 1))
	}
	return fsys
}

func TestNewDefectNextID(t *testing.T) {
	p := load(t, defectFS(cfgWidth3, "D-10", "D-249b"))
	id, file, data, err := NewDefect(p, DefectOpts{
		Title: "Tab bar clips", Class: "unseen", Severity: "blocking",
		Rulings: []string{"tab-bar"}, Platforms: []string{"ios"}, Apps: []string{"slides"}, Frames: []string{"f1"},
	})
	require.NoError(t, err)
	assert.Equal(t, "D-250", id)
	assert.Equal(t, "docs/design/defects/D-250.md", file)
	assert.Equal(t, "---\nid: D-250\ntitle: Tab bar clips\nplatforms: [ios]\napps: [slides]\nrulings: [tab-bar]\nseverity: blocking\nclass: unseen\nstatus: open\nframes: [f1]\n---\n", string(data))
}

func TestNewDefectWidth4(t *testing.T) {
	p := load(t, defectFS(cfgWidth4))
	id, file, data, err := NewDefect(p, DefectOpts{Title: "First"})
	require.NoError(t, err)
	assert.Equal(t, "D-0001", id)
	assert.Equal(t, "docs/design/defects/D-0001.md", file)
	assert.Equal(t, "---\nid: D-0001\ntitle: First\nstatus: open\n---\n", string(data))
}

func TestNewDefectNeedsTitle(t *testing.T) {
	p := load(t, defectFS(cfgWidth4))
	_, _, _, err := NewDefect(p, DefectOpts{})
	assert.ErrorContains(t, err, "title")
}

func TestNewPass(t *testing.T) {
	fsys := project.MemFS{"gantry.yaml": []byte(cfgWidth3)}
	fsys["docs/design/passes/049-iphone/pass.md"] = []byte("---\nid: \"049\"\ntitle: x\ndate: 2026-11-04\nstatus: landed\n---\n")
	fsys["docs/design/passes/legacy/pass.md"] = []byte("---\nid: legacy\ntitle: x\ndate: 2026-11-04\nstatus: landed\n---\n")
	p := load(t, fsys)
	id, file, data, err := NewPass(p, "slides-v2", "Slides V2", "2026-11-27")
	require.NoError(t, err)
	assert.Equal(t, "050", id)
	assert.Equal(t, "docs/design/passes/050-slides-v2/pass.md", file)
	assert.Equal(t, "---\nid: \"050\"\ntitle: Slides V2\ndate: \"2026-11-27\"\nstatus: open\n---\n", string(data))

	empty := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3)})
	id, _, _, err = NewPass(empty, "first", "First", "2026-11-27")
	require.NoError(t, err)
	assert.Equal(t, "001", id)

	_, _, _, err = NewPass(p, "Bad Slug", "T", "2026-11-27")
	assert.ErrorContains(t, err, "slug")
	_, _, _, err = NewPass(p, "ok", "", "2026-11-27")
	assert.ErrorContains(t, err, "title")
}

func TestNewRuling(t *testing.T) {
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3)})
	file, data, err := NewRuling(p, "tab-bar", "Tab bar")
	require.NoError(t, err)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", file)
	assert.Equal(t, "---\nid: tab-bar\nnoun: Tab bar\nstatus: proposed\nowner: \"\"\ncells:\n  web: \"\"\n  ios: \"\"\nbox: \"\"\nassertions: []\n---\n", string(data))

	_, _, err = NewRuling(p, "Not Kebab", "N")
	assert.ErrorContains(t, err, "kebab-case")
	_, _, err = NewRuling(p, "", "N")
	assert.ErrorContains(t, err, "kebab-case")

	taken := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(rulingFile)})
	_, _, err = NewRuling(taken, "tab-bar", "Tab bar")
	assert.ErrorContains(t, err, "already exists")
}

func TestNewRulingMinimalFields(t *testing.T) {
	// Only what rulings.required names is written beside the cells.
	p := load(t, project.MemFS{"gantry.yaml": []byte("version: 1\nplatforms:\n  web: {}\nrulings:\n  required: [noun, cells]\n")})
	_, data, err := NewRuling(p, "x", "X")
	require.NoError(t, err)
	assert.Equal(t, "---\nid: x\nnoun: X\nstatus: proposed\ncells:\n  web: \"\"\n---\n", string(data))
}

func TestAmend(t *testing.T) {
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(rulingFile)})
	file, data, err := Amend(p, "tab-bar", records.Amendment{
		Date: "2026-11-27", Pass: "050", By: "reviewer", Summary: "Tab bar is 49pt", Change: "answer",
		Replaces:   records.Replaces{Ruling: "tab-bar", Pass: "049", Section: "geometry"},
		Assertions: []records.Assertion{{Kind: "ui-test", Ref: "T.testBar", Platform: "ios"}},
	})
	require.NoError(t, err)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", file)
	got := string(data)
	assert.Contains(t, got, "# keep me\n", "comments survive")
	assert.True(t, strings.HasSuffix(got, "---\nBody text.\n"), "body untouched")
	assert.Contains(t, got, "amendments:\n  - date: \"2026-11-27\"\n    pass: \"050\"\n    by: reviewer\n    summary: Tab bar is 49pt\n    change: answer\n    replaces: {ruling: tab-bar, pass: \"049\", section: geometry}\n    assertions:\n      - {kind: ui-test, ref: T.testBar, platform: ios}\n")

	// A second amendment appends, and `replaces: none` is the scalar.
	p2 := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": data})
	_, data2, err := Amend(p2, "tab-bar", records.Amendment{Date: "2026-11-28", Summary: "again", Replaces: records.Replaces{None: true}})
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(data2), "- date:"))
	assert.Contains(t, string(data2), "replaces: none")
	assert.NotContains(t, string(data2), "by:\n", "empty optional fields are omitted")

	_, _, err = Amend(p, "missing", records.Amendment{Date: "2026-11-27", Summary: "s"})
	assert.ErrorContains(t, err, "no ruling missing")
}

func TestAmendIntoEmptyAmendments(t *testing.T) {
	for _, form := range []string{"amendments: []\n"} {
		src := "---\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\ncells:\n  web: w\n  ios: i\n" + form + "---\n"
		p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(src)})
		_, data, err := Amend(p, "tab-bar", records.Amendment{Date: "2026-11-27", Summary: "s", Replaces: records.Replaces{None: true}})
		require.NoError(t, err, form)
		assert.Contains(t, string(data), "amendments:\n  - date: \"2026-11-27\"\n", form)
	}
}

func TestAmendBadSource(t *testing.T) {
	// The cells key is not a mapping, so the record still loads... use a
	// ruling whose amendments key is a scalar to prove Amend refuses it.
	src := "---\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\ncells:\n  web: w\n  ios: i\namendments: oops\n---\n"
	p := &project.Project{Config: load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3)}).Config,
		Rulings: map[string]*records.Ruling{"tab-bar": {ID: "tab-bar", File: "docs/design/rulings/tab-bar.md"}},
		Sources: map[string][]byte{"docs/design/rulings/tab-bar.md": []byte(src)}}
	_, _, err := Amend(p, "tab-bar", records.Amendment{Date: "2026-11-27", Summary: "s"})
	assert.ErrorContains(t, err, "amendments is not a list")
}

func TestEditDefect(t *testing.T) {
	const file = "docs/design/defects/D-10.md"
	src := "---\nid: D-10\ntitle: T\nplatforms: [ios, web] # both\napps: [slides]\nseverity: polish\nclass: residue\nstatus: wontfix\nwontfixReason: No time.\nissue: 7\nowes:\n  - {kind: gate, ref: chrome#pattern-has-row}\n---\n\nOld words.\n"
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), file: []byte(src)})
	body := " New words.\n"
	got, data, err := EditDefect(p, "D-10", DefectChange{Status: "open", DefectOpts: DefectOpts{
		Title: "Bar clips", Severity: "blocking", Class: "unread", Rulings: []string{"tab-bar"}, Platforms: []string{"ios", "web"}, Body: &body,
	}})
	require.NoError(t, err)
	assert.Equal(t, file, got)
	// The list that did not change keeps its comment; a list or text given empty is dropped; what a form does not show stays.
	assert.Equal(t, "---\nid: D-10\ntitle: Bar clips\nplatforms: [ios, web] # both\nrulings: [tab-bar]\nseverity: blocking\nclass: unread\nstatus: open\nissue: 7\nowes:\n  - {kind: gate, ref: chrome#pattern-has-row}\n---\n\nNew words.\n", string(data))

	// Without a body or a status, both stay, and so does the reason.
	_, data, err = EditDefect(p, "D-10", DefectChange{DefectOpts: DefectOpts{Title: "T", Platforms: []string{"web"}}})
	require.NoError(t, err)
	assert.Equal(t, "---\nid: D-10\ntitle: T\nplatforms: [web] # both\nstatus: wontfix\nwontfixReason: No time.\nissue: 7\nowes:\n  - {kind: gate, ref: chrome#pattern-has-row}\n---\n\nOld words.\n", string(data))

	// An empty account removes the one there was.
	empty := "  "
	_, data, err = EditDefect(p, "D-10", DefectChange{DefectOpts: DefectOpts{Title: "T", Body: &empty}})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "Old words")

	_, _, err = EditDefect(p, "D-10", DefectChange{DefectOpts: DefectOpts{Title: " "}})
	assert.ErrorContains(t, err, "title")
	_, data, err = EditDefect(p, "D-10", DefectChange{Status: "wontfix", WontfixReason: " The page goes in May. ", DefectOpts: DefectOpts{Title: "T"}})
	require.NoError(t, err)
	assert.Contains(t, string(data), "status: wontfix\n")
	assert.Contains(t, string(data), "wontfixReason: The page goes in May.\n")
	_, _, err = EditDefect(p, "D-10", DefectChange{Status: "wontfix", WontfixReason: " ", DefectOpts: DefectOpts{Title: "T"}})
	require.ErrorContains(t, err, "needs the reason why")
	_, _, err = EditDefect(p, "D-10", DefectChange{Status: "closed", DefectOpts: DefectOpts{Title: "T"}})
	assert.ErrorContains(t, err, "close a defect with its proof")
	_, _, err = EditDefect(p, "D-99", DefectChange{DefectOpts: DefectOpts{Title: "T"}})
	assert.ErrorContains(t, err, "no defect D-99")
}

func TestEditPass(t *testing.T) {
	const file = "docs/design/passes/001-first/pass.md"
	src := "---\nid: \"001\"\ntitle: First\ndate: 2026-11-27\nstatus: open # for now\nplatforms: [ios, web] # both\nrulings: [tab-bar]\n---\n\nOld words.\n"
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), file: []byte(src)})
	body := " What we saw.\n"
	got, data, err := EditPass(p, "001", PassChange{
		Title: "Tab bar", Date: "2026-11-28", Status: "landed", Apps: []string{"slides"}, Platforms: []string{"ios", "web"},
		Appearances: []string{"light"}, Defects: []string{"D-1"}, Body: &body,
	})
	require.NoError(t, err)
	assert.Equal(t, file, got)
	assert.Equal(t, "---\nid: \"001\"\ntitle: Tab bar\ndate: \"2026-11-28\"\nstatus: landed # for now\napps: [slides]\nplatforms: [ios, web] # both\nappearances: [light]\ndefects: [D-1]\n---\n\nWhat we saw.\n", string(data))

	// What is left out of the scalars, and the account, stays.
	_, data, err = EditPass(p, "001", PassChange{Title: "First", Platforms: []string{"ios", "web"}, Rulings: []string{"tab-bar"}})
	require.NoError(t, err)
	assert.Equal(t, src, string(data))

	_, _, err = EditPass(p, "001", PassChange{Title: " "})
	assert.ErrorContains(t, err, "a pass needs a title")
	_, _, err = EditPass(p, "001", PassChange{Title: "T", Status: "closed"})
	assert.ErrorContains(t, err, "status must be open or landed, not closed")
	_, _, err = EditPass(p, "009", PassChange{Title: "T"})
	assert.ErrorContains(t, err, "no pass 009")
}

func TestClose(t *testing.T) {
	p := load(t, defectFS(cfgWidth3, "D-10"))
	owes := []records.Owe{
		{Kind: "assertion", Assertion: &records.Assertion{Kind: "ui-test", Ref: "T.testX", Platform: "ios"}},
		{Kind: "primer", Primer: &records.PrimerRef{Platform: "ios", Line: "l1"}},
		{Kind: "gate", Gate: "chrome#pattern-has-row"},
		{Kind: "amendment", Amendment: "tab-bar@2026-11-27"},
	}
	file, data, err := Close(p, "D-10", owes)
	require.NoError(t, err)
	assert.Equal(t, "docs/design/defects/D-10.md", file)
	assert.Equal(t, "---\nid: D-10\ntitle: T\nseverity: blocking\nclass: unseen\nstatus: closed\nowes:\n  - {kind: assertion, ref: {kind: ui-test, ref: T.testX, platform: ios}}\n  - {kind: primer, ref: {platform: ios, line: l1}}\n  - {kind: gate, ref: chrome#pattern-has-row}\n  - {kind: amendment, ref: tab-bar@2026-11-27}\n---\n", string(data))

	// Closing again replaces the owes.
	p2 := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/defects/D-10.md": data})
	_, data2, err := Close(p2, "D-10", owes[2:3])
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data2), "- {kind:"))

	// No owes given leaves the existing ones.
	_, data3, err := Close(p2, "D-10", nil)
	require.NoError(t, err)
	assert.Equal(t, string(data), string(data3))

	_, _, err = Close(p, "D-99", owes)
	assert.ErrorContains(t, err, "no defect D-99")
}

func TestCloseBodyAndCommentsKept(t *testing.T) {
	src := "---\n# why\nid: D-1\ntitle: T\nstatus: open # now\n---\nNotes.\n"
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth4), "docs/design/defects/D-1.md": []byte(src)})
	_, data, err := Close(p, "D-1", []records.Owe{{Kind: "gate", Gate: "g#c"}})
	require.NoError(t, err)
	got := string(data)
	assert.Contains(t, got, "# why\n")
	assert.Contains(t, got, "status: closed # now\n")
	assert.True(t, strings.HasSuffix(got, "---\nNotes.\n"))
}

func TestParseOweGrammar(t *testing.T) {
	cases := []struct {
		in   string
		want records.Owe
		err  string
	}{
		{in: "assertion:ui-test:ios:T.testX", want: records.Owe{Kind: "assertion", Assertion: &records.Assertion{Kind: "ui-test", Platform: "ios", Ref: "T.testX"}}},
		{in: "assertion:unit-test:core:mod::test_x", want: records.Owe{Kind: "assertion", Assertion: &records.Assertion{Kind: "unit-test", Platform: "core", Ref: "mod::test_x"}}},
		{in: "primer:ios:wrong-1", want: records.Owe{Kind: "primer", Primer: &records.PrimerRef{Platform: "ios", Line: "wrong-1"}}},
		{in: "gate:chrome#pattern-has-row", want: records.Owe{Kind: "gate", Gate: "chrome#pattern-has-row"}},
		{in: "amendment:tab-bar@2026-11-27", want: records.Owe{Kind: "amendment", Amendment: "tab-bar@2026-11-27"}},
		{in: "assertion:ui-test:ios", err: "assertion:<kind>:<platform>:<symbol>"},
		{in: "assertion:ui-test::T.x", err: "assertion:<kind>:<platform>:<symbol>"},
		{in: "assertion:bogus:ios:T.x", err: "assertion kind"},
		{in: "primer:ios", err: "primer:<platform>:<line-id>"},
		{in: "gate:chrome", err: "gate:<gate>#<check>"},
		{in: "gate:#c", err: "gate:<gate>#<check>"},
		{in: "amendment:tab-bar", err: "amendment:<ruling>@<date>"},
		{in: "amendment:@2026-11-27", err: "amendment:<ruling>@<date>"},
		{in: "nonsense", err: "unknown owe"},
		{in: "widget:x", err: "unknown owe kind widget"},
		{in: "", err: "unknown owe"},
	}
	for _, c := range cases {
		got, err := ParseOwe(c.in)
		if c.err != "" {
			assert.ErrorContains(t, err, c.err, c.in)
			continue
		}
		require.NoError(t, err, c.in)
		assert.Equal(t, c.want, got, c.in)
	}
}

func TestParseAssertionAndReplaces(t *testing.T) {
	a, err := ParseAssertion("ui-test:ios:T.testX")
	require.NoError(t, err)
	assert.Equal(t, records.Assertion{Kind: "ui-test", Platform: "ios", Ref: "T.testX"}, a)
	for _, bad := range []string{"ui-test:ios", "ui-test::x", "nope:ios:x", ""} {
		_, err = ParseAssertion(bad)
		assert.Error(t, err, bad)
	}

	r, err := ParseReplaces("none")
	require.NoError(t, err)
	assert.Equal(t, records.Replaces{None: true}, r)
	r, err = ParseReplaces("tab-bar:049:geometry")
	require.NoError(t, err)
	assert.Equal(t, records.Replaces{Ruling: "tab-bar", Pass: "049", Section: "geometry"}, r)
	r, err = ParseReplaces("tab-bar:049")
	require.NoError(t, err)
	assert.Equal(t, records.Replaces{Ruling: "tab-bar", Pass: "049"}, r)
	for _, bad := range []string{"", "tab-bar", ":049", "tab-bar:", "a:b:c:d"} {
		_, err = ParseReplaces(bad)
		assert.ErrorContains(t, err, "<ruling:pass:section>", bad)
	}
}

func TestEditRefusesAnUnreadableRecord(t *testing.T) {
	cfg := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3)}).Config
	for name, src := range map[string]string{
		"no front matter": "no fence\n",
		"bad yaml":        "---\nid: [\n---\n",
	} {
		p := &project.Project{Config: cfg,
			Defects: map[string]*records.Defect{"D-1": {ID: "D-1", File: "docs/design/defects/D-1.md"}},
			Sources: map[string][]byte{"docs/design/defects/D-1.md": []byte(src)}}
		_, _, err := Close(p, "D-1", nil)
		assert.ErrorContains(t, err, "docs/design/defects/D-1.md", name)
	}
}

func TestNewDefectNeverOverwrites(t *testing.T) {
	// A file that does not parse still holds its number.
	fsys := defectFS(cfgWidth4)
	fsys["docs/design/defects/D-0001.md"] = []byte("---\nid: [\n---\n")
	// So does one whose id differs from its name.
	fsys["docs/design/defects/D-0002.md"] = []byte("---\nid: D-0007\ntitle: T\nstatus: open\n---\n")
	p := load(t, fsys)
	id, _, _, err := NewDefect(p, DefectOpts{Title: "T"})
	require.NoError(t, err)
	assert.Equal(t, "D-0008", id)

	// An unparsable file whose stem is above every loaded ID holds its
	// number by its name alone, suffix and all.
	fsys["docs/design/defects/D-0012b.md"] = []byte("---\nid: [\n---\n")
	p = load(t, fsys)
	id, _, _, err = NewDefect(p, DefectOpts{Title: "T"})
	require.NoError(t, err)
	assert.Equal(t, "D-0013", id)
}

func TestNewPassNeverOverwrites(t *testing.T) {
	fsys := project.MemFS{"gantry.yaml": []byte(cfgWidth3)}
	fsys["docs/design/passes/004-broken/pass.md"] = []byte("---\nid: [\n---\n")
	p := load(t, fsys)
	id, _, _, err := NewPass(p, "next", "Next", "2026-11-27")
	require.NoError(t, err)
	assert.Equal(t, "005", id, "the unparsable pass still holds 004")
}

func TestBaseRulingIsReadOnly(t *testing.T) {
	p := load(t, project.MemFS{"gantry.yaml": []byte(cfgWidth3), "docs/design/rulings/tab-bar.md": []byte(rulingFile)})
	r := p.Rulings["tab-bar"]
	require.NoError(t, ReadOnly(r))
	r.Base = "suite"
	err := ReadOnly(r)
	require.ErrorIs(t, err, ErrBaseRuling)
	assert.ErrorContains(t, err, `base "suite"`)
	_, _, err = Amend(p, "tab-bar", records.Amendment{Date: "2026-11-27", Pass: "050", By: "r", Summary: "s", Change: "answer"})
	require.ErrorIs(t, err, ErrBaseRuling)
	_, _, err = NewRuling(p, "tab-bar", "Tab bar")
	assert.ErrorContains(t, err, "extends.overrides")
}

func TestNewDefectWithIDRendersReservedIdentityWithoutAllocatingAgain(t *testing.T) {
	fsys := defectFS(cfgWidth4, "D-0004")
	fsys["docs/design/defects/D-0007.md"] = []byte("---\nid: [\n---\n")
	p := load(t, fsys)
	quotation := "Quotation\n"
	file, data, err := NewDefectWithID(p, "D-0009", DefectOpts{Title: "Imported", Source: "figma-comment:test", Body: &quotation})
	require.NoError(t, err)
	assert.Equal(t, "docs/design/defects/D-0009.md", file)
	assert.Contains(t, string(data), "source: figma-comment:test\n")
	assert.Contains(t, string(data), "Quotation\n")
	for _, id := range []string{"D-0000", "D-9", "D-0009b", "../D-0009", "D-0004", "D-0007"} {
		_, _, err := NewDefectWithID(p, id, DefectOpts{Title: "Imported"})
		assert.Error(t, err, id)
	}
	_, _, err = NewDefectWithID(p, "D-0009", DefectOpts{})
	assert.ErrorContains(t, err, "title")
}
