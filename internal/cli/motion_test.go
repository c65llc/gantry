// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/motion"
	"github.com/c65llc/gantry/internal/motiongate"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

//nolint:gosec // G101: design tokens, not credentials
const motionTokens = `{"version": 1, "tokens": {
  "sheet-enter": {"type": "transition", "value": {"duration": {"value": 300, "unit": "ms"}, "delay": {"value": 0, "unit": "ms"}, "timingFunction": [0.2, 0, 0, 1]}}}}`

// motionFS is evidenceFS with an Airframe contract holding sheet-enter, a
// ruling x, and pass 001 holding a trace: one animation within its token,
// and one 100 ms slow.
func motionFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys := evidenceFS(t)
	fsys["airframe.yaml"] = []byte("platforms:\n  json: {emit: json}\n")
	fsys["design-system/generated/json/tokens.json"] = []byte(motionTokens)
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, newRuling(fsys, "x", "X", &out, &errb), errb.String())
	trace := `{"version": 1, "animations": [
	  {"target": "#a", "token": "sheet-enter", "duration": 300, "delay": 0, "easing": "cubic-bezier(0.2, 0, 0, 1)"},
	  {"target": "#b", "token": "sheet-enter", "duration": 400, "delay": 0, "easing": "cubic-bezier(0.2, 0, 0, 1)"}]}`
	code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"sheet.trace.json", []byte(trace)}}, nil, addOpts{
		platform: "web", appearance: "light", pass: "001", label: "001-web-sheet-trace", kind: "trace",
	})
	require.Equal(t, ExitOK, code, errs)
	return fsys
}

func runMotionOn(t *testing.T, fsys project.WriteFS, o motionOpts) (int, gate.Report, string) {
	t.Helper()
	var out, errb bytes.Buffer
	o.Gate = cmpOr(o.Gate, "motion")
	code := checkMotion(fsys, o, &out, &errb)
	var rep gate.Report
	if out.Len() > 0 {
		require.NoError(t, json.Unmarshal(out.Bytes(), &rep), out.String())
	}
	return code, rep, errb.String()
}

func TestMotionReportsTheSlowAnimation(t *testing.T) {
	code, rep, errs := runMotionOn(t, motionFS(t), motionOpts{})
	assert.Equal(t, ExitFindings, code, errs)
	assert.Equal(t, "motion", rep.Gate)
	require.Len(t, rep.Findings, 1)
	assert.Equal(t, motiongate.CheckDuration, rep.Findings[0].Rule)
	assert.Contains(t, rep.Findings[0].Message, "animation 1 (#b), held to token sheet-enter, drifts: duration 400ms against 300ms")
	assert.Equal(t, 2, rep.Scanned.Items)
}

func TestMotionPassesOnceTheDriftIsAccepted(t *testing.T) {
	fsys := motionFS(t)
	var out, errb bytes.Buffer
	code := amendRuling(fsys, "x", acceptedDrift(t), &out, &errb)
	require.Equal(t, ExitOK, code, errb.String())
	code, rep, errs := runMotionOn(t, fsys, motionOpts{Options: motiongate.Options{Pass: "001"}})
	assert.Equal(t, ExitOK, code, errs)
	require.Len(t, rep.Exemptions, 1)
	assert.Equal(t, "the sheet settles slowly on purpose", rep.Exemptions[0].Reason)
}

func TestMotionReadsTheContractGivenWithTokens(t *testing.T) {
	fsys := motionFS(t)
	delete(fsys, "airframe.yaml")
	fsys["other/tokens.json"] = []byte(strings.Replace(motionTokens, `"value": 300`, `"value": 400`, 1))
	code, rep, errs := runMotionOn(t, fsys, motionOpts{tokens: "other/tokens.json"})
	assert.Equal(t, ExitFindings, code, errs)
	require.Len(t, rep.Findings, 1)
	assert.Contains(t, rep.Findings[0].Message, "animation 0 (#a)", "#b now plays the token; #a is fast")
}

