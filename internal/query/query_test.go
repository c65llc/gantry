// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package query

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

const cfg = "version: 1\nplatforms:\n  web: {}\n  ios: {}\n"

func fixture(t *testing.T) *project.Project {
	t.Helper()
	fsys := project.MemFS{
		"gantry.yaml":                          []byte(cfg),
		"docs/design/rulings/tab-bar.md":       []byte("---\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\nowner: split\ncells:\n  web: w\n  ios: i\nrefs: [\"@defect:D-2\"]\namendments:\n  - {date: 2026-11-27, summary: s, pass: \"001\", replaces: {ruling: old, pass: \"001\"}, evidence: [f-a]}\n---\nSee D-1 and @pass:001.\n"),
		"docs/design/rulings/old.md":           []byte("---\nid: old\nnoun: Old\nstatus: retired\nsupersededBy: tab-bar\n---\n"),
		"docs/design/defects/D-1.md":           []byte("---\nid: D-1\ntitle: One\nstatus: open\nplatforms: [ios, web]\nseverity: blocking\nrulings: [tab-bar]\nissue: 12\n---\n"),
		"docs/design/defects/D-2.md":           []byte("---\nid: D-2\ntitle: Two\nstatus: open\nplatforms: [web]\nlegacyDuplicateOf: D-1\n---\n"),
		"docs/design/defects/D-2b.md":          []byte("---\nid: D-2b\ntitle: Two b\nstatus: open\nlegacyDuplicateOf: D-2\n---\n"),
		"docs/design/defects/D-10.md":          []byte("---\nid: D-10\ntitle: Ten\nstatus: closed\nplatforms: [ios]\nowes:\n  - kind: amendment\n    ref: tab-bar@2026-11-27\n---\n"),
		"docs/design/passes/001-first/pass.md": []byte("---\nid: \"001\"\ntitle: First\ndate: 2026-11-04\nstatus: open\ndefects: [D-1]\n---\n"),
		"docs/design/primers/ios.md":           []byte("---\nplatform: ios\nlines:\n  - {id: l1, wrong: a, right: b, defect: D-2}\n---\n"),
		"docs/design/evidence/manifest.yaml":   []byte("frames:\n  - {id: f-b, sha256: \"aa\", bytes: 1, mime: image/png, platform: ios, pass: \"001\"}\n  - {id: f-a, sha256: \"bb\", bytes: 2, mime: image/png, platform: web}\n"),
	}
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	require.NotNil(t, p)
	return p
}

func ids(t *testing.T, got []any) []string {
	t.Helper()
	var out []string
	for _, g := range got {
		out = append(out, g.(map[string]any)["id"].(string))
	}
	return out
}

func TestQueryDefectsOpenIOS(t *testing.T) {
	got, err := Run(fixture(t), "defects status=open platforms=ios")
	require.NoError(t, err)
	assert.Equal(t, []string{"D-1"}, ids(t, got))
}

func TestQueryKinds(t *testing.T) {
	p := fixture(t)
	cases := map[string][]string{
		"defects":                       {"D-1", "D-2", "D-2b", "D-10"},
		"defects status=open":           {"D-1", "D-2", "D-2b"},
		"defects id=D-2b":               {"D-2b"},
		"defects platforms=web":         {"D-1", "D-2"},
		"defects issue=12":              {"D-1"},
		"defects rulings=tab-bar":       {"D-1"},
		"defects status=open class=x":   nil,
		"rulings":                       {"old", "tab-bar"},
		"rulings status=ruled":          {"tab-bar"},
		"rulings owner=split noun=Nope": nil,
		"passes":                        {"001"},
		"passes date=2026-11-04":        {"001"},
		"frames":                        {"f-a", "f-b"},
		"frames platform=ios":           {"f-b"},
		"  defects   status=closed  ":   {"D-10"},
	}
	for expr, want := range cases {
		got, err := Run(p, expr)
		require.NoError(t, err, expr)
		assert.Equal(t, want, ids(t, got), expr)
	}
}

