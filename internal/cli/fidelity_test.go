// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/fidelity"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// screenPNG is a phone screen with a header and a card; drifted moves the
// card and recolours it.
func screenPNG(t *testing.T, drifted bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 240))
	paint := func(r image.Rectangle, c color.NRGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	paint(img.Bounds(), color.NRGBA{250, 250, 250, 255})
	paint(image.Rect(0, 0, 120, 30), color.NRGBA{20, 40, 120, 255})
	card, c := image.Rect(8, 40, 112, 120), color.NRGBA{255, 255, 255, 255}
	if drifted {
		card, c = image.Rect(8, 140, 112, 230), color.NRGBA{200, 60, 40, 255}
	}
	paint(card, c)
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

const fidelityScreens = `screens:
  home:
    comp: comps/home.png
  trip.detail:
    area: trip
    comp: {phone: comps/detail.html}
  trip.draft:
    status: {ios: proposed}
    comp: comps/draft.png
  trip.map:
    comp: comps/map.png
`

// fidelityFS is a project with pass 001, a ruling x, four screens with
// comps and captures of home (matching) and trip.detail (drifted).
func fidelityFS(t *testing.T) project.MemFS {
	t.Helper()
	fsys := evidenceFS(t)
	fsys["starboard.yaml"] = []byte("version: 1\n")
	fsys["docs/flows/screens.yaml"] = []byte(fidelityScreens)
	fsys["comps/home.png"] = screenPNG(t, false)
	fsys["comps/detail.html"] = []byte("<html></html>")
	fsys["comps/detail.png"] = screenPNG(t, false)
	fsys["comps/map.png"] = screenPNG(t, false)
	var out, errb bytes.Buffer
	require.Equal(t, ExitOK, newRuling(fsys, "x", "X", &out, &errb), errb.String())
	for screen, drifted := range map[string]bool{"home": false, "trip.detail": true} {
		code, _, errs := add(fsys, atHead(sha1, false), []addInput{{"shot.png", screenPNG(t, drifted)}}, nil, addOpts{
			platform: "ios", appearance: "light", pass: "001", device: "phone", app: "tasks",
			label: fidelity.Label("001", "ios", screen, "phone"),
		})
		require.Equal(t, ExitOK, code, errs)
	}
	return fsys
}

func runFidelityOn(t *testing.T, fsys project.WriteFS, o fidelityOpts) (int, gate.Report, string) {
	t.Helper()
	var out, errb bytes.Buffer
	o.Gate = cmpOr(o.Gate, "fidelity")
	o.Threshold = cmpOr0(o.Threshold, fidelity.DefaultThreshold)
	o.Out = cmpOr(o.Out, DefaultFidelityOut)
	code := checkFidelity(fsys, atHead(sha1, false), o, &out, &errb)
	var rep gate.Report
	if out.Len() > 0 {
		require.NoError(t, json.Unmarshal(out.Bytes(), &rep), out.String())
	}
	return code, rep, errb.String()
}

func cmpOr0(v, or float64) float64 {
	if v == 0 {
		return or
	}
	return v
}

func messages(fs []gate.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.File+": "+f.Message)
	}
	return out
}

func TestFidelityFindsDriftAndMissingCaptures(t *testing.T) {
	fsys := fidelityFS(t)
	code, rep, errs := runFidelityOn(t, fsys, fidelityOpts{})
	require.Equal(t, ExitFindings, code, errs)
	assert.Equal(t, "fidelity", rep.Gate)
	assert.Equal(t, []gate.Check{{ID: "perceptual", Scanned: 2}, {ID: "structural", Scanned: 2}}, rep.Checks)
	assert.Equal(t, 2, rep.Scanned.Items)
	require.NotNil(t, rep.Selftest)
	assert.True(t, rep.Selftest.OK)
	msgs := messages(rep.Findings)
	require.Len(t, msgs, 2, msgs)
	assert.Contains(t, msgs[0], "comps/detail.png: trip.detail on ios phone (frame 001-ios-trip-detail-phone) drifts")
	assert.Contains(t, msgs[0], "compare them in .gantry/fidelity/001-ios-trip-detail-phone.png")
	assert.Contains(t, msgs[0], "--accepts trip.detail --score")
	assert.Equal(t, "docs/flows/screens.yaml: trip.map has a comp but pass 001 has no capture of it; run starboard capture --pass 001", msgs[1])
	assert.Contains(t, fsys, ".gantry/fidelity/001-ios-home-phone.png")
	assert.Contains(t, fsys, ".gantry/fidelity/001-ios-trip-detail-phone.png")
}

