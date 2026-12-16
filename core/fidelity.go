// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/fidelity"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/project"
)

// The errors Fidelity returns besides load's. Test for them with errors.Is.
var (
	// ErrNoPasses: the project has no passes, so there is no capture to score.
	ErrNoPasses = errors.New("the project has no passes; record captures in one with starboard capture --pass")
	// ErrUnknownPass: FidelityOptions.Pass names no pass.
	ErrUnknownPass = errors.New("unknown pass")
	// ErrInvalidThreshold: a threshold is not a number from 0 to 1.
	ErrInvalidThreshold = errors.New("a threshold must be a number from 0 to 1")
	// ErrInvalidImage: an image is not base64 (standard alphabet).
	ErrInvalidImage = errors.New("an image must be base64 encoded (standard alphabet)")
)

// FidelityOptions are `gantry fidelity`'s scoring flags. Pass is the pass
// whose captures are scored, the latest when empty; Gate the gate ID the
// report names, "fidelity" when empty. Threshold is the largest score that
// passes (fidelity's default when 0) and Areas the threshold of each
// Starboard area's screens.
type FidelityOptions struct {
	Pass      string             `json:"pass"`
	Gate      string             `json:"gate"`
	Threshold float64            `json:"threshold"`
	Areas     map[string]float64 `json:"areas"`
}

// FidelitySide is one capture scored against its comp: the frame, its
// screen, the comp file, the scores, the threshold it was held to and the
// verdict (within, accepted or over).
type FidelitySide struct {
	Frame      string  `json:"frame"`
	Screen     string  `json:"screen"`
	Comp       string  `json:"comp"`
	Perceptual float64 `json:"perceptual"`
	Structural float64 `json:"structural"`
	Limit      float64 `json:"limit"`
	Verdict    string  `json:"verdict"`
}

// FidelityUnpaired is a capture of Screen that could not be scored, and why.
type FidelityUnpaired struct {
	Frame  string `json:"frame"`
	Screen string `json:"screen"`
	Reason string `json:"reason"`
}

// FidelityResult is a scoring run. Needs, when Fidelity was given no images,
// lists the files to read and pass back as images: each comp of a screen
// the pass captured (and the PNG beside an HTML board) and each capture's
// evidence blob. Otherwise Pass is the pass scored, Report the gate report
// `gantry fidelity` prints, Sides the scored captures and Unpaired the rest.
type FidelityResult struct {
	Needs    []string           `json:"needs,omitempty"`
	Pass     string             `json:"pass"`
	Report   *gate.Report       `json:"report,omitempty"`
	Sides    []FidelitySide     `json:"sides"`
	Unpaired []FidelityUnpaired `json:"unpaired"`
}

// Fidelity scores a pass's captures against their Starboard comps as
// `gantry fidelity` does, writing nothing: no side-by-sides, no frames, no
// defects. The host holds the project's text in f but not its images, so
// it is called twice: first with nil images, for the result's Needs, then
// with each of those files it could read, base64 encoded, by path. A file
// left out of the second call is one that does not exist, as the CLI would
// find it; images replace what f holds under the same path, such as the
// head of an evidence blob.
func Fidelity(f Files, images map[string]string, opts FidelityOptions) (FidelityResult, error) {
	fsys, p, err := loadClean(f)
	if err != nil {
		return FidelityResult{}, err
	}
	o, err := fidelityOptions(p, opts)
	if err != nil {
		return FidelityResult{}, err
	}
	if images == nil {
		return FidelityResult{Needs: fidelityNeeds(p, o.Pass), Pass: o.Pass, Sides: []FidelitySide{}, Unpaired: []FidelityUnpaired{}}, nil
	}
	for _, name := range slices.Sorted(maps.Keys(images)) {
		if !validName(name) {
			return FidelityResult{}, fmt.Errorf("%w: %q", ErrInvalidPath, name)
		}
		data, err := base64.StdEncoding.DecodeString(images[name])
		if err != nil {
			return FidelityResult{}, fmt.Errorf("%w: %s", ErrInvalidImage, name)
		}
		fsys[name] = data
	}
	// What f holds of a needed file the host did not pass is a head or
	// stale text, not the file: it is taken as absent, as documented.
	for _, name := range fidelityNeeds(p, o.Pass) {
		if _, ok := images[name]; !ok {
			delete(fsys, name)
		}
	}
	res := fidelity.Run(p, o)
	out := FidelityResult{Pass: o.Pass, Report: &res.Report, Sides: []FidelitySide{}, Unpaired: []FidelityUnpaired{}}
	for _, s := range res.Sides {
		out.Sides = append(out.Sides, FidelitySide{
			Frame: s.Frame.ID, Screen: s.Screen, Comp: s.Comp, Perceptual: s.Score.Perceptual,
			Structural: s.Score.Structural, Limit: s.Limit, Verdict: s.Verdict,
		})
	}
	for _, u := range res.Unpaired {
		out.Unpaired = append(out.Unpaired, FidelityUnpaired{Frame: u.Frame.ID, Screen: u.Screen, Reason: u.Reason})
	}
	return out, nil
}

// fidelityOptions fills in opts' defaults as the CLI's flags do and checks them.
func fidelityOptions(p *project.Project, opts FidelityOptions) (fidelity.Options, error) {
	o := fidelity.Options{
		Gate: opts.Gate, Pass: opts.Pass, Threshold: opts.Threshold, Areas: map[string]float64{},
		// Named in the report's findings; nothing is written there.
		Out: ".gantry/fidelity",
	}
	if o.Gate == "" {
		o.Gate = "fidelity"
	}
	if o.Threshold == 0 {
		o.Threshold = fidelity.DefaultThreshold
	}
	if o.Threshold < 0 || o.Threshold > 1 {
		return o, fmt.Errorf("%w, not %g", ErrInvalidThreshold, o.Threshold)
	}
	for _, area := range slices.Sorted(maps.Keys(opts.Areas)) {
		t := opts.Areas[area]
		if t < 0 || t > 1 {
			return o, fmt.Errorf("%w, not %g for area %s", ErrInvalidThreshold, t, area)
		}
		o.Areas[area] = t
	}
	if o.Pass == "" {
		ids := slices.Sorted(maps.Keys(p.Passes))
		if len(ids) == 0 {
			return o, ErrNoPasses
		}
		o.Pass = ids[len(ids)-1]
	}
	if _, ok := p.Passes[o.Pass]; !ok {
		return o, fmt.Errorf("%w: %s", ErrUnknownPass, p.NoPass(o.Pass))
	}
	return o, nil
}

// fidelityNeeds is every file fidelity.Run reads for pass beyond the
// project's text, sorted: the comp each capture is compared with (and the
// PNG an HTML board is rendered to) and the capture's blob.
func fidelityNeeds(p *project.Project, pass string) []string {
	need := map[string]bool{}
	for id, c := range p.Siblings.Comps {
		for _, f := range p.Manifest.Frames {
			if f.Pass != pass || f.ID != fidelity.Label(pass, f.Platform, id, f.Device) {
				continue
			}
			file := c.For(f.Device)
			if file == "" {
				continue
			}
			need[file] = true
			if ext := strings.ToLower(path.Ext(file)); ext == ".html" || ext == ".htm" {
				need[strings.TrimSuffix(file, path.Ext(file))+".png"] = true
			}
			need[evidence.BlobPath(p.Config.Content, f)] = true
		}
	}
	return slices.Sorted(maps.Keys(need))
}
