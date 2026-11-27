// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package gate

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
)

var cfg = config.Gate{Run: "x", Checks: []string{"pattern-has-row", "class-has-row"}}

const clean = `{"gate":"chrome",
 "checks":[{"id":"pattern-has-row","scanned":36},{"id":"class-has-row","scanned":176}],
 "selftest":{"flagged":6,"ignored":4,"ok":true},
 "scanned":{"files":212,"items":36},
 "findings":[],"exemptions":[{"file":"a.css","line":4,"marker":"audited","reason":"ok"}]}`

func rules(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Rule)
	}
	return out
}

func TestJudgeClean(t *testing.T) {
	ds, row := Judge("chrome", cfg, []byte(clean), 0, nil)
	assert.Empty(t, ds)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungGates, Rule: "chrome", Examined: 36}, row)
}

func TestJudgeEmptyScan(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":0},{"id":"class-has-row","scanned":3}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"files":1,"items":0}}`
	ds, row := Judge("chrome", cfg, []byte(out), 0, nil)
	assert.Equal(t, []string{"gate-empty-scan", "gate-empty-scan"}, rules(ds))
	assert.Contains(t, ds[1].Message, "pattern-has-row")
	assert.Equal(t, 2, row.Findings)
	assert.Equal(t, "gantry.yaml", ds[0].File)
	assert.Equal(t, "gates.chrome", ds[0].Path)
	assert.Equal(t, diag.Error, ds[0].Severity)
	assert.Equal(t, diag.DocsURL("gate-empty-scan"), ds[0].Docs)
}

func TestJudgeNoSelftest(t *testing.T) {
	for _, st := range []string{``, `"selftest":{"ok":false},`} {
		out := `{"gate":"chrome",` + st + `"checks":[{"id":"pattern-has-row","scanned":1},{"id":"class-has-row","scanned":1}],"scanned":{"items":1}}`
		ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
		assert.Equal(t, []string{"gate-selftest-missing"}, rules(ds), st)
	}
}

func TestJudgeUndeclaredCheck(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":1},{"id":"surprise","scanned":1}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"items":1}}`
	ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
	require.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Contains(t, ds[0].Message, "missing class-has-row")
	assert.Contains(t, ds[0].Message, "undeclared surprise")
}

func TestJudgeExemptionWithoutReason(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":1},{"id":"class-has-row","scanned":1}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"items":1},
 "exemptions":[{"file":"a.css","line":7,"marker":"audited","reason":" "}]}`
	ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
	require.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Equal(t, "a.css", ds[0].File)
	assert.Equal(t, 7, ds[0].Line)
	assert.Contains(t, ds[0].Message, "audited")
}

func TestJudgeEmptyOutputIsFailure(t *testing.T) {
	ds, row := Judge("chrome", cfg, []byte(""), 0, nil)
	assert.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Equal(t, 1, row.Findings)
	assert.Zero(t, row.Examined)
}

func TestJudgeNotJSONAndWrongGate(t *testing.T) {
	ds, _ := Judge("chrome", cfg, []byte("oops"), 1, nil)
	assert.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Contains(t, ds[0].Message, "JSON")

	ds, _ = Judge("chrome", cfg, []byte(`{"gate":"other"}`), 0, nil)
	assert.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Contains(t, ds[0].Message, `"other"`)
}

func TestJudgeRunErrors(t *testing.T) {
	ds, row := Judge("chrome", config.Gate{Timeout: 3 * time.Second}, nil, -1, hostexec.ErrTimeout)
	require.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Contains(t, ds[0].Message, "3s")
	assert.Equal(t, 1, row.Findings)

	ds, _ = Judge("chrome", cfg, nil, 0, errors.New("no sh"))
	assert.Contains(t, ds[0].Message, "no sh")
}

func TestJudgeNonZeroExitWithoutFindings(t *testing.T) {
	ds, _ := Judge("chrome", cfg, []byte(clean), 3, nil)
	require.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Contains(t, ds[0].Message, "exited 3")
}

func TestJudgeFindings(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":1},{"id":"class-has-row","scanned":1}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"items":2},
 "findings":[{"file":"a.css","line":12,"message":"no row","rule":"chrome-no-row"},{"message":"bare"}]}`
	ds, row := Judge("chrome", cfg, []byte(out), 1, nil)
	require.Len(t, ds, 2)
	assert.Equal(t, "gate-failed", ds[0].Rule)
	assert.Equal(t, "a.css", ds[0].File)
	assert.Equal(t, 12, ds[0].Line)
	assert.Equal(t, "chrome-no-row: no row", ds[0].Message)
	assert.Equal(t, "gantry.yaml", ds[1].File)
	assert.Equal(t, "bare", ds[1].Message)
	assert.Equal(t, diag.TallyRow{Rung: diag.RungGates, Rule: "chrome", Examined: 2, Findings: 2}, row)
}

func TestJudgeNegativeCountsAreEmptyScans(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":-1},{"id":"class-has-row","scanned":3}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"files":1,"items":-4}}`
	ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
	assert.Equal(t, []string{"gate-empty-scan", "gate-empty-scan"}, rules(ds))
}

func TestJudgeExemptionWithoutAFile(t *testing.T) {
	out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":1},{"id":"class-has-row","scanned":1}],
 "selftest":{"flagged":1,"ok":true},"scanned":{"items":1},
 "exemptions":[{"marker":"audited","reason":""}]}`
	ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
	require.Equal(t, []string{"gate-failed"}, rules(ds))
	assert.Equal(t, "gantry.yaml", ds[0].File)
	assert.Equal(t, "gates.chrome", ds[0].Path)
}

func TestJudgeSelftestThatFlagsNothing(t *testing.T) {
	for _, flagged := range []string{`"flagged":0,`, ``, `"flagged":-2,`} {
		out := `{"gate":"chrome","checks":[{"id":"pattern-has-row","scanned":1},{"id":"class-has-row","scanned":1}],
 "selftest":{` + flagged + `"ok":true},"scanned":{"items":1}}`
		ds, _ := Judge("chrome", cfg, []byte(out), 0, nil)
		require.Equal(t, []string{"gate-selftest-missing"}, rules(ds), flagged)
		assert.Contains(t, ds[0].Message, "flagged nothing", flagged)
	}
}
