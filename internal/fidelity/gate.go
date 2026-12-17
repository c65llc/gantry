// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package fidelity

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // decode GIF comps
	_ "image/jpeg" // decode JPEG comps and frames
	_ "image/png"  // decode PNG comps and frames
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// The checks the fidelity gate reports, as gantry.yaml declares them.
const (
	CheckPerceptual = "perceptual"
	CheckStructural = "structural"
)

// DefaultThreshold is the largest score a screen may have before it fails,
// unless the run sets another.
const DefaultThreshold = 0.15

// Options say what a fidelity run compares and how strictly.
type Options struct {
	// Gate is the gate ID the report names, as gantry.yaml declares it.
	Gate string
	// Pass is the design pass whose frames are compared.
	Pass string
	// Threshold is the largest score that passes; Areas overrides it for
	// the screens of an area.
	Threshold float64
	Areas     map[string]float64
	// Out is the directory the side-by-sides are named in.
	Out string
}

// The verdicts on a capture.
const (
	Within   = "within"   // its score is at most the threshold
	Accepted = "accepted" // over the threshold, within what an amendment accepts
	Over     = "over"     // over both: a finding
)

// Side is one capture compared with its comp: the frame, the screen it
// shows, the comp, the score, the threshold it was held to and the
// verdict, and the side-by-side image, to be written to File.
type Side struct {
	Frame   records.Frame
	Screen  string
	Comp    string
	Score   Score
	Limit   float64
	Verdict string
	Image   image.Image
	File    string
}

// Result is a run's gate report, its side-by-sides, and the captures it
// could not compare.
type Result struct {
	Report   gate.Report
	Sides    []Side
	Unpaired []Unpaired
}

// Unpaired is a capture of Screen that could not be compared with its comp,
// and why. Each is a finding in the report too, except a capture at a form
// factor the screen has no comp for.
type Unpaired struct {
	Frame  records.Frame
	Screen string
	Reason string
}

// acceptance is the latest amendment that accepts a screen's drift.
type acceptance struct {
	score   float64
	date    string
	file    string
	ruling  string
	summary string
}

// Label is the frame label starboard capture gives the capture of screen on
// platform at formFactor in pass.
func Label(pass, platform, screen, formFactor string) string {
	parts := []string{pass, platform, strings.ReplaceAll(screen, ".", "-"), formFactor}
	return strings.ToLower(strings.Join(parts, "-"))
}

// Run compares each capture in the pass with its screen's comp. A screen
// over its threshold is a finding unless an amendment accepts at least its
// score, which is then an exemption with the amendment's summary as the
// reason. A shipped screen with a comp and no capture, a comp or frame that
// cannot be read, and an amendment that accepts a screen Starboard does not
// have are findings too: nothing is skipped quietly.
func Run(p *project.Project, o Options) Result {
	r := runner{p: p, o: o}
	r.rep.Gate = o.Gate
	r.rep.Findings, r.rep.Exemptions = []gate.Finding{}, []gate.Exemption{}
	r.accepted()
	r.compare()
	r.rep.Checks = []gate.Check{{ID: CheckPerceptual, Scanned: len(r.sides)}, {ID: CheckStructural, Scanned: len(r.sides)}}
	r.rep.Scanned.Items = len(r.sides)
	r.rep.Scanned.Files = len(r.files)
	r.rep.Selftest = Selftest(o.Threshold)
	return Result{Report: r.rep, Sides: r.sides, Unpaired: r.unpaired}
}

type runner struct {
	p        *project.Project
	o        Options
	rep      gate.Report
	sides    []Side
	unpaired []Unpaired
	files    map[string]bool
	accept   map[string]acceptance
}

func (r *runner) find(file, rule, format string, args ...any) {
	r.rep.Findings = append(r.rep.Findings, gate.Finding{File: file, Rule: rule, Message: fmt.Sprintf(format, args...)})
}

// cannot is a finding that frame f, a capture of screen id, could not be
// compared, kept as an Unpaired too.
func (r *runner) cannot(id string, f records.Frame, file, rule, format string, args ...any) {
	r.find(file, rule, format, args...)
	r.unpaired = append(r.unpaired, Unpaired{Frame: f, Screen: id, Reason: fmt.Sprintf(format, args...)})
}

// accepted reads every amendment's accepts, the latest by date (and then by
// order in the file) winning for each screen.
func (r *runner) accepted() {
	r.accept = map[string]acceptance{}
	for _, id := range slices.Sorted(maps.Keys(r.p.Rulings)) {
		ru := r.p.Rulings[id]
		for _, a := range ru.Amendments {
			if a.Accepts == nil || a.Accepts.Token != "" {
				continue // none, or a transition token's motion drift
			}
			if _, ok := r.p.Siblings.Screens[a.Accepts.Screen]; !ok {
				r.find(ru.File, "accepts", "the amendment of %s accepts drift on %s, which is not a Starboard screen", a.Date, a.Accepts.Screen)
				continue
			}
			if cur, ok := r.accept[a.Accepts.Screen]; ok && cur.date > a.Date {
				continue
			}
			r.accept[a.Accepts.Screen] = acceptance{a.Accepts.Score, a.Date, ru.File, ru.ID, a.Summary}
		}
	}
}

