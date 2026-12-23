// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"fmt"
	"image/png"
	"io"
	"io/fs"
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
	"github.com/c65llc/gantry/internal/scaffold"
)

// DefaultFidelityOut is where gantry fidelity writes its side-by-sides.
const DefaultFidelityOut = ".gantry/fidelity"

// fidelityOpts are the flags of `fidelity`.
type fidelityOpts struct {
	fidelity.Options
	record bool
	// asText prints the report for a reader, not for gantry sweep.
	asText bool
	defectOpts
}

// defectOpts are the --file-defects flags of a gate command: fileDefects
// files an open defect of this class and severity, breaking these
// rulings, for each thing that drifted, unless one is open already.
type defectOpts struct {
	fileDefects     bool
	class, severity string
	rulings         []string
}

// readDefectOpts reads the --file-defects flags, or says why they are
// incomplete.
func readDefectOpts(inv *invocation) (defectOpts, string) {
	o := defectOpts{fileDefects: *inv.bools["file-defects"], class: inv.value("class"), severity: inv.value("severity")}
	for _, r := range *inv.lists["ruling"] {
		o.rulings = append(o.rulings, strings.TrimPrefix(r, "@ruling:"))
	}
	if o.fileDefects && (o.class == "" || o.severity == "") {
		return o, "--file-defects needs --class and --severity for the defects it files"
	}
	return o, ""
}

func runFidelity(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	o := fidelityOpts{Options: fidelity.Options{
		Gate: cmpOr(inv.value("gate"), "fidelity"), Pass: inv.value("pass"),
		Threshold: fidelity.DefaultThreshold, Areas: map[string]float64{},
		Out: path.Clean(cmpOr(inv.value("out"), DefaultFidelityOut)),
	}, record: *inv.bools["record"], asText: isRead(inv.stdout) && !*inv.bools["json"]}
	var why string
	if o.defectOpts, why = readDefectOpts(inv); why != "" {
		return inv.usageError("%s", why)
	}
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
		_, _ = fmt.Fprintf(stderr, "gantry: %s\n", p.NoPass(o.Pass))
		return ExitUsage
	}
	if !fs.ValidPath(o.Out) || o.Out == "." {
		_, _ = fmt.Fprintf(stderr, "gantry: --out %s must be a folder inside the project, written with /\n", o.Out)
		return ExitUsage
	}
	if o.fileDefects {
		// Checked before anything is compared or written: an unattended run
		// must not file defects that lint then rejects.
		if why := defectOptsProblem(p, o.defectOpts); why != "" {
			_, _ = fmt.Fprintf(stderr, "gantry: --file-defects: %s\n", why)
			return ExitUsage
		}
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
	if o.fileDefects {
		if code := fileDrift(fsys, p, res.Sides, o, stderr); code != ExitOK {
			return code
		}
	}
	writeGateReport(stdout, res.Report, o.asText)
	if len(res.Report.Findings) > 0 {
		return ExitFindings
	}
	return ExitOK
}

// fileDrift files one open defect for each screen with a capture over its
// threshold, citing @screen:<id> in its title and the screen's captures
// (and their side-by-sides, when recorded) as frames. A screen with an open
// defect that cites it already is left alone. Each filed defect is listed
// on stderr, since stdout is the gate report.
func fileDrift(fsys project.WriteFS, p *project.Project, sides []fidelity.Side, o fidelityOpts, stderr io.Writer) int {
	byScreen := map[string][]fidelity.Side{}
	for _, s := range sides {
		if s.Verdict == fidelity.Over {
			byScreen[s.Screen] = append(byScreen[s.Screen], s)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byScreen)) {
		ref := "@screen:" + id
		if open := openDefectCiting(p, ref); open != "" {
			_, _ = fmt.Fprintf(stderr, "%s already has open defect %s; not filed again\n", id, open)
			continue
		}
		var frames, platforms []string
		worst := 0.0
		for _, s := range byScreen[id] {
			frames = append(frames, s.Frame.ID)
			if o.record {
				frames = append(frames, s.Frame.ID+"-fidelity")
			}
			if !slices.Contains(platforms, s.Frame.Platform) {
				platforms = append(platforms, s.Frame.Platform)
			}
			worst = max(worst, s.Score.Max())
		}
		title := fmt.Sprintf("%s drifts from its comp in pass %s (score %.3f)", ref, o.Pass, worst)
		cur, code := loadForWrite(fsys, stderr)
		if cur == nil {
			return code
		}
		_, file, data, err := scaffold.NewDefect(cur, scaffold.DefectOpts{
			Title: title, Class: o.class, Severity: o.severity, Rulings: o.rulings, Platforms: platforms, Frames: frames,
		})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
			return ExitUsage
		}
		if _, code := writeAndReport(fsys, file, data, stderr, stderr); code != ExitOK {
			return code
		}
	}
	return ExitOK
}

// defectOptsProblem says why the defects --file-defects would file are not
// ones the project accepts, or "": the class and severity must be
// configured, and each needs a ruling that exists unless its class is
// unruled.
func defectOptsProblem(p *project.Project, o defectOpts) string {
	if len(p.Config.ClassOrder) == 0 {
		return "gantry.yaml defines no defect classes; add defects.classes, with the owes each class needs, before filing defects"
	}
	if !slices.Contains(p.Config.ClassOrder, o.class) {
		return fmt.Sprintf("class %s is not one of defects.classes in gantry.yaml (%s)", o.class, strings.Join(p.Config.ClassOrder, ", "))
	}
	if !slices.Contains(p.Config.Severities, o.severity) {
		return fmt.Sprintf("severity %s is not one of defects.severities in gantry.yaml (%s)", o.severity, strings.Join(p.Config.Severities, ", "))
	}
	if len(o.rulings) == 0 {
		if o.class == "unruled" {
			return "an unruled defect cites the stub ruling made for it: add a ruling with status proposed and pass --ruling @ruling:<id>"
		}
		return "a defect cites the ruling it breaks: pass --ruling @ruling:<id> (the screen's design ruling)"
	}
	stub := false
	for _, id := range o.rulings {
		r, ok := p.Rulings[id]
		if !ok {
			return fmt.Sprintf("no ruling %s", id)
		}
		if r.Status == "retired" || r.Status == "superseded" {
			return fmt.Sprintf("ruling %s is %s; cite the ruling that holds now", id, r.Status)
		}
		stub = stub || r.Status == "proposed"
	}
	if o.class == "unruled" && !stub {
		return "an unruled defect cites the stub ruling made for it: pass --ruling @ruling:<id> for a ruling with status proposed"
	}
	return ""
}

// openDefectCiting is the ID of an open defect whose title or body cites
// ref, or "".
func openDefectCiting(p *project.Project, ref string) string {
	cites := func(text string) bool {
		for i := 0; ; {
			at := strings.Index(text[i:], ref)
			if at < 0 {
				return false
			}
			end := i + at + len(ref)
			// A full stop that ends a sentence ends the ID too.
			if end == len(text) || !isRefChar(text[end]) || text[end] == '.' && (end+1 == len(text) || !isRefChar(text[end+1])) {
				return true
			}
			i = end
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.Defects)) {
		d := p.Defects[id]
		// fixed is still open: it waits on its owes being discharged.
		if (d.Status == "open" || d.Status == "fixed") && (cites(d.Title) || cites(string(d.Body))) {
			return id
		}
	}
	return ""
}

// isRefChar reports whether c can continue a screen ID.
func isRefChar(c byte) bool {
	return c == '.' || c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
