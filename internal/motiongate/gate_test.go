// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motiongate

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/motion"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const content = "docs/design"

func contract() motion.Contract {
	reduced := motion.Transition{Curve: [4]float64{0.2, 0, 0, 1}}
	return motion.Contract{File: "tokens.json", Tokens: map[string]motion.Token{
		"sheet-enter": {Name: "sheet-enter", Base: motion.Transition{Duration: 300, Delay: 0, Curve: [4]float64{0.2, 0, 0, 1}}, Reduced: &reduced},
		"fade":        {Name: "fade", Base: motion.Transition{Duration: 120, Delay: 0, Curve: [4]float64{0, 0, 1, 1}}},
	}}
}

// trace is a trace frame in pass 001, its blob held under the n-th sha.
func trace(n int) records.Frame {
	return records.Frame{ID: fmt.Sprintf("t%d", n), SHA256: strings.Repeat(string("abcdefgh"[n]), 64), MIME: motion.TraceMIME, Kind: evidence.KindTrace, Platform: "web", Pass: "001"}
}

func traceProject(blobs []string, rulings ...*records.Ruling) *project.Project {
	fsys := project.MemFS{}
	var frames []records.Frame
	for i, b := range blobs {
		f := trace(i)
		frames = append(frames, f)
		fsys[evidence.BlobPath(content, f)] = []byte(b)
	}
	// A screenshot in the pass and a trace in another are not read.
	frames = append(frames, records.Frame{ID: "shot", SHA256: strings.Repeat("f", 64), MIME: "image/png", Pass: "001"},
		records.Frame{ID: "other", SHA256: strings.Repeat("e", 64), Kind: evidence.KindTrace, Pass: "002"})
	p := &project.Project{FS: fsys, Config: &config.Config{Content: content}, Rulings: map[string]*records.Ruling{},
		Manifest: &records.Manifest{Frames: frames, File: content + "/evidence/manifest.yaml"}}
	for _, r := range rulings {
		p.Rulings[r.ID] = r
	}
	return p
}

func anim(fields string) string {
	return `{"version": 1, "animations": [` + fields + `]}`
}

func run(p *project.Project) Result { return Run(p, contract(), Options{Gate: "motion", Pass: "001"}) }

func messages(r Result) []string {
	var out []string
	for _, f := range r.Report.Findings {
		out = append(out, f.Rule+": "+f.Message)
	}
	return out
}

func TestRunShouldPassAnimationsWithinTolerance(t *testing.T) {
	r := run(traceProject([]string{anim(
		`{"target": "#sheet", "token": "sheet-enter", "duration": 310, "delay": 16, "easing": "cubic-bezier(0.21, 0, 0, 1)"},
		 {"target": "#fade", "duration": 125, "delay": 0, "easing": "linear"}`)}))
	assert.Empty(t, r.Report.Findings)
	require.Len(t, r.Observations, 2)
	assert.Equal(t, Within, r.Observations[0].Verdict)
	assert.Equal(t, ByName, r.Observations[0].Match)
	assert.Equal(t, "fade", r.Observations[1].Token)
	assert.Equal(t, ByNearest, r.Observations[1].Match)
	assert.Equal(t, []gate.Check{{ID: CheckDuration, Scanned: 2}, {ID: CheckDelay, Scanned: 2}, {ID: CheckCurve, Scanned: 2}}, r.Report.Checks)
	assert.Equal(t, 2, r.Report.Scanned.Items)
	assert.Equal(t, 2, r.Report.Scanned.Files, "the contract and one trace")
	assert.True(t, r.Report.Selftest.OK)
}

func TestRunShouldReportDriftOverTolerance(t *testing.T) {
	r := run(traceProject([]string{anim(
		`{"target": "#sheet", "token": "sheet-enter", "duration": 300, "delay": 0, "easing": "ease"},
		 {"target": "#slow", "token": "fade", "duration": 400, "delay": 30, "easing": "steps(3)"}`)}))
	assert.Equal(t, []string{
		`curve: trace t0 animation 0 (#sheet), held to token sheet-enter, drifts: duration 300ms against 300ms; delay 0ms against 0ms; easing ease against cubic-bezier(0.2, 0, 0, 1), 0.250 apart, over the tolerance (16ms, 0.02 on the curve); fix the animation, or accept the drift with gantry amend <ruling> --summary "<why>" --replaces none --accepts-token sheet-enter --curve 0.25`,
		`duration: trace t0 animation 1 (#slow), held to token fade, drifts: duration 400ms against 120ms; delay 30ms against 0ms; easing steps(3) not compared, over the tolerance (16ms, 0.02 on the curve); fix the animation, or accept the drift with gantry amend <ruling> --summary "<why>" --replaces none --accepts-token fade --duration 280 --delay 30`,
	}, messages(r))
	assert.Equal(t, 2, r.Report.Checks[2].Scanned, "the curve check examines every easing, steps() among them")
}

