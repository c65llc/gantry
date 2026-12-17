// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/fidelity"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/motiongate"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// prEvidenceOpts are the flags of `pr-evidence`.
type prEvidenceOpts struct {
	fidelity.Options
	linkBase string
	// tokens is the token contract the motion section holds traces to;
	// "" finds each Airframe project's, as gantry motion does.
	tokens string
}

func runPREvidence(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	base := inv.value("base")
	if base == "" {
		return inv.usageError("--base is required: the branch the pull request merges into, such as origin/main")
	}
	o := prEvidenceOpts{Options: fidelity.Options{
		Gate: "fidelity", Pass: inv.value("pass"), Threshold: fidelity.DefaultThreshold, Areas: map[string]float64{}, Out: DefaultFidelityOut,
	}, linkBase: inv.value("link-base"), tokens: inv.value("tokens")}
	if t := inv.value("threshold"); t != "" {
		v, ok := score(t)
		if !ok {
			return inv.usageError("--threshold must be a number from 0 to 1, not %s", t)
		}
		o.Threshold = v
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return inv.fail(err)
	}
	changed, err := hostexec.Changed(root, base)
	if err != nil {
		return inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return inv.fail(err)
	}
	defer func() { _ = dir.Close() }()
	return prEvidence(dir, changed, o, inv.stdout, inv.stderr)
}

// touched is the screens whose files or comp are among changed, sorted.
func touched(p *project.Project, changed []string) []string {
	set := map[string]bool{}
	for _, f := range changed {
		set[f] = true
	}
	var out []string
	for _, id := range slices.Sorted(maps.Keys(p.Siblings.Screens)) {
		hit := false
		for _, files := range p.Siblings.Files[id] {
			hit = hit || slices.ContainsFunc(files, func(f string) bool { return set[f] })
		}
		c := p.Siblings.Comps[id]
		comps := slices.Collect(maps.Values(c.Per))
		if c.All != "" {
			comps = append(comps, c.All)
		}
		for _, f := range comps {
			// An HTML comp is compared through its rendered PNG sibling.
			png := ""
			if ext := strings.ToLower(path.Ext(f)); ext == ".html" || ext == ".htm" {
				png = strings.TrimSuffix(f, path.Ext(f)) + ".png"
			}
			hit = hit || set[f] || png != "" && set[png]
		}
		if hit {
			out = append(out, id)
		}
	}
	return out
}

// prEvidence prints, for a pull request's body, a Markdown table of each
// screen the changed files touch: its captures in the pass beside its comp,
// with their drift, the gate's verdict and the fidelity Starboard records.
// A touched screen with no comp or no capture gets a row that says so. It
// returns 2 when the project does not load or the pass does not exist.
func prEvidence(fsys fs.FS, changed []string, o prEvidenceOpts, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	if p.Siblings.Screens == nil {
		// Missing or unreadable: either way no screen could be checked, and
		// "touches no screen" would be a guess.
		_, _ = fmt.Fprintln(stderr, "gantry: no Starboard screens registry was read; pr-evidence needs one (gantry lint says why a starboard.yaml or screens.yaml did not load)")
		return ExitFindings
	}
	if o.Pass == "" {
		if ids := slices.Sorted(maps.Keys(p.Passes)); len(ids) > 0 {
			o.Pass = ids[len(ids)-1]
		}
	}
	if _, ok := p.Passes[o.Pass]; o.Pass != "" && !ok {
		_, _ = fmt.Fprintf(stderr, "gantry: %s\n", p.NoPass(o.Pass))
		return ExitUsage
	}
	link := func(text, target string) string {
		if o.linkBase == "" {
			return "`" + text + "`"
		}
		return "[" + text + "](" + strings.TrimSuffix(o.linkBase, "/") + "/" + target + ")"
	}
	screens := touched(p, changed)
	if len(screens) == 0 {
		_, _ = fmt.Fprintln(stdout, "This change touches no screen's files.")
		prMotion(p, o, link, stdout)
		return ExitOK
	}
	res := fidelity.Run(p, o.Options)
	pass := o.Pass
	if pass == "" {
		pass = "(none)"
	}
	_, _ = fmt.Fprintf(stdout, "Screens this change touches, captured in pass %s:\n\n", pass)
	_, _ = fmt.Fprintln(stdout, "| Screen | Platform | Form factor | Comp | Capture | Drift | Verdict | Fidelity |")
	_, _ = fmt.Fprintln(stdout, "| --- | --- | --- | --- | --- | --- | --- | --- |")
	row := func(cells ...string) { _, _ = fmt.Fprintln(stdout, "| "+strings.Join(cells, " | ")+" |") }
	for _, id := range screens {
		c, hasComp := p.Siblings.Comps[id]
		fid := cmpOr(c.Fidelity, "not judged")
		if !hasComp {
			row("`"+id+"`", "", "", "no comp", "", "", "", "")
			continue
		}
		n := 0
		for _, s := range res.Sides {
			if s.Screen != id {
				continue
			}
			n++
			f := s.Frame
			row("`"+id+"`", f.Platform, cmpOr(f.Device, "any"), link(s.Comp, s.Comp),
				link(f.ID, evidence.BlobPath(p.Config.Content, f)),
				fmt.Sprintf("%.3f (perceptual %.3f, structural %.3f)", s.Score.Max(), s.Score.Perceptual, s.Score.Structural),
				fmt.Sprintf("%s (threshold %.2f)", s.Verdict, s.Limit), fid)
		}
		for _, u := range res.Unpaired {
			if u.Screen != id {
				continue
			}
			n++
			f := u.Frame
			row("`"+id+"`", f.Platform, cmpOr(f.Device, "any"), "", link(f.ID, evidence.BlobPath(p.Config.Content, f)),
				"", "not compared: "+strings.ReplaceAll(u.Reason, "|", "\\|"), fid)
		}
		if n == 0 {
			todo := "record a pass with `gantry new pass`, then `starboard capture --pass <id>`"
			if o.Pass != "" {
				todo = "run `starboard capture --pass " + o.Pass + "`, then `gantry fidelity`"
			}
			row("`"+id+"`", "", "", "", "no capture compared", "", todo, fid)
		}
	}
	prMotion(p, o, link, stdout)
	return ExitOK
}

