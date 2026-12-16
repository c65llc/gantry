// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/cli"
	"github.com/c65llc/gantry/internal/gate"
)

// fidScreen is a phone screen with a header and a card; drifted moves the
// card and recolours it.
func fidScreen(t *testing.T, drifted bool) string {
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
	return b.String()
}

// fidProject is the reference slice with Starboard screens and comps, and
// captures in pass 037 of home (matching), trip.detail (drifted, HTML
// board with a rendered PNG), trip.map (its comp missing) and settings
// (a tablet comp only).
func fidProject(t *testing.T) Files {
	t.Helper()
	f := capProject(t)
	f["starboard.yaml"] = "version: 1\n"
	f["docs/flows/screens.yaml"] = "screens:\n  home:\n    comp: comps/home.png\n  trip.detail:\n    area: trip\n    comp: {phone: comps/detail.html}\n  trip.map:\n    comp: comps/map.png\n  settings:\n    comp: {tablet: comps/settings.png}\n"
	f["comps/home.png"] = fidScreen(t, false)
	f["comps/detail.html"] = "<html></html>"
	f["comps/detail.png"] = fidScreen(t, false)
	for screen, drifted := range map[string]bool{"home": false, "trip.detail": true, "trip.map": false, "settings": false} {
		label := "037-ios-" + strings.ReplaceAll(screen, ".", "-") + "-phone"
		res, err := Capture(f, []CaptureInput{{Name: "shot.png", Data: b64(fidScreen(t, drifted))}},
			CaptureOptions{Platform: "ios", Appearance: "light", Pass: "037", Device: "phone", App: "edit", Label: label}, Head{Commit: "abc123"})
		require.NoError(t, err)
		for name, data := range res.Files {
			f[name] = data
		}
		for name, data := range res.Blobs {
			raw, err := base64.StdEncoding.DecodeString(data)
			require.NoError(t, err)
			f[name] = string(raw)
		}
	}
	return f
}

// fidImages reads needs from f, as a host does: a file f lacks is left out.
func fidImages(f Files, needs []string) map[string]string {
	out := map[string]string{}
	for _, name := range needs {
		if data, ok := f[name]; ok {
			out[name] = b64(data)
		}
	}
	return out
}

// osless is r with each "cannot be read" finding cut after the colon: the
// rest is the file system's own wording, which differs between the CLI's
// disk and core's memory.
func osless(r gate.Report) gate.Report {
	fs := make([]gate.Finding, len(r.Findings))
	for i, f := range r.Findings {
		if before, _, ok := strings.Cut(f.Message, " cannot be read:"); ok {
			f.Message = before
		}
		fs[i] = f
	}
	r.Findings = fs
	return r
}

func TestFidelityMatchesCLI(t *testing.T) {
	f := fidProject(t)
	dir := writeTree(t, f)
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"--dir", dir, "fidelity", "--pass", "037"}, strings.NewReader(""), &stdout, &stderr)
	require.Equal(t, cli.ExitFindings, code, stderr.String())
	var want gate.Report
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &want))

	// The host holds blob heads only; Fidelity must not score those.
	text := Files{}
	for name, data := range f {
		text[name] = data
	}
	first, err := Fidelity(text, nil, FidelityOptions{})
	require.NoError(t, err)
	assert.Equal(t, "037", first.Pass)
	assert.Nil(t, first.Report)
	assert.Contains(t, first.Needs, "comps/home.png")
	assert.Contains(t, first.Needs, "comps/detail.html")
	assert.Contains(t, first.Needs, "comps/detail.png")
	assert.Contains(t, first.Needs, "comps/map.png")
	assert.Len(t, first.Needs, 6, "4 comp files and 2 blobs: home and trip.map are the same image")

	got, err := Fidelity(text, fidImages(f, first.Needs), FidelityOptions{Pass: "037"})
	require.NoError(t, err)
	require.NotNil(t, got.Report)
	assert.Equal(t, osless(want), osless(*got.Report))

	verdicts := map[string]string{}
	for _, s := range got.Sides {
		verdicts[s.Screen] = s.Verdict
		assert.InDelta(t, 0.15, s.Limit, 1e-9)
	}
	assert.Equal(t, map[string]string{"home": "within", "trip.detail": "over"}, verdicts)
	unpaired := map[string]string{}
	for _, u := range got.Unpaired {
		unpaired[u.Frame] = u.Screen
	}
	assert.Equal(t, map[string]string{"037-ios-trip-map-phone": "trip.map", "037-ios-settings-phone": "settings"}, unpaired,
		"trip.map's comp is missing; settings has a tablet comp only")
}

func TestFidelityTakesAnUnsentNeedAsAbsent(t *testing.T) {
	f := fidProject(t)
	first, err := Fidelity(f, nil, FidelityOptions{})
	require.NoError(t, err)
	images := fidImages(f, first.Needs)
	for name := range images {
		if strings.Contains(name, "evidence/blobs/") {
			delete(images, name)
		}
	}
	got, err := Fidelity(f, images, FidelityOptions{})
	require.NoError(t, err)
	assert.Empty(t, got.Sides, "f holds the blobs, but they were not sent")
	assert.Len(t, got.Unpaired, 4)
}

func TestFidelityOptions(t *testing.T) {
	f := fidProject(t)
	images := fidImages(f, []string{"comps/home.png", "comps/detail.html", "comps/detail.png"})
	for name, data := range f {
		if strings.Contains(name, "evidence/blobs/") {
			images[name] = b64(data)
		}
	}
	got, err := Fidelity(f, images, FidelityOptions{Gate: "drift", Threshold: 0.9, Areas: map[string]float64{"trip": 0.01}})
	require.NoError(t, err)
	assert.Equal(t, "drift", got.Report.Gate)
	for _, s := range got.Sides {
		if s.Screen == "home" {
			assert.InDelta(t, 0.9, s.Limit, 1e-9)
		} else {
			assert.InDelta(t, 0.01, s.Limit, 1e-9)
		}
	}
}

func TestFidelityRefusals(t *testing.T) {
	f := fidProject(t)
	for name, tc := range map[string]struct {
		files  Files
		images map[string]string
		opts   FidelityOptions
		want   error
	}{
		"unknown pass":   {f, nil, FidelityOptions{Pass: "999"}, ErrUnknownPass},
		"threshold":      {f, nil, FidelityOptions{Threshold: 2}, ErrInvalidThreshold},
		"negative":       {f, nil, FidelityOptions{Threshold: -0.1}, ErrInvalidThreshold},
		"area threshold": {f, nil, FidelityOptions{Areas: map[string]float64{"trip": 1.5}}, ErrInvalidThreshold},
		"image path":     {f, map[string]string{"../x.png": b64("x")}, FidelityOptions{}, ErrInvalidPath},
		"image encoding": {f, map[string]string{"comps/home.png": "not base64!"}, FidelityOptions{}, ErrInvalidImage},
		"no passes":      {readTree(t, filepath.Join("..", "examples", "minimal")), nil, FidelityOptions{}, ErrNoPasses},
		"no project":     {Files{"a.md": "x"}, nil, FidelityOptions{}, ErrNoProject},
		"load errors":    {Files{"gantry.yaml": "version: [\n"}, nil, FidelityOptions{}, ErrNotLoaded},
		"bad files path": {Files{"/abs": "x"}, nil, FidelityOptions{}, ErrInvalidPath},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Fidelity(tc.files, tc.images, tc.opts)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}