func TestFidelityAcceptsAmendedDrift(t *testing.T) {
	fsys := fidelityFS(t)
	delete(fsys, "comps/map.png")
	fsys["docs/flows/screens.yaml"] = bytes.Replace(fsys["docs/flows/screens.yaml"], []byte("  trip.map:\n    comp: comps/map.png\n"), nil, 1)
	var out, errb bytes.Buffer
	a := records.Amendment{Date: "2026-12-01", Summary: "The detail card moved below the fold on purpose.",
		Replaces: records.Replaces{None: true}, Accepts: &records.Accepts{Screen: "trip.detail", Score: 0.9}}
	require.Equal(t, ExitOK, amendRuling(fsys, "x", a, &out, &errb), errb.String())
	code, rep, errs := runFidelityOn(t, fsys, fidelityOpts{})
	require.Equal(t, ExitOK, code, errs+"\n"+fmtFindings(rep))
	require.Len(t, rep.Exemptions, 1)
	assert.Equal(t, "docs/design/rulings/x.md", rep.Exemptions[0].File)
	assert.Equal(t, "accepts trip.detail up to 0.900 (2026-12-01)", rep.Exemptions[0].Marker)
	assert.Equal(t, a.Summary, rep.Exemptions[0].Reason)

	// A later, stricter amendment wins, and the drift fails again.
	a.Date, a.Accepts.Score = "2026-12-02", 0.01
	require.Equal(t, ExitOK, amendRuling(fsys, "x", a, &out, &errb), errb.String())
	code, rep, _ = runFidelityOn(t, fsys, fidelityOpts{})
	assert.Equal(t, ExitFindings, code)
	require.Len(t, rep.Findings, 1)
	assert.Contains(t, rep.Findings[0].Message, "more than the 0.010 the amendment of 2026-12-02 to x accepts")
}

func fmtFindings(rep gate.Report) string {
	b, _ := json.Marshal(rep.Findings)
	return string(b)
}

func TestFidelityThresholdsAndRecording(t *testing.T) {
	fsys := fidelityFS(t)
	code, rep, errs := runFidelityOn(t, fsys, fidelityOpts{Options: fidelity.Options{Pass: "001", Areas: map[string]float64{"trip": 1}}, record: true})
	assert.Equal(t, ExitFindings, code, errs)
	require.Len(t, rep.Findings, 1, "only trip.map's missing capture is left")
	assert.Contains(t, errs, "recorded 001-ios-home-phone-fidelity")
	assert.Contains(t, errs, "recorded 001-ios-trip-detail-phone-fidelity")
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	var ids []string
	for _, f := range p.Manifest.Frames {
		ids = append(ids, f.ID)
	}
	assert.Contains(t, ids, "001-ios-trip-detail-phone-fidelity")

	// Recording again leaves the frames alone.
	_, _, errs = runFidelityOn(t, fsys, fidelityOpts{Options: fidelity.Options{Pass: "001"}, record: true})
	assert.Contains(t, errs, "001-ios-home-phone-fidelity is already recorded")
}

func TestFidelityPassErrors(t *testing.T) {
	fsys := fidelityFS(t)
	code, _, errs := runFidelityOn(t, fsys, fidelityOpts{Options: fidelity.Options{Pass: "009"}})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "no pass 009")
	assert.NotContains(t, errs, "folder")

	_, _, errs = runFidelityOn(t, fsys, fidelityOpts{Options: fidelity.Options{Pass: "001-first"}})
	assert.Contains(t, errs, "no pass 001-first; that is the folder of pass 001, so use 001")

	bare := project.MemFS{"gantry.yaml": []byte(evidenceConfig)}
	code, _, errs = runFidelityOn(t, bare, fidelityOpts{})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "the project has no passes")
}

func TestRunFidelityFlags(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"fidelity", "extra"}, "takes no arguments"},
		{[]string{"fidelity", "--threshold", "2"}, "--threshold must be a number from 0 to 1, not 2"},
		{[]string{"fidelity", "--area", "trip"}, "--area must be AREA=SCORE"},
		{[]string{"fidelity", "--area", "=0.2"}, "--area must be AREA=SCORE"},
		{[]string{"amend", "x", "--summary", "s", "--replaces", "none", "--accepts", "home"}, "--accepts and --score go together"},
		{[]string{"amend", "x", "--summary", "s", "--replaces", "none", "--accepts", "home", "--score", "x"}, "--score must be a number from 0 to 1, not x"},
	} {
		var out, errb bytes.Buffer
		code := Run(append([]string{"--dir", dir}, tc.args...), strings.NewReader(""), &out, &errb)
		assert.Equal(t, ExitUsage, code, tc.args)
		assert.Contains(t, errb.String(), tc.want, tc.args)
	}
	// A directory that is no project: the flags parse, the project does not.
	var out, errb bytes.Buffer
	code := Run([]string{"--dir", dir, "fidelity", "--threshold", "0.2", "--area", "trip=0.3"}, strings.NewReader(""), &out, &errb)
	assert.NotEqual(t, ExitOK, code)
	assert.Contains(t, errb.String(), "gantry.yaml")
}