func TestRunShouldHoldReducedTracesToTheReducedValue(t *testing.T) {
	r := run(traceProject([]string{`{"version": 1, "reducedMotion": true, "animations": [
		{"target": "#sheet", "token": "sheet-enter", "duration": 300, "delay": 0, "easing": "cubic-bezier(0.2, 0, 0, 1)"},
		{"target": "#fade", "token": "fade", "duration": 120, "delay": 0, "easing": "linear"}]}`}))
	got := messages(r)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "held to token sheet-enter (reduced motion), drifts: duration 300ms against 0ms")
	assert.Equal(t, Within, r.Observations[1].Verdict, "a token with no reduced value is held to its base")
}

func amended(date string, acc *records.Accepts) *records.Ruling {
	return &records.Ruling{ID: "sheet", Status: "ruled", File: content + "/rulings/sheet.md",
		Amendments: []records.Amendment{{Date: date, Summary: "the sheet eases out on purpose", Accepts: acc}}}
}

func f64(v float64) *float64 { return &v }

func TestRunShouldExemptDriftAnAmendmentAccepts(t *testing.T) {
	slow := anim(`{"target": "#sheet", "token": "sheet-enter", "duration": 340, "delay": 0, "easing": "ease"}`)
	r := run(traceProject([]string{slow}, amended("2026-12-01", &records.Accepts{Token: "sheet-enter", Duration: f64(40), Curve: f64(0.3)})))
	assert.Empty(t, r.Report.Findings)
	assert.Equal(t, Accepted, r.Observations[0].Verdict)
	assert.Equal(t, []gate.Exemption{{File: content + "/rulings/sheet.md", Marker: "accepts sheet-enter drift (2026-12-01)", Reason: "the sheet eases out on purpose"}}, r.Report.Exemptions)

	// The latest amendment wins, and it accepts less.
	ru := amended("2026-12-01", &records.Accepts{Token: "sheet-enter", Duration: f64(40), Curve: f64(0.3)})
	ru.Amendments = append(ru.Amendments, records.Amendment{Date: "2026-12-05", Summary: "tightened", Accepts: &records.Accepts{Token: "sheet-enter", Duration: f64(20)}},
		records.Amendment{Date: "2026-11-01", Summary: "older", Accepts: &records.Accepts{Token: "sheet-enter", Duration: f64(90), Curve: f64(1)}},
		records.Amendment{Date: "2026-11-01", Summary: "a screen", Accepts: &records.Accepts{Screen: "cart", Score: 0.3}})
	r = run(traceProject([]string{slow}, ru))
	got := messages(r)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "curve: trace t0 animation 0 (#sheet)")
	assert.Contains(t, got[0], "more than the amendment of 2026-12-05 to sheet accepts (duration 20ms, delay 16ms, curve 0.020)")
}

func TestRunShouldReportWhatItCannotCheck(t *testing.T) {
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 12\n"
	r := run(traceProject([]string{
		anim(`{"target": "#x", "token": "ghost", "duration": 1, "delay": 0, "easing": "linear"}`),
		pointer,
		`{"version": 1}`,
	}, amended("2026-12-01", &records.Accepts{Token: "gone", Duration: f64(5)})))
	assert.Equal(t, []string{
		"accepts: the amendment of 2026-12-01 accepts motion drift on gone, which is not a transition token in tokens.json",
		"token: trace t0 animation 0 (#x) names token ghost, which is not a transition token in tokens.json",
		"traces: trace t1 is not pulled; run gantry evidence pull --pass 001",
		"traces: trace t2 is not a valid trace: animations is missing (a list, empty when nothing animated)",
	}, messages(r))

	p := traceProject([]string{anim(`{"target": "#x", "duration": 1, "delay": 0, "easing": "linear"}`)})
	delete(p.FS.(project.MemFS), evidence.BlobPath(content, trace(0)))
	assert.Contains(t, messages(run(p))[0], "traces: trace t0 cannot be read")

	r = Run(traceProject([]string{anim(`{"target": "#x", "duration": 1, "delay": 0, "easing": "linear"}`)}), motion.Contract{File: "empty.json"}, Options{Gate: "motion", Pass: "001"})
	assert.Equal(t, []string{"token: trace t0 animation 0 (#x) names no token, and empty.json has no transition tokens to hold it to"}, messages(r))

	r = Run(traceProject(nil), contract(), Options{Gate: "motion", Pass: "009"})
	assert.Equal(t, []string{"traces: pass 009 has no traces; record one with gantry evidence add <file> --kind trace --pass 009"}, messages(r))
}

