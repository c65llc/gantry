// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// ShippedUnseen is the rule that a ruling or screen ships only with a frame
// captured since.
const ShippedUnseen = "shipped-unseen"

// ruleShippedUnseen reports each ruling that moved from proposed to ruled,
// and each Starboard screen that moved to shipped on a platform, since the
// branch's fork point, with no new evidence frame that shows it there. A
// new frame is one the fork point's manifest does not have. A ruling is
// seen on a platform when one of its amendments cites a new frame of that
// platform; a screen is seen when a new frame of the platform carries the
// label starboard capture gives it. Design renders do not constitute a
// capture of the running build. Platforms the config lists under
// evidence.uncaptured, a ruling's n/a cells and the core cell are not asked.
func ruleShippedUnseen(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	from := forkPoint(ctx)
	old := map[string]bool{}
	if from.Manifest != nil { // an empty base has none
		for _, f := range from.Manifest.Frames {
			old[f.ID] = true
		}
	}
	frames := map[string]records.Frame{}
	var fresh []records.Frame
	for _, f := range p.Manifest.Frames {
		frames[f.ID] = f
		if !old[f.ID] {
			fresh = append(fresh, f)
		}
	}
	asked := func(platform string) bool {
		_, known := p.Config.Platforms[platform]
		_, excused := p.Config.Uncaptured[platform]
		return known && !excused
	}
	out, examined := rulingsUnseen(p, from, frames, old, asked)
	more, n := screensUnseen(p, from, fresh, asked)
	return append(out, more...), examined + n
}

func rulingsUnseen(p, from *project.Project, frames map[string]records.Frame, old map[string]bool, asked func(string) bool) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		was, ok := from.Rulings[r.ID]
		if r.Status != "ruled" || !ok || was.Status != "proposed" {
			continue
		}
		examined++
		seen, newest := map[string]bool{}, map[string]string{}
		for _, a := range r.Amendments {
			for _, id := range a.Evidence {
				f, ok := frames[id]
				switch {
				case !ok || f.Source == "figma":
				case old[id]:
					newest[f.Platform] = id
				default:
					seen[f.Platform] = true
				}
			}
		}
		var missing []string
		for _, pl := range slices.Sorted(func(yield func(string) bool) {
			for k := range r.Cells {
				if !yield(k) {
					return
				}
			}
		}) {
			if !asked(pl) || seen[pl] || cellIsNA(r.Cells[pl]) {
				continue
			}
			what := pl
			if id := newest[pl]; id != "" {
				what += " (it cites only " + id + ", from before)"
			}
			missing = append(missing, what)
		}
		if len(missing) == 0 {
			continue
		}
		out = append(out, finding(ShippedUnseen, r.File, "status", r.Lines["status"], fmt.Sprintf(
			"ruling %s moved from proposed to ruled with no new frame of it on %s: capture the build, record it with gantry evidence add, and cite the frame in an amendment's evidence",
			r.ID, strings.Join(missing, ", "))))
	}
	return out, examined
}

func screensUnseen(p, from *project.Project, fresh []records.Frame, asked func(string) bool) ([]diag.Diagnostic, int) {
	now, was := p.Siblings.Statuses, from.Siblings.Statuses
	if now == nil || was == nil {
		return nil, 0
	}
	var out []diag.Diagnostic
	examined := 0
	for _, id := range slices.Sorted(func(yield func(string) bool) {
		for k := range now {
			if !yield(k) {
				return
			}
		}
	}) {
		before, ok := was[id]
		if !ok {
			continue // a new screen did not move
		}
		var missing []string
		for _, pl := range p.Config.PlatformOrder {
			if !asked(pl) || now[id].For(pl) != project.Shipped || before.For(pl) == project.Shipped {
				continue
			}
			examined++
			if !slices.ContainsFunc(fresh, func(f records.Frame) bool { return captures(f, pl, id) }) {
				missing = append(missing, pl)
			}
		}
		if len(missing) > 0 {
			out = append(out, finding(ShippedUnseen, p.Siblings.ScreensFile, "screens."+id+".status", 0, fmt.Sprintf(
				"screen %s moved to shipped on %s with no new capture of it: run starboard capture --pass <pass> to record one",
				id, strings.Join(missing, ", "))))
		}
	}
	return out, examined
}

// captures reports whether f is starboard capture's frame of screen on
// platform: labelled <pass>-<platform>-<screen>-<form factor>, with the
// screen's dots as hyphens, and the form factor the frame's device. A
// frame without a device is labelled <pass>-<platform>-<screen>.
func captures(f records.Frame, platform, screen string) bool {
	if f.Source == "figma" || f.Platform != platform {
		return false
	}
	parts := []string{f.Pass, platform, strings.ReplaceAll(screen, ".", "-")}
	if f.Device != "" {
		parts = append(parts, f.Device)
	}
	return f.ID == strings.ToLower(strings.Join(parts, "-"))
}