func TestMotionReportsAnAirframeProjectWhoseContractCannotBeRead(t *testing.T) {
	fsys := motionFS(t)
	fsys["gantry.yaml"] = []byte(strings.Replace(evidenceConfig, "version: 1\n", "version: 1\nairframe: [., web]\n", 1))
	fsys["web/airframe.yaml"] = []byte("platforms:\n  json: {emit: json}\n")
	code, rep, errs := runMotionOn(t, fsys, motionOpts{})
	assert.Equal(t, ExitFindings, code, errs)
	var contract []string
	for _, f := range rep.Findings {
		if f.Rule == motiongate.RuleContract {
			contract = append(contract, f.Message)
		}
	}
	require.Len(t, contract, 1, "the root's contract loads, web's is missing: %v", rep.Findings)
	assert.Contains(t, contract[0], "web/design-system/generated/json/tokens.json")
}

func TestMotionRefusesWhatItCannotRun(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(project.MemFS)
		o    motionOpts
		msg  string
	}{
		"unknown pass":      {nil, motionOpts{Options: motiongate.Options{Pass: "009"}}, "no pass 009"},
		"no contract":       {func(m project.MemFS) { delete(m, "design-system/generated/json/tokens.json") }, motionOpts{}, "no token contract to hold traces to (there is no token contract at design-system/generated/json/tokens.json; run airframe build); run airframe build, or pass --tokens <tokens.json>"},
		"no airframe":       {func(m project.MemFS) { delete(m, "airframe.yaml") }, motionOpts{}, "no token contract to hold traces to (cannot read airframe.yaml"},
		"bad contract":      {func(m project.MemFS) { m["design-system/generated/json/tokens.json"] = []byte("{}") }, motionOpts{}, "version 0, and Gantry reads version 1"},
		"tokens outside":    {nil, motionOpts{tokens: "../t.json"}, "--tokens ../t.json must be a file inside the project"}, //nolint:gosec // G101: a file name, not a credential
		"tokens missing":    {nil, motionOpts{tokens: "t.json"}, "there is no token contract at t.json"},
		"defects, no class": {nil, motionOpts{defectOpts: defectOpts{fileDefects: true, class: "visual", severity: "polish", rulings: []string{"x"}}}, "gantry.yaml defines no defect classes"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := motionFS(t)
			if tc.edit != nil {
				tc.edit(fsys)
			}
			code, _, errs := runMotionOn(t, fsys, tc.o)
			assert.Equal(t, ExitUsage, code)
			assert.Contains(t, errs, tc.msg)
		})
	}
	fsys := evidenceFS(t)
	for name := range fsys {
		if strings.Contains(name, "passes/") {
			delete(fsys, name)
		}
	}
	code, _, errs := runMotionOn(t, fsys, motionOpts{})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "the project has no passes")
	code, _, _ = runMotionOn(t, project.MemFS{}, motionOpts{})
	assert.NotEqual(t, ExitOK, code)
}

func TestMotionFilesADefectPerToken(t *testing.T) {
	fsys := motionFS(t)
	defectClasses(fsys)
	o := motionOpts{defectOpts: defectOpts{fileDefects: true, class: "visual", severity: "polish", rulings: []string{"x"}}}
	code, rep, errs := runMotionOn(t, fsys, o)
	assert.Equal(t, ExitFindings, code, errs)
	require.Len(t, rep.Findings, 1)
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	require.Len(t, p.Defects, 1)
	d := p.Defects["D-0001"]
	assert.Equal(t, "@token:sheet-enter plays off its token in pass 001 (1 animation over tolerance)", d.Title)
	assert.Equal(t, []string{"001-web-sheet-trace"}, d.Frames)
	assert.Equal(t, []string{"web"}, d.Platforms)

	_, _, errs = runMotionOn(t, fsys, o)
	assert.Contains(t, errs, "sheet-enter already has open defect D-0001; not filed again")

	// Two slow animations, a fresh project: the title counts both.
	fsys = motionFS(t)
	defectClasses(fsys)
	tr := `{"version": 1, "animations": [{"target": "#c", "token": "sheet-enter", "duration": 500, "delay": 0, "easing": "ease-out"}]}`
	code, _, errs = add(fsys, atHead(sha1, false), []addInput{{"b.json", []byte(tr)}}, nil, addOpts{platform: "web", appearance: "light", pass: "001", label: "b", kind: "trace"})
	require.Equal(t, ExitOK, code, errs)
	_, _, errs = runMotionOn(t, fsys, o)
	assert.Contains(t, errs, "wrote docs/design/defects/D-0001.md")
	p, _, _ = project.Load(fsys)
	assert.Equal(t, "@token:sheet-enter plays off its token in pass 001 (2 animations over tolerance)", p.Defects["D-0001"].Title)
	assert.Equal(t, []string{"001-web-sheet-trace", "b"}, p.Defects["D-0001"].Frames)
}

