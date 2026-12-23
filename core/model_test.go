// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
)

func referenceSlice(t *testing.T) Files {
	t.Helper()
	return readTree(t, filepath.Join("..", "examples", "reference-slice"))
}

func TestModelReferenceSlice(t *testing.T) {
	m, err := Model(referenceSlice(t))
	require.NoError(t, err)
	assert.Zero(t, m.LoadErrors)

	var nouns, ids []string
	for _, r := range m.Rulings {
		nouns = append(nouns, r.Noun)
		ids = append(ids, r.ID)
	}
	assert.Len(t, m.Rulings, 3)
	assert.True(t, slices.IsSorted(nouns), nouns)
	assert.Contains(t, ids, "mobile-tab-bar")

	i := slices.Index(ids, "mobile-tab-bar")
	cells := m.Rulings[i].Cells
	assert.Len(t, cells, 5)
	for _, pl := range m.Config.Platforms {
		assert.Contains(t, cells, pl)
	}
	assert.Equal(t, []string{"web", "macos", "ios", "android", "windows"}, m.Config.Platforms)
	assert.Equal(t, "iOS", m.Config.PlatformLabels["ios"])
	assert.NotEmpty(t, m.Rulings[i].Cells["ios"].Default)
	assert.NotNil(t, m.Rulings[i].Cells["ios"].Apps)

	require.Len(t, m.Defects, 1)
	d := m.Defects[0]
	assert.Equal(t, "D-042", d.ID)
	assert.Equal(t, "closed", d.Status)
	require.Len(t, d.Owes, 2)
	assert.Equal(t, "assertion", d.Owes[0].Kind)
	assert.Equal(t, "TabBarIOSTests.testBarClearsTheHomeIndicator", d.Owes[0].Assertion.Ref)
	assert.Equal(t, "ios", d.Owes[1].Primer.Platform)
	assert.Equal(t, "tab-bar-safe-area", d.Owes[1].Primer.Line)
	assert.Contains(t, m.CitedBy["defect:D-042"], "primer:ios")

	assert.Len(t, m.Primers, 1)
	assert.NotEmpty(t, m.Primers[0].Lines)
	assert.NotEmpty(t, m.Passes)
	assert.Equal(t, "D-", m.Config.DefectPrefix)
	assert.NotNil(t, m.Config.Gates)
}

func TestModelJSONHasNoNulls(t *testing.T) {
	for name, f := range projects(t) {
		m, err := Model(f)
		require.NoError(t, err, name)
		data, err := json.Marshal(m)
		require.NoError(t, err)
		assert.NotContains(t, string(data), "null", name)
	}
}

func TestModelEmptyProject(t *testing.T) {
	m, err := Model(Files{"gantry.yaml": "version: 1\ncontent: docs\nplatforms:\n  web:\n    label: Web\n"})
	require.NoError(t, err)
	assert.Empty(t, m.Rulings)
	assert.Empty(t, m.Defects)
	assert.Empty(t, m.Passes)
	assert.Empty(t, m.Primers)
	assert.Empty(t, m.Frames)
	assert.Empty(t, m.CitedBy)
	assert.Equal(t, []string{"web"}, m.Config.Platforms)
	data, err := json.Marshal(m)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "null")
	assert.Contains(t, string(data), `"rulings":[]`)
	assert.Contains(t, string(data), `"citedBy":{}`)
}

func TestModelPartialLoad(t *testing.T) {
	f := referenceSlice(t)
	f["docs/design/rulings/mobile-tab-bar.md"] = "---\nid: [oops\n---\n"
	m, err := Model(f)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, m.LoadErrors, 1)
	assert.Len(t, m.Rulings, 2)
	for _, r := range m.Rulings {
		assert.NotEqual(t, "mobile-tab-bar", r.ID)
	}
	assert.Len(t, m.Defects, 1)
}

func TestModelUnparseableConfig(t *testing.T) {
	m, err := Model(Files{"gantry.yaml": "version: [\n"})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, m.LoadErrors, 1)
	assert.Empty(t, m.Rulings)
	data, err := json.Marshal(m)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "null")
}

