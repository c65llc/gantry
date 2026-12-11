// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package diag

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteTextLines(t *testing.T) {
	ds := []Diagnostic{
		{Rule: "r2", Severity: Warn, File: "b.md", Path: "x.y", Line: 12, Message: "warned"},
		{Rule: "r1", Severity: Error, File: "a.md", Message: "bad"},
		{Rule: "r3", Severity: Info, File: "a.md", Line: 2, Message: "fyi"},
	}
	var buf bytes.Buffer
	WriteText(&buf, ds, nil)
	want := "a.md: error r1: bad\n" +
		"a.md:2: info r3: fyi\n" +
		"b.md:12: warn r2: warned (x.y)\n"
	assert.Equal(t, want, buf.String())
}

func TestWriteTextFindingWithoutFile(t *testing.T) {
	ds := []Diagnostic{
		{Rule: "sibling-unchecked", Severity: Info, Message: "1 @screen refs unchecked (no starboard.yaml)"},
		{Rule: "r1", Severity: Error, File: "a.md", Line: 3, Message: "bad"},
	}
	var buf bytes.Buffer
	WriteText(&buf, ds, nil)
	want := "info sibling-unchecked: 1 @screen refs unchecked (no starboard.yaml)\n" +
		"a.md:3: error r1: bad\n"
	assert.Equal(t, want, buf.String())
}

func TestGitHubAnnotationWithoutFile(t *testing.T) {
	var buf bytes.Buffer
	WriteGitHub(&buf, []Diagnostic{{Rule: "sibling-unchecked", Severity: Info, Line: 4, Message: "2 refs unchecked"}}, nil)
	assert.Equal(t, "::notice title=sibling-unchecked::2 refs unchecked\n", buf.String())
}

func TestTextTallyNamesZeroExamined(t *testing.T) {
	var buf bytes.Buffer
	WriteText(&buf, nil, []TallyRow{
		{Rung: RungSchema, Rule: "ruling-cell-blank", Examined: 0},
		{Rung: RungHistory, Rule: "baseline-grew", Skipped: "no --base"},
	})
	out := buf.String()
	assert.Contains(t, out, "schema ruling-cell-blank: examined 0, findings 0\n")
	assert.Contains(t, out, "history baseline-grew: examined 0, findings 0 (skipped: no --base)\n")
}

func TestTextTallyShowsBaselined(t *testing.T) {
	var buf bytes.Buffer
	WriteText(&buf, nil, []TallyRow{
		{Rung: RungRefs, Rule: "a", Examined: 5, Findings: 1, Baselined: 4},
		{Rung: RungRefs, Rule: "b", Examined: 5, Baselined: 2, Skipped: "why"},
	})
	assert.Contains(t, buf.String(), "refs a: examined 5, findings 1 (+4 baselined)\n")
	assert.Contains(t, buf.String(), "refs b: examined 5, findings 0 (+2 baselined) (skipped: why)\n")
}

func TestJSONTallyBaselined(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, WriteJSON(&buf, nil, []TallyRow{
		{Rung: RungRefs, Rule: "a", Examined: 5, Baselined: 4},
		{Rung: RungRefs, Rule: "b", Examined: 5},
	}))
	assert.Contains(t, buf.String(), `"baselined": 4`)
	assert.Equal(t, 1, strings.Count(buf.String(), `"baselined"`), "zero is left out")
}

func TestTallyInRungOrder(t *testing.T) {
	rows := []TallyRow{
		{Rung: RungOwes, Rule: "a", Examined: 1},
		{Rung: "zzz", Rule: "a"},
		{Rung: RungSchema, Rule: "b", Examined: 2},
		{Rung: RungSchema, Rule: "a", Examined: 3},
		{Rung: RungEvidence, Rule: "a"},
	}
	var buf bytes.Buffer
	WriteText(&buf, nil, rows)
	want := "schema a: examined 3, findings 0\n" +
		"schema b: examined 2, findings 0\n" +
		"owes a: examined 1, findings 0\n" +
		"evidence a: examined 0, findings 0\n" +
		"zzz a: examined 0, findings 0\n"
	assert.Equal(t, want, buf.String())
	assert.Equal(t, RungOwes, rows[0].Rung, "caller's slice is untouched")
}