// limit is the threshold for a screen in area.
func (r *runner) limit(area string) float64 {
	if t, ok := r.o.Areas[area]; ok {
		return t
	}
	return r.o.Threshold
}

func (r *runner) compare() {
	r.files = map[string]bool{}
	if r.p.Siblings.Screens == nil {
		r.find("starboard.yaml", "comps", "no Starboard registry was read, so there are no comps to compare with")
		return
	}
	var frames []records.Frame
	for _, f := range r.p.Manifest.Frames {
		if f.Pass == r.o.Pass {
			frames = append(frames, f)
		}
	}
	comps := r.p.Siblings.Comps
	for _, id := range slices.Sorted(maps.Keys(comps)) {
		c := comps[id]
		seen := false
		for _, f := range frames {
			if f.ID != Label(r.o.Pass, f.Platform, id, f.Device) {
				continue
			}
			seen = true
			if file := c.For(f.Device); file != "" {
				r.one(id, c, f, file)
			} else {
				// Not a finding: a screen may have comps for some form
				// factors only. Kept so a report can show the capture.
				r.unpaired = append(r.unpaired, Unpaired{Frame: f, Screen: id,
					Reason: fmt.Sprintf("%s has no comp for %s", id, cmpOr(f.Device, "every form factor"))})
			}
		}
		if !seen && c.Shipped {
			r.find(r.p.Siblings.ScreensFile, "captures", "%s has a comp but pass %s has no capture of it; run starboard capture --pass %s", id, r.o.Pass, r.o.Pass)
		}
	}
}

// one compares frame f, a capture of screen id, with the comp file.
func (r *runner) one(id string, c project.Comp, f records.Frame, file string) {
	if ext := strings.ToLower(path.Ext(file)); ext == ".html" || ext == ".htm" {
		png := strings.TrimSuffix(file, path.Ext(file)) + ".png"
		if _, err := fs.Stat(r.p.FS, png); err != nil {
			r.cannot(id, f, file, "comps", "%s's comp is an HTML board, which gantry cannot render; render it to %s at the capture's size to compare it", id, png)
			return
		}
		file = png
	}
	comp, err := decode(r.p.FS, file)
	if err != nil {
		r.cannot(id, f, file, "comps", "%s's comp cannot be read: %v", id, err)
		return
	}
	r.files[file] = true
	blob := evidence.BlobPath(r.p.Config.Content, f)
	data, err := fs.ReadFile(r.p.FS, blob)
	switch {
	case err != nil:
		r.cannot(id, f, blob, "captures", "frame %s cannot be read: %v", f.ID, err)
		return
	case isPointer(data):
		r.cannot(id, f, blob, "captures", "frame %s is not pulled; run gantry evidence pull --pass %s", f.ID, r.o.Pass)
		return
	}
	capture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		r.cannot(id, f, blob, "captures", "frame %s cannot be decoded: %v", f.ID, err)
		return
	}
	score, side := Compare(comp, capture)
	out := path.Join(r.o.Out, f.ID+".png")
	limit := r.limit(c.Area)
	r.sides = append(r.sides, Side{Frame: f, Screen: id, Comp: file, Score: score, Limit: limit, Verdict: Within, Image: side, File: out})
	if score.Max() <= limit {
		return
	}
	verdict := &r.sides[len(r.sides)-1].Verdict
	*verdict = Over
	rule := CheckPerceptual
	if score.Structural > score.Perceptual {
		rule = CheckStructural
	}
	drift := fmt.Sprintf("%s on %s %s (frame %s) drifts %.3f from its comp (perceptual %.3f, structural %.3f)",
		id, f.Platform, cmpOr(f.Device, "every form factor"), f.ID, score.Max(), score.Perceptual, score.Structural)
	acc, ok := r.accept[id]
	switch {
	case ok && score.Max() <= acc.score:
		*verdict = Accepted
		r.rep.Exemptions = append(r.rep.Exemptions, gate.Exemption{
			File: acc.file, Marker: fmt.Sprintf("accepts %s up to %.3f (%s)", id, acc.score, acc.date), Reason: acc.summary,
		})
	case ok:
		r.find(file, rule, "%s, more than the %.3f the amendment of %s to %s accepts; compare them in %s", drift, acc.score, acc.date, acc.ruling, out)
	default:
		r.find(file, rule, "%s, over the threshold %.3f; compare them in %s, then fix the screen or accept the drift with gantry amend <ruling> --summary \"<why>\" --replaces none --accepts %s --score %.2f",
			drift, limit, out, id, math.Ceil(score.Max()*100)/100)
	}
}

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// isPointer reports whether data is a Git LFS pointer, not the blob.
func isPointer(data []byte) bool {
	_, ok := evidence.ParsePointer(data)
	return ok
}

// decode reads and decodes the image at name in fsys.
func decode(fsys fs.FS, name string) (image.Image, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