// onDisk writes fsys into a new directory and returns it.
func onDisk(t *testing.T, fsys project.MemFS) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range fsys {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, data, 0o600))
	}
	return dir
}

func TestRunFidelityOnDisk(t *testing.T) {
	dir := onDisk(t, fidelityFS(t))
	var out, errb bytes.Buffer
	code := Run([]string{"--dir", dir, "amend", "x", "--summary", "Moved on purpose.", "--replaces", "none",
		"--accepts", "trip.detail", "--score", "0.95"}, strings.NewReader(""), &out, &errb)
	require.Equal(t, ExitOK, code, errb.String())
	out.Reset()
	errb.Reset()
	code = Run([]string{"--dir", dir, "fidelity", "--gate", "looks", "--threshold", "0.2", "--area", "trip=0.3", "--out", "shots"},
		strings.NewReader(""), &out, &errb)
	assert.Equal(t, ExitFindings, code, errb.String())
	var rep gate.Report
	require.NoError(t, json.Unmarshal(out.Bytes(), &rep))
	assert.Equal(t, "looks", rep.Gate)
	assert.Len(t, rep.Exemptions, 1)
	require.Len(t, rep.Findings, 1)
	assert.Contains(t, rep.Findings[0].Message, "trip.map has a comp")
	assert.FileExists(t, filepath.Join(dir, "shots", "001-ios-home-phone.png"))
}

// failWrites is a project whose writes under prefix fail.
type failWrites struct {
	project.MemFS
	prefix string
}

func (f failWrites) WriteFile(name string, data []byte) error {
	if strings.HasPrefix(name, f.prefix) {
		return errors.New("disk full")
	}
	return f.MemFS.WriteFile(name, data)
}

func TestFidelityWriteFailures(t *testing.T) {
	code, _, errs := runFidelityOn(t, failWrites{fidelityFS(t), ".gantry/"}, fidelityOpts{})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "disk full")

	code, _, errs = runFidelityOn(t, failWrites{fidelityFS(t), "docs/design/evidence/"}, fidelityOpts{record: true})
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errs, "recording 001-ios-home-phone-fidelity")
}

func TestFidelityManifestMustLoad(t *testing.T) {
	fsys := fidelityFS(t)
	fsys[manifestPath] = []byte("frames: 3\n")
	code, _, errs := runFidelityOn(t, fsys, fidelityOpts{})
	assert.Equal(t, ExitFindings, code)
	assert.Contains(t, errs, "does not load")
}

// defectClasses adds the visual and unruled defect classes to fsys's
// gantry.yaml.
func defectClasses(fsys project.MemFS) {
	fsys["gantry.yaml"] = append(fsys["gantry.yaml"], "defects:\n  classes:\n    visual:\n      owes: {anyOf: [assertion]}\n    unruled:\n      owes: {anyOf: [amendment]}\n"...)
}

func TestFidelityFilesDefectsForDrift(t *testing.T) {
	fsys := fidelityFS(t)
	defectClasses(fsys)
	o := fidelityOpts{record: true, fileDefects: true, class: "visual", severity: "polish", rulings: []string{"x"}}
	code, rep, errs := runFidelityOn(t, fsys, o)
	assert.Equal(t, ExitFindings, code, "the gate's findings stand; the defects are their backlog")
	require.Len(t, rep.Findings, 2)
	assert.Contains(t, errs, "wrote docs/design/defects/D-0001.md")
	p, _, err := project.Load(fsys)
	require.NoError(t, err)
	require.Len(t, p.Defects, 1, "only trip.detail drifted; trip.map has no capture to compare")
	d := p.Defects["D-0001"]
	require.NotNil(t, d)
	assert.True(t, strings.HasPrefix(d.Title, "@screen:trip.detail drifts from its comp in pass 001 (score 0."), d.Title)
	assert.Equal(t, []string{"001-ios-trip-detail-phone", "001-ios-trip-detail-phone-fidelity"}, d.Frames)
	assert.Equal(t, []string{"ios"}, d.Platforms)
	assert.Equal(t, "visual", d.Class)
	assert.Equal(t, []string{"x"}, d.Rulings)

	// Run again: the open defect covers the screen.
	_, _, errs = runFidelityOn(t, fsys, o)
	assert.Contains(t, errs, "trip.detail already has open defect D-0001; not filed again")
	p, _, _ = project.Load(fsys)
	assert.Len(t, p.Defects, 1)
}