func TestModelErrors(t *testing.T) {
	_, err := Model(Files{"a/../b": "x"})
	assert.ErrorIs(t, err, ErrInvalidPath)
	_, err = Model(Files{})
	assert.ErrorIs(t, err, ErrNoProject)
}

func TestModelAmendmentsAndLists(t *testing.T) {
	m, err := Model(referenceSlice(t))
	require.NoError(t, err)
	var withAmendments int
	for _, r := range m.Rulings {
		assert.NotNil(t, r.Fields)
		assert.NotNil(t, r.Assertions)
		assert.NotNil(t, r.Refs)
		assert.NotNil(t, r.Apps)
		for _, a := range r.Amendments {
			withAmendments++
			assert.NotNil(t, a.Assertions)
			assert.NotNil(t, a.Evidence)
		}
	}
	assert.Positive(t, withAmendments)
}

func TestModelFieldsDatesAndFrames(t *testing.T) {
	f := referenceSlice(t)
	f["gantry.yaml"] = strings.Replace(f["gantry.yaml"], "required: [", "required: [reviewed, ", 1)
	for _, name := range []string{"editability", "mobile-tab-bar", "naming-labels"} {
		file := "docs/design/rulings/" + name + ".md"
		f[file] = strings.Replace(f[file], "---\n", "---\nreviewed: 2026-09-15\n", 1)
	}
	sha := strings.Repeat("ab", 32)
	f["docs/design/evidence/manifest.yaml"] = "frames:\n  - {id: f1, sha256: " + sha + ", bytes: 3, mime: image/png, platform: ios}\n"
	m, err := Model(f)
	require.NoError(t, err)
	require.Zero(t, m.LoadErrors)
	require.Len(t, m.Frames, 1)
	assert.Equal(t, "f1", m.Frames[0].ID)
	assert.Equal(t, int64(3), m.Frames[0].Bytes)
	for _, r := range m.Rulings {
		assert.Equal(t, "2026-09-15", r.Fields["reviewed"], r.ID)
	}
}

func TestModelPlainValues(t *testing.T) {
	tm := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, map[string]any{"a": []any{"2026-09-15", int64(1)}, "b": map[string]any{"1": "2026-09-15"}},
		PlainForTest(map[string]any{"a": []any{tm, int64(1)}, "b": map[any]any{1: tm}}))
}