func TestRunShouldMatchUnnamedAnimationsAmongTheRulingsMotionTokens(t *testing.T) {
	ru := &records.Ruling{ID: "sheet", Status: "ruled", Motion: []string{"sheet-enter", "not-a-token"}}
	old := &records.Ruling{ID: "old", Status: "retired", Motion: []string{"fade"}}
	r := run(traceProject([]string{anim(`{"target": "#x", "duration": 120, "delay": 0, "easing": "linear"}`)}, ru, old))
	require.Len(t, r.Observations, 1)
	assert.Equal(t, "sheet-enter", r.Observations[0].Token, "fade is nearer, but no live ruling lists it")
	assert.Equal(t, Over, r.Observations[0].Verdict)
	assert.Contains(t, messages(r)[0], "held to the nearest token, sheet-enter")
}

func TestOverShouldListTheWorstDimensionFirst(t *testing.T) {
	assert.Equal(t, []string{CheckDelay, CheckDuration, CheckCurve}, over(Drift{Duration: 32, Delay: 64, Curve: 0.03, Curved: true}, 16, 16, 0.02))
	assert.Equal(t, []string{CheckDuration, CheckDelay}, over(Drift{Duration: 32, Delay: 32}, 16, 16, 0.02), "a tie keeps the order")
}

// judge runs r's report through the gate protocol, as gantry lint does for
// a declared motion gate, and returns the rules of what it reports.
func judge(t *testing.T, r Result) []string {
	t.Helper()
	data, err := json.Marshal(r.Report)
	require.NoError(t, err)
	exit := 0
	if len(r.Report.Findings) > 0 {
		exit = 1
	}
	ds, _ := gate.Judge("motion", config.Gate{Checks: []string{CheckDuration, CheckDelay, CheckCurve}}, data, exit, nil)
	var rules []string
	for _, d := range ds {
		rules = append(rules, d.Rule+": "+d.Message)
	}
	return rules
}

func TestJudgeShouldPassAPassOfStepsAndLinearEasings(t *testing.T) {
	r := run(traceProject([]string{anim(
		`{"target": "#a", "token": "fade", "duration": 120, "delay": 0, "easing": "steps(4, end)"},
		 {"target": "#b", "token": "fade", "duration": 120, "delay": 0, "easing": "linear(0, 0.5 40%, 1)"}`)}))
	assert.Empty(t, messages(r))
	assert.Empty(t, judge(t, r), "a curve that cannot be compared is still examined, so the curve check is no empty scan")
}

func TestJudgeShouldPassAReducedTraceThatAnimatesNothing(t *testing.T) {
	r := run(traceProject([]string{`{"version": 1, "reducedMotion": true, "animations": []}`}))
	assert.Empty(t, messages(r))
	assert.Equal(t, 1, r.Report.Scanned.Items)
	assert.Empty(t, judge(t, r), "nothing moving is what reduced motion asks for")
	still := run(traceProject([]string{`{"version": 1, "animations": []}`}))
	assert.NotEmpty(t, judge(t, still), "a trace that saw nothing move, with motion on, is an empty scan")
}

func TestRunShouldReportAContractThatCouldNotBeRead(t *testing.T) {
	c := contract()
	c.Problems = []string{"there is no token contract at web/design-system/generated/json/tokens.json; run airframe build"}
	r := Run(traceProject([]string{anim(`{"target": "#a", "token": "fade", "duration": 120, "delay": 0, "easing": "linear"}`)}), c, Options{Gate: "motion", Pass: "001"})
	assert.Equal(t, []string{
		"contract: there is no token contract at web/design-system/generated/json/tokens.json; run airframe build, so animations meant for that project were held to another's tokens; fix it, or pass --tokens",
	}, messages(r))
}