func TestQueryJSONShape(t *testing.T) {
	got, err := Run(fixture(t), "passes")
	require.NoError(t, err)
	data, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"001","title":"First","date":"2026-11-04","status":"open","defects":["D-1"]}]`, string(data))
}

func TestQueryErrors(t *testing.T) {
	p := fixture(t)
	for expr, msg := range map[string]string{
		"":               "expected a query",
		"widgets":        "unknown kind widgets",
		"defects status": "field=value",
		"defects =open":  "field=value",
		"defects nope=x": "unknown field nope for defects",
	} {
		_, err := Run(p, expr)
		assert.ErrorContains(t, err, msg, expr)
	}
}

func TestFind(t *testing.T) {
	p := fixture(t)
	for ref, want := range map[string]string{
		"tab-bar": "ruling:tab-bar", "@ruling:tab-bar": "ruling:tab-bar", "ruling:tab-bar": "ruling:tab-bar",
		"D-1": "defect:D-1", "@defect:D-1": "defect:D-1", "001": "pass:001", "@pass:001": "pass:001",
		"f-a": "frame:f-a", "@evidence:f-a": "frame:f-a", "ios": "primer:ios",
	} {
		r, ok := Find(p, ref)
		require.True(t, ok, ref)
		assert.Equal(t, want, r.Kind+":"+r.ID, ref)
	}
	for _, ref := range []string{"nope", "@defect:nope", "@ruling:D-1", "@widget:x"} {
		_, ok := Find(p, ref)
		assert.False(t, ok, ref)
	}
	r, _ := Find(p, "D-1")
	assert.Equal(t, "docs/design/defects/D-1.md", r.File)
	assert.Contains(t, string(r.Source), "title: One")
	r, _ = Find(p, "tab-bar")
	assert.Equal(t, "See D-1 and @pass:001.\n", string(r.Body))
	r, _ = Find(p, "f-a")
	assert.Equal(t, "docs/design/evidence/manifest.yaml", r.File)
	assert.Equal(t, "bb", r.Front["sha256"])
	assert.Contains(t, string(r.Source), "id: f-a")
}

func TestCitedBy(t *testing.T) {
	p := fixture(t)
	keys := func(ref string) []string {
		r, ok := Find(p, ref)
		require.True(t, ok, ref)
		var out []string
		for _, c := range CitedBy(p, r) {
			out = append(out, c.Kind+":"+c.ID)
		}
		return out
	}
	// A defect is cited by a ruling's body and refs, a pass's defects and a primer line.
	assert.Equal(t, []string{"defect:D-2", "pass:001", "ruling:tab-bar"}, keys("D-1"))
	assert.Equal(t, []string{"defect:D-2b", "primer:ios", "ruling:tab-bar"}, keys("D-2"))
	// A ruling is cited by a defect's rulings and by an amendment owe.
	assert.Equal(t, []string{"defect:D-1", "defect:D-10", "ruling:old"}, keys("tab-bar"))
	assert.Equal(t, []string{"ruling:tab-bar"}, keys("old"), "a replaced ruling is cited by the amendment that replaces it")
	// A pass is cited by its frames and by a body ref.
	assert.Equal(t, []string{"frame:f-b", "ruling:tab-bar"}, keys("001"))
	assert.Equal(t, []string{"ruling:tab-bar"}, keys("f-a"))
}

func TestNoManifest(t *testing.T) {
	p, _, err := project.Load(project.MemFS{"gantry.yaml": []byte(cfg)})
	require.NoError(t, err)
	got, err := Run(p, "frames")
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.NotNil(t, got, "an empty result is an empty list, not null")
}

func TestQueryUnknownFieldNamesTheValidOnes(t *testing.T) {
	p := fixture(t)
	_, err := Run(p, "defects platfrom=ios")
	require.Error(t, err)
	assert.ErrorContains(t, err, "unknown field platfrom for defects")
	assert.ErrorContains(t, err, "platforms")
	assert.ErrorContains(t, err, "severity")

	_, err = Run(p, "frames colour=red")
	assert.ErrorContains(t, err, "sha256")

	_, err = Run(p, "passes owner=os")
	assert.ErrorContains(t, err, "unknown field owner for passes")
}

func TestQueryRulingProfileFieldsAreFields(t *testing.T) {
	fsys := project.MemFS{
		"gantry.yaml":                    []byte(cfg + "rulings:\n  required: [noun, cells, touch]\n"),
		"docs/design/rulings/tab-bar.md": []byte("---\nid: tab-bar\nnoun: Tab bar\nstatus: ruled\ncells:\n  web: w\n  ios: i\ntouch: 44\n---\n"),
	}
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	got, err := Run(p, "rulings touch=44")
	require.NoError(t, err)
	assert.Equal(t, []string{"tab-bar"}, ids(t, got))
	_, err = Run(p, "rulings box=1")
	assert.ErrorContains(t, err, "unknown field box for rulings")
	assert.ErrorContains(t, err, "touch")
	var fe *FieldError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, "box", fe.Field)
	assert.Equal(t, "rulings", fe.Kind)
	assert.Contains(t, fe.Valid, "touch")
	assert.NotContains(t, fe.Schema, "touch", "the schema's fields leave the profile's out")
	assert.Contains(t, fe.Schema, "noun")
}

func TestQuerySingularListAliases(t *testing.T) {
	p := fixture(t)
	for alias, list := range map[string]string{"platform=ios": "platforms=ios", "ruling=tab-bar": "rulings=tab-bar", "app=slides": "apps=slides", "frame=f-a": "frames=f-a"} {
		want, err := Run(p, "defects "+list)
		require.NoError(t, err, list)
		got, err := Run(p, "defects "+alias)
		require.NoError(t, err, alias)
		assert.Equal(t, want, got, alias)
	}
	got, err := Run(p, "defects status=open platform=ios")
	require.NoError(t, err)
	assert.Equal(t, []string{"D-1"}, ids(t, got))
}

func TestQueryDefectOrderIsTotal(t *testing.T) {
	fsys := project.MemFS{"gantry.yaml": []byte(cfg)}
	for _, id := range []string{"D-10", "D-5_", "D-9", "D-2b", "D-2"} {
		fsys["docs/design/defects/"+id+".md"] = []byte("---\nid: " + id + "\ntitle: T\nstatus: open\n---\n")
	}
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	got, err := Run(p, "defects")
	require.NoError(t, err)
	assert.Equal(t, []string{"D-2", "D-2b", "D-9", "D-10", "D-5_"}, ids(t, got))
}

func TestCitedByIndexMatchesCitedBy(t *testing.T) {
	p := fixture(t)
	// Self and repeated citations.
	p.Rulings["tab-bar"].Body = append(p.Rulings["tab-bar"].Body, []byte("\nsee @defect:D-1 and @defect:D-1 and @ruling:tab-bar\n")...)
	idx := CitedByIndex(p)
	for _, r := range All(p) {
		key := r.Kind + ":" + r.ID
		var want []string // the per-record scan the index replaces
		for _, o := range All(p) {
			if (o.Kind != r.Kind || o.ID != r.ID) && slices.Contains(cites(p, o), key) {
				want = append(want, o.Kind+":"+o.ID)
			}
		}
		var got []string
		for _, c := range idx[key] {
			got = append(got, c.Kind+":"+c.ID)
		}
		assert.Equal(t, want, got, key)
		assert.Equal(t, len(got), len(CitedBy(p, r)), key)
	}
}

func TestShown(t *testing.T) {
	r, ok := Find(fixture(t), "tab-bar")
	require.True(t, ok)
	got := r.Shown()
	assert.Equal(t, Shown{Kind: Ruling, ID: "tab-bar", File: r.File, Front: r.Front, Body: "See D-1 and @pass:001.\n"}, got)
	data, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Regexp(t, `^\{"kind":"ruling","id":"tab-bar","file":"[^"]+","front":\{.*\},"body":"See D-1`, string(data))
}