func TestQueryMatchesCLI(t *testing.T) {
	dir := writeTree(t, referenceSlice(t))
	_, out := gantry(t, "--dir", dir, "query", "defects", "status=closed")
	got, err := Query(referenceSlice(t), "defects status=closed")
	require.NoError(t, err)
	var ids []string
	for _, r := range got {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	assert.Equal(t, strings.Fields(out), ids)
	assert.NotEmpty(t, ids)
}

func TestQueryErrors(t *testing.T) {
	_, err := Query(referenceSlice(t), "nonsense")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query")
	_, err = Query(Files{"gantry.yaml": "version: [\n"}, "defects")
	assert.ErrorIs(t, err, ErrNotLoaded)
	_, err = Query(Files{}, "defects")
	assert.ErrorIs(t, err, ErrNoProject)
	_, err = Query(Files{"/x": ""}, "defects")
	assert.ErrorIs(t, err, ErrInvalidPath)
}

func TestRulesMatchesCLI(t *testing.T) {
	_, out := gantry(t, "rules", "--json")
	var report struct {
		Rules []struct {
			ID, Rung, Kind, Default, Summary, Docs string
			CLI                                    bool
		}
	}
	require.NoError(t, json.Unmarshal([]byte(out), &report))
	got := Rules()
	require.Len(t, got, len(report.Rules))
	for i, r := range report.Rules {
		assert.Equal(t, r.ID, got[i].ID)
		assert.Equal(t, r.Rung, got[i].Rung)
		assert.Equal(t, r.Kind, got[i].Kind)
		assert.Equal(t, r.Default, got[i].Default)
		assert.Equal(t, r.Summary, got[i].Summary)
		assert.Equal(t, r.Docs, got[i].Docs)
		assert.Equal(t, r.CLI, got[i].CLI)
		assert.Equal(t, r.ID == "base-empty" || r.ID == "base-unavailable", r.CLI, "only the CLI's own findings are marked cli")
	}
	data, err := json.Marshal(got[0])
	require.NoError(t, err)
	assert.Contains(t, string(data), `"id"`)
	assert.Contains(t, string(data), `"docs"`)
}

func TestModelIsFastAtSize(t *testing.T) {
	f := referenceSlice(t)
	for i := range 150 {
		src := f["docs/design/rulings/mobile-tab-bar.md"]
		id := fmt.Sprintf("clone-%03d", i)
		src = strings.Replace(src, "id: mobile-tab-bar", "id: "+id, 1)
		f["docs/design/rulings/"+id+".md"] = src + "\nSee @defect:D-042 and @ruling:editability.\n"
	}
	for i := range 300 {
		src := f["docs/design/defects/D-042.md"]
		id := fmt.Sprintf("D-%03d", 100+i)
		src = strings.Replace(src, "id: D-042", "id: "+id, 1)
		f["docs/design/defects/"+id+".md"] = src + "\nSee @ruling:mobile-tab-bar.\n"
	}
	start := time.Now()
	m, err := Model(f)
	elapsed := time.Since(start)
	require.NoError(t, err)
	require.Len(t, m.Defects, 301)
	// 5s leaves room for -race on a loaded runner. The regression this
	// guards against, a per-record citation scan, took 5.8s here; the
	// fixed Model takes 43ms, so a miss is a real regression, not noise.
	assert.Less(t, elapsed, 5*time.Second, "Model took %s; it was 5.8s with a per-record citation scan", elapsed)
	t.Logf("Model on %d rulings, %d defects: %s", len(m.Rulings), len(m.Defects), elapsed)
}

func TestModelCitedByOmitsDanglingRefs(t *testing.T) {
	f := referenceSlice(t)
	file := "docs/design/rulings/editability.md"
	f[file] += "\nSee @defect:D-999, @ruling:nope and @defect:D-042.\n"
	m, err := Model(f)
	require.NoError(t, err)
	assert.NotContains(t, m.CitedBy, "defect:D-999")
	assert.NotContains(t, m.CitedBy, "ruling:nope")
	assert.Contains(t, m.CitedBy["defect:D-042"], "ruling:editability")
}

func TestModelTestGlobs(t *testing.T) {
	m, err := Model(referenceSlice(t))
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		"web": {}, "macos": {"tests/macos/**/*.swift"}, "ios": {"tests/ios/**/*.swift"}, "android": {}, "windows": {},
	}, m.Config.TestGlobs)

	f := Files{"gantry.yaml": "version: 1\ncontent: docs\nplatforms:\n  web:\n    label: Web\n    tests: [\"a/**/*.ts\"]\ncore:\n  label: Core\n  tests: [\"b/*_test.go\"]\n"}
	m, err = Model(f)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"web": {"a/**/*.ts"}, "core": {"b/*_test.go"}}, m.Config.TestGlobs)

	m, err = Model(Files{"gantry.yaml": "version: [\n"})
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{}, m.Config.TestGlobs)
	data, err := json.Marshal(m.Config)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"testGlobs":{}`)
}

func TestModelClassOwes(t *testing.T) {
	m, err := Model(referenceSlice(t))
	require.NoError(t, err)
	require.Len(t, m.Config.ClassOwes, len(m.Config.Classes))
	for _, c := range m.Config.Classes {
		assert.Contains(t, m.Config.ClassOwes, c)
	}
	assert.Equal(t, ClassOwes{AnyOf: []string{"gate", "assertion"}, AllOf: []string{}, AssertionKinds: []string{"ui-test"}}, m.Config.ClassOwes["unseen"])
	assert.Equal(t, ClassOwes{AnyOf: []string{"amendment"}, AllOf: []string{}, AssertionKinds: []string{}}, m.Config.ClassOwes["unruled"])

	f := Files{"gantry.yaml": "version: 1\ncontent: docs\nplatforms:\n  web:\n    label: Web\n" +
		"defects:\n  classes:\n    both:\n      owes:\n        allOf: [primer, amendment]\n"}
	m, err = Model(f)
	require.NoError(t, err)
	assert.Equal(t, map[string]ClassOwes{"both": {AnyOf: []string{}, AllOf: []string{"primer", "amendment"}, AssertionKinds: []string{}}}, m.Config.ClassOwes)
	data, err := json.Marshal(m.Config)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"classOwes":{"both":{"anyOf":[],"allOf":["primer","amendment"],"assertionKinds":[]}}`)

	m, err = Model(Files{"gantry.yaml": "version: [\n"})
	require.NoError(t, err)
	assert.Equal(t, map[string]ClassOwes{}, m.Config.ClassOwes)
}