func TestWriteJSONShape(t *testing.T) {
	ds := []Diagnostic{
		{Rule: "e", Severity: Error, File: "a.md", Message: "<m>"},
		{Rule: "w", Severity: Warn, File: "a.md", Line: 2},
		{Rule: "i", Severity: Info, File: "a.md", Line: 3,
			Fix: &Fix{Description: "d", Replace: &Replacement{File: "a.md", Path: "p", Value: "v"}}},
		{Rule: "o", Severity: Off, File: "a.md"},
	}
	var buf bytes.Buffer
	require.NoError(t, WriteJSON(&buf, ds, []TallyRow{{Rung: RungRefs, Rule: "r", Examined: 4, Findings: 1, Skipped: "why"}}))
	assert.Contains(t, buf.String(), "<m>", "HTML is not escaped")

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	assert.ElementsMatch(t, []string{"version", "errors", "warnings", "infos", "tally"}, keys)
	assert.EqualValues(t, 1, got["version"])
	assert.Len(t, got["errors"], 1)
	assert.Len(t, got["warnings"], 1)
	infos := got["infos"].([]any)
	require.Len(t, infos, 1)
	assert.Equal(t, "i", infos[0].(map[string]any)["rule"])
	assert.Contains(t, buf.String(), `"replace"`)
	tally := got["tally"].([]any)[0].(map[string]any)
	assert.Equal(t, map[string]any{"rung": "refs", "rule": "r", "examined": float64(4), "findings": float64(1), "skipped": "why"}, tally)
}

func TestWriteJSONEmptyListsAreArrays(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, WriteJSON(&buf, nil, nil))
	assert.JSONEq(t, `{"version":1,"errors":[],"warnings":[],"infos":[],"tally":[]}`, buf.String())
	assert.Contains(t, buf.String(), "\n  \"version\"")
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("boom") }

func TestWriteJSONWriteError(t *testing.T) {
	assert.Error(t, WriteJSON(failWriter{}, nil, nil))
}

func TestGitHubAnnotation(t *testing.T) {
	ds := []Diagnostic{
		{Rule: "ruling-cell-blank", Severity: Error, File: "docs/design/rulings/x.md", Line: 3, Message: "cell is blank"},
		{Rule: "w", Severity: Warn, File: "a,b:c.md", Message: "50%\nnext"},
		{Rule: "i", Severity: Info, File: "a.md", Line: 1, Message: "note"},
		{Rule: "o", Severity: Off, File: "a.md", Message: "silent"},
	}
	var buf bytes.Buffer
	WriteGitHub(&buf, ds, nil)
	out := buf.String()
	assert.Contains(t, out, "::error file=docs/design/rulings/x.md,line=3,title=ruling-cell-blank::cell is blank\n")
	assert.Contains(t, out, "::warning file=a%2Cb%3Ac.md,title=w::50%25%0Anext\n")
	assert.Contains(t, out, "::notice file=a.md,line=1,title=i::note\n")
	assert.NotContains(t, out, "silent")
}

func TestGitHubTallyTable(t *testing.T) {
	var buf bytes.Buffer
	WriteGitHub(&buf, nil, []TallyRow{
		{Rung: RungRefs, Rule: "b|c", Examined: 2, Findings: 1},
		{Rung: RungSchema, Rule: "a", Skipped: "no --base"},
	})
	want := "| Rung | Rule | Examined | Findings | Skipped |\n" +
		"| --- | --- | ---: | ---: | --- |\n" +
		"| schema | a | 0 | 0 | no --base |\n" +
		"| refs | b\\|c | 2 | 1 |  |\n"
	assert.Equal(t, want, buf.String())
}

// A rule that ran in an unusual way says how, in each format.
func TestTallyNote(t *testing.T) {
	rows := []TallyRow{
		{Rung: RungAssertions, Rule: "assertion-unresolved", Examined: 3, Note: "shape only"},
		{Rung: RungAssertions, Rule: "test-globs-empty"},
	}
	var text bytes.Buffer
	WriteText(&text, nil, rows)
	assert.Contains(t, text.String(), "assertions assertion-unresolved: examined 3, findings 0 (note: shape only)\n")
	assert.Contains(t, text.String(), "assertions test-globs-empty: examined 0, findings 0\n")

	var js bytes.Buffer
	require.NoError(t, WriteJSON(&js, nil, rows))
	assert.Equal(t, 1, strings.Count(js.String(), `"note": "shape only"`), "an empty note is left out")
	assert.Equal(t, 1, strings.Count(js.String(), `"note"`))

	var gh bytes.Buffer
	WriteGitHub(&gh, nil, rows)
	assert.Contains(t, gh.String(), "| assertions | assertion-unresolved | 3 | 0 | note: shape only |\n")
	assert.Contains(t, gh.String(), "| assertions | test-globs-empty | 0 | 0 |  |\n")
}
