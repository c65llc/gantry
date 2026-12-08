// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package fidelity

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

func boardPNG(t *testing.T, drifted bool) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, board(drifted)))
	return b.Bytes()
}

// frame is a capture of screen in pass 001 on ios at phone, its blob held
// under sha.
func frame(screen, sha string) records.Frame {
	return records.Frame{ID: Label("001", "ios", screen, "phone"), SHA256: sha, MIME: "image/png", Platform: "ios", Device: "phone", Pass: "001"}
}

func shaOf(n byte) string { return strings.Repeat(string('a'+n), 64) }

// gateProject is a project with the given comps, frames (each frame's blob
// is the matching blob) and rulings.
func gateProject(comps map[string]project.Comp, frames []records.Frame, blobs [][]byte, rulings ...*records.Ruling) *project.Project {
	fsys := project.MemFS{}
	screens := map[string]map[string]bool{}
	for id := range comps {
		screens[id] = map[string]bool{}
	}
	for i, f := range frames {
		fsys[evidence.BlobPath("docs/design", f)] = blobs[i]
	}
	p := &project.Project{
		FS: fsys, Config: &config.Config{Content: "docs/design"},
		Rulings: map[string]*records.Ruling{}, Manifest: &records.Manifest{Frames: frames},
		Siblings: project.Siblings{Screens: screens, Comps: comps, ScreensFile: "docs/flows/screens.yaml"},
	}
	for _, r := range rulings {
		p.Rulings[r.ID] = r
	}
	return p
}

func run(p *project.Project) Result {
	return Run(p, Options{Gate: "fidelity", Pass: "001", Threshold: DefaultThreshold, Out: "out"})
}

func findings(r Result) []string {
	var out []string
	for _, f := range r.Report.Findings {
		out = append(out, f.File+": "+f.Message)
	}
	return out
}

func TestRunWithoutStarboard(t *testing.T) {
	p := gateProject(nil, nil, nil)
	p.Siblings.Screens = nil
	r := run(p)
	assert.Equal(t, []string{"starboard.yaml: no Starboard registry was read, so there are no comps to compare with"}, findings(r))
	assert.Equal(t, 0, r.Report.Scanned.Items)
}

func TestRunReportsWhatItCannotCompare(t *testing.T) {
	pointer := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:" + shaOf(0) + "\nsize 12\n")
	comps := map[string]project.Comp{
		"a.html":     {All: "comps/a.html", Shipped: true},
		"b.broken":   {All: "comps/b.png", Shipped: true},
		"c.pointer":  {All: "comps/c.png", Shipped: true},
		"d.garbled":  {All: "comps/c.png", Shipped: true},
		"e.unread":   {All: "comps/c.png", Shipped: true},
		"f.proposed": {All: "comps/c.png"},
		"g.tablet":   {Per: map[string]string{"tablet": "comps/c.png"}, Shipped: true},
	}
	frames := []records.Frame{
		frame("a.html", shaOf(1)), frame("b.broken", shaOf(2)), frame("c.pointer", shaOf(3)),
		frame("d.garbled", shaOf(4)), frame("g.tablet", shaOf(5)),
		{ID: "e-unread-elsewhere", Pass: "002"},
	}
	good := boardPNG(t, false)
	p := gateProject(comps, frames, [][]byte{good, good, pointer, []byte("not a png"), good, nil})
	p.FS.(project.MemFS)["comps/a.html"] = []byte("<html>")
	p.FS.(project.MemFS)["comps/b.png"] = []byte("not a png")
	p.FS.(project.MemFS)["comps/c.png"] = good
	// e.unread's capture is in the manifest but its blob is not stored.
	p.Manifest.Frames = append(p.Manifest.Frames, frame("e.unread", shaOf(6)))
	r := run(p)
	got := findings(r)
	require.Len(t, got, 5, got)
	assert.Equal(t, "comps/a.html: a.html's comp is an HTML board, which gantry cannot render; render it to comps/a.png at the capture's size to compare it", got[0])
	assert.Contains(t, got[1], "comps/b.png: b.broken's comp cannot be read: image: unknown format")
	assert.Contains(t, got[2], "frame 001-ios-c-pointer-phone is not pulled; run gantry evidence pull --pass 001")
	assert.Contains(t, got[3], "frame 001-ios-d-garbled-phone cannot be decoded")
	assert.Contains(t, got[4], "frame 001-ios-e-unread-phone cannot be read")
	assert.Equal(t, 0, r.Report.Scanned.Items, "g.tablet has no comp for phone, so nothing was compared")
}

func TestRunComparesARenderedHTMLBoard(t *testing.T) {
	comps := map[string]project.Comp{"home": {All: "comps/home.htm", Shipped: true}}
	p := gateProject(comps, []records.Frame{frame("home", shaOf(1))}, [][]byte{boardPNG(t, false)})
	p.FS.(project.MemFS)["comps/home.png"] = boardPNG(t, false)
	r := run(p)
	assert.Empty(t, findings(r))
	require.Len(t, r.Sides, 1)
	assert.Equal(t, "comps/home.png", r.Sides[0].Comp)
	assert.Equal(t, "out/001-ios-home-phone.png", r.Sides[0].File)
	assert.Equal(t, 1, r.Report.Scanned.Files)
}

func TestRunAcceptances(t *testing.T) {
	comps := map[string]project.Comp{
		"home": {All: "comps/home.png", Area: "main", Shipped: true},
		"list": {All: "comps/home.png", Area: "loose", Shipped: true},
	}
	frames := []records.Frame{frame("home", shaOf(1)), frame("list", shaOf(1))}
	drifted := boardPNG(t, true)
	accept := func(date, screen string, score float64) records.Amendment {
		return records.Amendment{Date: date, Summary: "ok on " + date, Accepts: &records.Accepts{Screen: screen, Score: score}}
	}
	ruling := &records.Ruling{ID: "x", File: "rulings/x.md", Amendments: []records.Amendment{
		{Date: "2026-01-01", Summary: "no accepts"},
		accept("2026-03-01", "home", 0.9),
		accept("2026-02-01", "home", 0.01), // older: loses to March
		accept("2026-03-02", "gone", 0.5),
	}}
	p := gateProject(comps, frames, [][]byte{drifted, drifted}, ruling)
	p.FS.(project.MemFS)["comps/home.png"] = boardPNG(t, false)
	r := Run(p, Options{Gate: "g", Pass: "001", Threshold: DefaultThreshold, Areas: map[string]float64{"loose": 1}, Out: "out"})
	assert.Equal(t, []string{"rulings/x.md: the amendment of 2026-03-02 accepts drift on gone, which is not a Starboard screen"}, findings(r))
	require.Len(t, r.Report.Exemptions, 1)
	assert.Equal(t, "ok on 2026-03-01", r.Report.Exemptions[0].Reason)
	verdicts := map[string]string{}
	for _, sd := range r.Sides {
		verdicts[sd.Screen] = sd.Verdict
	}
	assert.Equal(t, map[string]string{"home": Accepted, "list": Within}, verdicts)
	assert.Equal(t, "g", r.Report.Gate)
	assert.Equal(t, 2, r.Report.Checks[1].Scanned)
}