func TestModelExposesCanonicalDesignCitations(t *testing.T) {
	f := referenceSlice(t)
	file := "docs/design/rulings/mobile-tab-bar.md"
	f[file] = strings.Replace(f[file], "assertions:", "design: [\"https://www.figma.com/design/DesignKey/Plans?node-id=01-002\", \"@screen:trip.timeline\"]\nassertions:", 1)
	m, err := Model(f)
	require.NoError(t, err)
	require.Zero(t, m.LoadErrors)
	for _, r := range m.Rulings {
		if r.ID == "mobile-tab-bar" {
			assert.Equal(t, []string{"@figma:DesignKey/01:002", "@screen:trip.timeline"}, r.Design)
		} else {
			assert.Empty(t, r.Design)
			assert.NotNil(t, r.Design)
		}
	}
}

func TestModelExposesFigmaCommentSource(t *testing.T) {
	files := referenceSlice(t)
	const path = "docs/design/defects/D-042.md"
	files[path] = strings.Replace(files[path], "\n---\n", "\nsource: figma-comment:12345\n---\n", 1)
	m, err := Model(files)
	require.NoError(t, err)
	require.Zero(t, m.LoadErrors)
	require.Len(t, m.Defects, 1)
	assert.Equal(t, "figma-comment:12345", m.Defects[0].Source)
}

func TestModelExposesPenpotOriginAndCanonicalDesignCitations(t *testing.T) {
	f := referenceSlice(t)
	const file = "12345678-1234-1234-1234-123456789abc"
	const page = "23456789-1234-1234-1234-123456789abc"
	const shape = "3456789a-1234-1234-1234-123456789abc"
	const base = "https://design.example.test:8443"
	f["gantry.yaml"] += "\npenpot:\n  baseUrl: " + base + "\n"
	path := "docs/design/rulings/mobile-tab-bar.md"
	f[path] = strings.Replace(f[path], "assertions:", "design: [\""+base+"/?screen=workspace&file-id="+file+"&page-id="+page+"&board-id="+shape+"\"]\nassertions:", 1)
	m, err := Model(f)
	require.NoError(t, err)
	require.Zero(t, m.LoadErrors)
	assert.Equal(t, base, m.Config.PenpotBaseURL)
	for _, r := range m.Rulings {
		if r.ID == "mobile-tab-bar" {
			assert.Equal(t, []string{"@penpot:" + file + "/" + shape + "#" + page}, r.Design)
		}
	}
}

func TestModelPreservesFigmaFrameIdentityWithoutDeviceFields(t *testing.T) {
	f := referenceSlice(t)
	f["docs/design/evidence/manifest.yaml"] = "frames:\n  - {id: f1, sha256: " + strings.Repeat("ab", 32) + ", bytes: 3, mime: image/png, source: figma, figma: {file: ExampleKey, node: '1:2', version: '123', scale: 2}}\n"
	m, err := Model(f)
	require.NoError(t, err)
	require.Zero(t, m.LoadErrors)
	require.Len(t, m.Frames, 1)
	frame := m.Frames[0]
	assert.Equal(t, "figma", frame.Source)
	assert.Equal(t, &FigmaProvenance{File: "ExampleKey", Node: "1:2", Version: "123", Scale: 2}, frame.Figma)
	assert.Empty(t, frame.Device)
	assert.Empty(t, frame.Platform)
}