func TestMotionCommand(t *testing.T) {
	dir := t.TempDir()
	for name, data := range motionFS(t) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, data, 0o600))
	}
	code, out, errs := run("--dir", dir, "motion", "--pass", "001")
	assert.Equal(t, ExitFindings, code, errs)
	assert.Contains(t, out, `"gate": "motion"`)
	code, _, errs = run("--dir", dir, "motion", "--file-defects")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "--file-defects needs --class and --severity")
	code, _, _ = run("--dir", dir, "motion", "extra")
	assert.Equal(t, ExitUsage, code)
	code, _, _ = run("--dir", t.TempDir(), "motion")
	assert.NotEqual(t, ExitOK, code)
}

func acceptedDrift(t *testing.T) records.Amendment {
	t.Helper()
	acc, why := acceptsToken("sheet-enter", "100", "", "")
	require.Empty(t, why)
	return records.Amendment{Date: "2026-12-17", Summary: "the sheet settles slowly on purpose", Replaces: records.Replaces{None: true}, Accepts: acc}
}

func TestAcceptsTokenReadsTheDriftFlags(t *testing.T) {
	acc, why := acceptsToken("fade", "40", "8", "0.05")
	require.Empty(t, why)
	assert.Equal(t, "fade", acc.Token)
	assert.InDelta(t, 40, *acc.Duration, 0)
	assert.InDelta(t, 8, *acc.Delay, 0)
	assert.InDelta(t, 0.05, *acc.Curve, 0)
	for _, tc := range []struct{ token, dur, del, curve, want string }{
		{"", "40", "", "", "--duration, --delay and --curve go with --accepts-token"},
		{"fade", "", "", "", "--accepts-token needs the drift it accepts: --duration, --delay or --curve"},
		{"fade", "-1", "", "", "--duration must be a number of at least 0, not -1"},
		{"fade", "", "x", "", "--delay must be a number of at least 0, not x"},
		{"fade", "", "", "NaN", "--curve must be a number of at least 0, not NaN"},
	} {
		_, why := acceptsToken(tc.token, tc.dur, tc.del, tc.curve)
		assert.Equal(t, tc.want, why)
	}
}

func TestAmendAcceptsToken(t *testing.T) {
	dir := t.TempDir()
	for name, data := range motionFS(t) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, data, 0o600))
	}
	base := []string{"--dir", dir, "amend", "x", "--summary", "slow on purpose", "--replaces", "none"}
	code, _, errs := run(append(base, "--accepts-token", "@token:sheet-enter", "--accepts", "home", "--score", "0.2", "--duration", "100")...)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "not both")
	code, _, errs = run(append(base, "--curve", "0.1")...)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "go with --accepts-token")
	code, _, errs = run(append(base, "--accepts-token", "@token:sheet-enter", "--duration", "100", "--curve", "0.05")...)
	require.Equal(t, ExitOK, code, errs)
	got, err := os.ReadFile(filepath.Join(dir, "docs", "design", "rulings", "x.md")) //nolint:gosec // G304: a test reads its own temp directory
	require.NoError(t, err)
	assert.Contains(t, string(got), "accepts: {token: sheet-enter, duration: 100, curve: 0.05}")
	code, _, errs = run("--dir", dir, "motion")
	assert.Equal(t, ExitOK, code, errs)
}

func TestMotionHelperPrintsTheModuleAndItsTypes(t *testing.T) {
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, Run([]string{"motion-helper"}, nil, &out, &errb), errb.String())
	assert.Equal(t, motion.Helper, out.String())
	out.Reset()
	require.Equal(t, ExitOK, Run([]string{"motion-helper", "--types"}, nil, &out, &errb), errb.String())
	assert.Equal(t, motion.HelperTypes, out.String())
	assert.Equal(t, ExitUsage, Run([]string{"motion-helper", "extra"}, nil, &out, &errb))
}