func TestOpenDefectCiting(t *testing.T) {
	p := &project.Project{Defects: map[string]*records.Defect{
		"D-1": {Status: "open", Title: "@screen:trip.detail-old is off"},
		"D-2": {Status: "closed", Title: "@screen:trip.detail drifted"},
		"D-3": {Status: "open", Title: "t", Body: []byte("see @screen:trip.detail.")},
	}}
	assert.Equal(t, "", openDefectCiting(&project.Project{Defects: map[string]*records.Defect{"D-1": p.Defects["D-1"]}}, "@screen:trip.detail"))
	assert.Equal(t, "D-3", openDefectCiting(p, "@screen:trip.detail"), "a full stop after the ID ends the sentence")
	fixed := &project.Project{Defects: map[string]*records.Defect{
		"D-2": p.Defects["D-2"],
		"D-4": {Status: "fixed", Title: "@screen:trip.detail drifted"},
		"D-5": {Status: "wontfix", Title: "@screen:trip.detail drifted"},
	}}
	assert.Equal(t, "D-4", openDefectCiting(fixed, "@screen:trip.detail"), "fixed waits on its owes, so it is still open")
}

func TestFidelityFileDefectsChecksTheirFieldsFirst(t *testing.T) {
	for name, tc := range map[string]struct {
		o   fidelityOpts
		msg string
	}{
		"no classes":       {fidelityOpts{class: "visual", severity: "polish", rulings: []string{"x"}}, "gantry.yaml defines no defect classes"},
		"unknown class":    {fidelityOpts{class: "nope", severity: "polish", rulings: []string{"x"}}, "class nope is not one of defects.classes in gantry.yaml (visual, unruled)"},
		"unknown severity": {fidelityOpts{class: "visual", severity: "minor", rulings: []string{"x"}}, "severity minor is not one of defects.severities in gantry.yaml (blocking, polish, future)"},
		"no ruling":        {fidelityOpts{class: "visual", severity: "polish"}, "pass --ruling @ruling:<id>"},
		"unknown ruling":   {fidelityOpts{class: "visual", severity: "polish", rulings: []string{"gone"}}, "no ruling gone"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := fidelityFS(t)
			if name != "no classes" {
				defectClasses(fsys)
			}
			tc.o.fileDefects = true
			code, rep, errs := runFidelityOn(t, fsys, tc.o)
			assert.Equal(t, ExitUsage, code)
			assert.Contains(t, errs, tc.msg)
			assert.Empty(t, rep.Findings, "nothing is compared")
			p, _, _ := project.Load(fsys)
			assert.Empty(t, p.Defects, "nothing is filed")
			for name := range fsys {
				assert.False(t, strings.HasPrefix(name, DefaultFidelityOut), "nothing is written: %s", name)
			}
		})
	}
	// An unruled defect cites its proposed stub ruling, as lint requires.
	fsys := fidelityFS(t)
	defectClasses(fsys)
	code, _, errs := runFidelityOn(t, fsys, fidelityOpts{fileDefects: true, class: "unruled", severity: "polish", rulings: []string{"x"}})
	assert.Equal(t, ExitFindings, code, errs)
	assert.Contains(t, errs, "wrote docs/design/defects/D-0001.md")
}

func TestFidelityFileDefectsRulingStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		status, class, msg string
	}{
		"retired":            {"retired", "visual", "ruling x is retired"},
		"superseded":         {"superseded", "visual", "ruling x is superseded"},
		"unruled needs stub": {"ruled", "unruled", "a ruling with status proposed"},
		"unruled, no ruling": {"", "unruled", "an unruled defect cites the stub ruling"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := fidelityFS(t)
			defectClasses(fsys)
			o := fidelityOpts{fileDefects: true, class: tc.class, severity: "polish"}
			if tc.status != "" {
				f := "docs/design/rulings/x.md"
				fsys[f] = bytes.Replace(fsys[f], []byte("status: proposed"), []byte("status: "+tc.status), 1)
				o.rulings = []string{"x"}
			}
			code, _, errs := runFidelityOn(t, fsys, o)
			assert.Equal(t, ExitUsage, code, errs)
			assert.Contains(t, errs, tc.msg)
		})
	}
}

func TestFidelityOutMustBeInside(t *testing.T) {
	for _, out := range []string{"/tmp/x", "../x", "."} {
		code, _, errs := runFidelityOn(t, fidelityFS(t), fidelityOpts{Options: fidelity.Options{Out: out}})
		assert.Equal(t, ExitUsage, code, out)
		assert.Contains(t, errs, "must be a folder inside the project", out)
	}
}

func TestRunFidelityFileDefectsNeedsClassAndSeverity(t *testing.T) {
	var out, errb bytes.Buffer
	code := Run([]string{"--dir", t.TempDir(), "fidelity", "--file-defects", "--class", "visual"}, strings.NewReader(""), &out, &errb)
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, errb.String(), "--file-defects needs --class and --severity")
}
