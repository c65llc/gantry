// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/fidelity"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

// DefaultFidelityOut is where gantry fidelity writes its side-by-sides.
const DefaultFidelityOut = ".gantry/fidelity"

// fidelityOpts are the flags of `fidelity`.
type fidelityOpts struct {
	fidelity.Options
	record bool
}

func runFidelity(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	o := fidelityOpts{Options: fidelity.Options{
		Gate: cmpOr(inv.value("gate"), "fidelity"), Pass: inv.value("pass"),
		Threshold: fidelity.DefaultThreshold, Areas: map[string]float64{},
		Out: path.Clean(cmpOr(inv.value("out"), DefaultFidelityOut)),
	}, record: *inv.bools["record"]}
	if t := inv.value("threshold"); t != "" {
		v, ok := score(t)
		if !ok {
			return inv.usageError("--threshold must be a number from 0 to 1, not %s", t)
		}
		o.Threshold = v
	}
	for _, a := range *inv.lists["area"] {
		area, t, _ := strings.Cut(a, "=")
		v, ok := score(t)
		if area == "" || !ok {
			return inv.usageError("--area must be AREA=SCORE, with a score from 0 to 1, not %s", a)
		}
		o.Areas[area] = v
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return checkFidelity(dir, func() (string, bool, error) { return hostexec.Head(root) }, o, inv.stdout, inv.stderr)
}

// score reads a score from 0 to 1.
func score(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && v >= 0 && v <= 1
}

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// checkFidelity compares the pass's captures with their comps, writes the
// side-by-sides under o.Out, records them as frames when o.record is set,
// and prints the gate report. It returns 1 when the report has findings,
// and 2 when the project does not load, the pass does not exist or a
// side-by-side cannot be written.
func checkFidelity(fsys project.WriteFS, head headFunc, o fidelityOpts, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	if o.Pass == "" {
		ids := slices.Sorted(maps.Keys(p.Passes))
		if len(ids) == 0 {
			_, _ = fmt.Fprintln(stderr, "gantry: the project has no passes; record captures in one with starboard capture --pass")
			return ExitUsage
		}
		o.Pass = ids[len(ids)-1]
	}
	if _, ok := p.Passes[o.Pass]; !ok {
		_, _ = fmt.Fprintf(stderr, "gantry: no pass %s\n", o.Pass)
		return ExitUsage
	}
	res := fidelity.Run(p, o.Options)
	taken := map[string]bool{}
	for _, f := range p.Manifest.Frames {
		taken[f.ID] = true
	}
	for _, s := range res.Sides {
		var buf bytes.Buffer
		if err := png.Encode(&buf, s.Image); err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
			return ExitUsage
		}
		if err := fsys.WriteFile(s.File, buf.Bytes()); err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
			return ExitUsage
		}
		if !o.record {
			continue
		}
		label := s.Frame.ID + "-fidelity"
		if taken[label] {
			_, _ = fmt.Fprintf(stderr, "gantry: %s is already recorded; left as it is\n", label)
			continue
		}
		_, err := capture.Add(fsys, head, []capture.Input{{Name: s.File, Data: buf.Bytes()}}, capture.Options{
			Platform: s.Frame.Platform, Appearance: s.Frame.Appearance, Pass: o.Pass, Device: s.Frame.Device, App: s.Frame.App,
			Label: label, Note: fmt.Sprintf("%s: comp | capture | difference; perceptual %.3f, structural %.3f", s.Screen, s.Score.Perceptual, s.Score.Structural),
		})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: recording %s: %v\n", label, err)
			return ExitUsage
		}
		_, _ = fmt.Fprintf(stderr, "recorded %s\n", label)
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(res.Report)
	if len(res.Report.Findings) > 0 {
		return ExitFindings
	}
	return ExitOK
}