// prMotion prints the pass's motion evidence, when it has any: its clips
// (a GIF shown inline when the table links, as GitHub plays it in place),
// then each traced animation held to its token, as gantry motion holds it,
// and what kept a trace from being checked.
func prMotion(p *project.Project, o prEvidenceOpts, link func(text, target string) string, stdout io.Writer) {
	var clips, traces []records.Frame
	for _, f := range p.Manifest.Frames {
		if f.Pass != o.Pass || o.Pass == "" {
			continue
		}
		switch evidence.KindOf(f) {
		case evidence.KindClip:
			clips = append(clips, f)
		case evidence.KindTrace:
			traces = append(traces, f)
		}
	}
	if len(clips) == 0 && len(traces) == 0 {
		return
	}
	out := func(format string, args ...any) { _, _ = fmt.Fprintf(stdout, format, args...) }
	out("\nMotion in pass %s:\n", o.Pass)
	if len(clips) > 0 {
		out("\n")
		for _, f := range clips {
			blob := evidence.BlobPath(p.Config.Content, f)
			if f.MIME == "image/gif" && o.linkBase != "" {
				out("- %s (%s): ![%s](%s/%s)\n", f.ID, f.Platform, f.ID, strings.TrimSuffix(o.linkBase, "/"), blob)
				continue
			}
			out("- %s (%s)\n", link(f.ID, blob), f.Platform)
		}
	}
	if len(traces) == 0 {
		return
	}
	contract, err := loadContract(p, o.tokens)
	if err != nil {
		out("\nTraces not checked: %s\n", err)
		return
	}
	res := motiongate.Run(p, contract, motiongate.Options{Gate: "motion", Pass: o.Pass})
	if len(res.Observations) > 0 {
		out("\n| Trace | Animation | Token | Duration | Delay | Curve | Verdict |\n| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, ob := range res.Observations {
			token := "`" + ob.Token + "`"
			if ob.Match == motiongate.ByNearest {
				token += " (nearest)"
			}
			if ob.Reduced {
				token += ", reduced"
			}
			curve := "not compared"
			if ob.Drift.Curved {
				curve = fmt.Sprintf("off by %.3f", ob.Drift.Curve)
			}
			out("| %s | %s | %s | %s | %s | %s | %s |\n",
				link(ob.Frame.ID, evidence.BlobPath(p.Config.Content, ob.Frame)), "`"+cell(ob.Animation.Target)+"`", token,
				againstToken(*ob.Animation.Duration, ob.Expected.Duration), againstToken(*ob.Animation.Delay, ob.Expected.Delay), curve, ob.Verdict)
		}
	}
	for _, f := range res.Report.Findings {
		switch f.Rule {
		case motiongate.CheckDuration, motiongate.CheckDelay, motiongate.CheckCurve:
			continue // the table's over rows say these
		}
		out("\n- %s", f.Message)
	}
	if len(res.Observations) == 0 || len(res.Report.Findings) > 0 {
		out("\n")
	}
}

// againstToken is a measured time beside the token's, in milliseconds.
func againstToken(measured, token float64) string {
	return fmt.Sprintf("%gms (token %gms)", math.Round(measured*100)/100, math.Round(token*100)/100)
}

// cell is text made safe for a Markdown table cell.
func cell(text string) string { return strings.ReplaceAll(text, "|", "\\|") }
