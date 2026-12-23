// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/capture"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// addInput is one file given to `evidence add`: its name as typed, and its
// bytes.
type addInput struct {
	name string
	data []byte
}

// addOpts are the flags of `evidence add`.
type addOpts struct{ platform, appearance, pass, device, app, label, note, kind string }

// headFunc reports the commit the frames are captured at, as hostexec.Head.
type headFunc = capture.HeadFunc

func runEvidenceAdd(inv *invocation) int {
	if len(inv.args) == 0 {
		return inv.usageError("evidence add takes one or more files")
	}
	o := addOpts{
		platform: inv.value("platform"), appearance: inv.value("appearance"), pass: inv.value("pass"),
		device: inv.value("device"), app: inv.value("app"), label: inv.value("label"), note: inv.value("note"),
		kind: inv.value("kind"),
	}
	if o.platform == "" || o.appearance == "" {
		return inv.usageError("--platform and --appearance are required")
	}
	if o.label != "" && len(inv.args) > 1 {
		return inv.usageError("--label names one frame; it cannot be given with %d files", len(inv.args))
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
	inputs, bad := readInputs(inv.args)
	return addEvidence(dir, func() (string, bool, error) { return hostexec.Head(root) }, inputs, bad, o, inv.stdout, inv.stderr)
}

// readInputs reads every file; a file that cannot be read is returned as a
// problem to report, not a reason to stop reading the others.
func readInputs(names []string) ([]addInput, []string) {
	var inputs []addInput
	var bad []string
	for _, name := range names {
		data, err := readFile(name)
		if err != nil {
			bad = append(bad, fmt.Sprintf("cannot read %s: %v", name, err))
			continue
		}
		inputs = append(inputs, addInput{name, data})
	}
	return inputs, bad
}

// readFile reads the file name, relative to the working directory.
func readFile(name string) ([]byte, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	d, err := osfs.Open(filepath.Dir(abs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = d.Close() }()
	return fs.ReadFile(d, filepath.Base(abs))
}

// addEvidence records each input as a frame through capture.Add and says
// what to commit. Everything is checked before anything is written: an
// unknown platform, appearance, pass or app, a label that is not kebab-case
// or is taken, or an unreadable file (bad) is reported on stderr, writes
// nothing and returns 1. A project that does not load is 1, and a write
// that fails is 2.
func addEvidence(fsys project.WriteFS, head headFunc, inputs []addInput, bad []string, o addOpts, stdout, stderr io.Writer) int {
	opts := capture.Options{
		Platform: o.platform, Appearance: o.appearance, Pass: o.pass,
		Device: o.device, App: o.app, Label: o.label, Note: o.note, Kind: o.kind,
	}
	in := make([]capture.Input, len(inputs))
	for i, x := range inputs {
		in[i] = capture.Input{Name: x.name, Data: x.data}
	}
	var res capture.Result
	var err error
	if len(bad) > 0 {
		var problems []capture.Problem
		if problems, err = capture.Check(fsys, in, opts); err == nil {
			err = &capture.InvalidError{Problems: problems}
		}
	} else {
		res, err = capture.Add(fsys, head, in, opts)
	}
	var invalid *capture.InvalidError
	switch {
	case errors.Is(err, capture.ErrNotLoaded):
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	case errors.As(err, &invalid):
		for _, b := range bad {
			_, _ = fmt.Fprintf(stderr, "gantry: %s\n", b)
		}
		for _, pr := range invalid.Problems {
			_, _ = fmt.Fprintf(stderr, "gantry: %s\n", pr)
		}
		return ExitFindings
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	return printEvidenceResult(res, stdout, stderr)
}

// printEvidenceResult reports the recorded frames and existing storage advice.
func printEvidenceResult(res capture.Result, stdout, stderr io.Writer) int {
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(stderr, "gantry: %s\n", w)
	}
	for _, f := range res.Frames {
		_, _ = fmt.Fprintf(stdout, "added %s (%s, %dx%d)\n", f.ID, f.SHA256[:12], f.Width, f.Height)
	}
	blobDir := path.Join(path.Dir(res.Manifest), "blobs")
	switch {
	case res.Tracked && res.WroteBlobs:
		_, _ = fmt.Fprintf(stdout, "git add %s and the new blobs under %s; Git LFS stores the blobs\n", res.Manifest, blobDir)
	case res.Tracked:
		_, _ = fmt.Fprintf(stdout, "git add %s; every blob was already stored\n", res.Manifest)
	default:
		_, _ = fmt.Fprintf(stdout, "git add %s and the new blobs under %s\n", res.Manifest, blobDir)
	}
	return ExitOK
}

// selected is p's frames that belong to pass, or all of them when pass is
// empty, each with its index in the manifest. A pass that does not exist
// is an error.
func selected(p *project.Project, pass string) ([]indexed, error) {
	if _, ok := p.Passes[pass]; pass != "" && !ok {
		return nil, errors.New(p.NoPass(pass))
	}
	var out []indexed
	for i, f := range p.Manifest.Frames {
		if pass == "" || f.Pass == pass {
			out = append(out, indexed{i, f})
		}
	}
	return out, nil
}

type indexed struct {
	i int
	f records.Frame
}

// loadForEvidence loads the project in fsys for a read-only evidence
// command. A nil project has been reported, and its exit status is returned.
func loadForEvidence(fsys fs.FS, stderr io.Writer) (*project.Project, int) {
	p, ds, err := project.Load(fsys)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return nil, ExitUsage
	case p == nil:
		_, _ = fmt.Fprintln(stderr, "gantry: gantry.yaml does not load; run gantry lint")
		return nil, ExitFindings
	}
	// A manifest that does not load leaves no frames; reading it as empty
	// would pass for clean.
	manifest := path.Join(path.Clean(p.Config.Content), "evidence", "manifest.yaml")
	for _, d := range ds {
		if d.File == manifest {
			_, _ = fmt.Fprintf(stderr, "gantry: %s does not load (%s); fix it with gantry lint first\n", d.File, d.Message)
			return nil, ExitFindings
		}
	}
	return p, ExitOK
}

func runEvidenceLs(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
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
	return listEvidence(dir, inv.value("pass"), *inv.bools["json"], inv.stdout, inv.stderr)
}

// listEvidence prints one line per frame (of pass, if given): id, state,
// platform/appearance, pass and size; or, with asJSON, an array of frames.
func listEvidence(fsys fs.FS, pass string, asJSON bool, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	sel, err := selected(p, pass)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	frames := make([]core.Frame, 0, len(sel))
	for _, x := range sel {
		state, _, err := evidence.Inspect(p.FS, evidence.BlobPath(p.Config.Content, x.f))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: frame %s: %v\n", x.f.ID, err)
			return ExitUsage
		}
		f := x.f
		frame := core.Frame{
			ID: f.ID, SHA256: f.SHA256, MIME: f.MIME, Kind: evidence.KindOf(f), Platform: f.Platform, Device: f.Device,
			Appearance: f.Appearance, App: f.App, Pass: f.Pass, Commit: f.Commit, Note: f.Note,
			Bytes: f.Bytes, Width: f.Width, Height: f.Height, Dirty: f.Dirty, State: string(state), Source: f.Source,
		}
		if f.Figma != nil {
			provenance := core.FigmaProvenance(*f.Figma)
			frame.Figma = &provenance
		}
		frames = append(frames, frame)
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(frames); err != nil { //nolint:gosec // G117: "pass" is a design pass, not a secret
			_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
			return ExitUsage
		}
		return ExitOK
	}
	for _, f := range frames {
		location := f.Platform + "/" + f.Appearance
		if f.Figma != nil {
			location = fmt.Sprintf("figma:%s/%s@%s", f.Figma.File, f.Figma.Node, f.Figma.Version)
			if f.Appearance != "" {
				location += "/" + f.Appearance
			}
		}
		_, _ = fmt.Fprintf(stdout, "%s  %s  %s  %s  %dx%d\n", f.ID, f.State, location, cmp.Or(f.Pass, "-"), f.Width, f.Height)
	}
	return ExitOK
}

func runEvidenceVerify(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	form, status := inv.reportForm()
	if status != ExitOK {
		return status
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
	return verifyEvidence(dir, inv.value("pass"), form, inv.stdout, inv.stderr)
}

// verifyEvidence re-hashes every pulled frame (of pass, if given) and
// compares hash and size with the manifest; checks each pointer as lint
// does, without hashing; and reports a missing blob. The report goes
// through the lint reporters in form, with a tally row named verify. It
// returns 1 on any finding.
func verifyEvidence(fsys fs.FS, pass, form string, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	sel, err := selected(p, pass)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	lines := map[string]int{}
	if root, _ := yamlschema.Decode(p.Manifest.File, p.Sources[p.Manifest.File]); root != nil {
		lines = yamlschema.Lines(root)
	}
	var found []diag.Diagnostic
	report := func(x indexed, rule, msg string) {
		at := fmt.Sprintf("frames[%d]", x.i)
		found = append(found, diag.Diagnostic{
			Rule: rule, Severity: diag.Error, File: p.Manifest.File, Path: at, Line: lines[at],
			Message: fmt.Sprintf("frame %s: %s", x.f.ID, msg), Docs: diag.DocsURL(rule),
		})
	}
	// A blob-missing finding reads as lint's does.
	missing := func(x indexed, blob string) {
		at := fmt.Sprintf("frames[%d]", x.i)
		found = append(found, diag.Diagnostic{
			Rule: "evidence-blob-missing", Severity: diag.Error, File: p.Manifest.File, Path: at, Line: lines[at],
			Message: evidence.BlobMissingMessage(x.f.ID, blob), Docs: diag.DocsURL("evidence-blob-missing"),
		})
	}
	pulled := 0
	var notPulled []string
	for _, x := range sel {
		blob := evidence.BlobPath(p.Config.Content, x.f)
		state, ptr, err := evidence.Inspect(p.FS, blob)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: frame %s: cannot read %s: %v\n", x.f.ID, blob, err)
			return ExitUsage
		}
		switch state {
		case evidence.Missing:
			missing(x, blob)
		case evidence.NotPulled:
			notPulled = append(notPulled, x.f.ID)
			if why := ptr.Mismatches(x.f.SHA256, x.f.Bytes); len(why) > 0 {
				report(x, "evidence-hash-mismatch", strings.Join(why, "; "))
			}
		default:
			pulled++
			sha, n, err := hashFile(p.FS, blob)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				missing(x, blob)
			case err != nil:
				_, _ = fmt.Fprintf(stderr, "gantry: frame %s: cannot read %s: %v\n", x.f.ID, blob, err)
				return ExitUsage
			case sha != x.f.SHA256 || n != x.f.Bytes:
				report(x, "evidence-hash-mismatch", fmt.Sprintf("%s has sha256 %s and %d bytes, and the manifest says %s and %d", blob, sha, n, x.f.SHA256, x.f.Bytes))
			}
		}
	}
	errs := len(found)
	infos, warns := 0, 0
	// lint.rules sets this rule's severity here as it does in lint; off
	// drops the finding, and the summary line still counts the frames.
	if sev := lint.RuleSeverity(p, "evidence-not-pulled"); len(notPulled) > 0 && sev != diag.Off {
		// A frame verify could not hash is never reported clean.
		found = append(found, diag.Diagnostic{
			Rule: "evidence-not-pulled", Severity: sev, File: p.Manifest.File, Path: "frames", Line: lines["frames"],
			Message: evidence.NotPulledMessage(notPulled), Docs: diag.DocsURL("evidence-not-pulled"),
		})
		switch sev {
		case diag.Error:
			errs++
		case diag.Warn:
			warns = 1
		case diag.Info:
			infos = 1
		}
	}
	diag.Sort(found)
	tally := []diag.TallyRow{{Rung: diag.RungEvidence, Rule: "verify", Examined: len(sel), Findings: errs}}
	writeReport(stdout, form, found, tally, errs, warns, infos)
	if form == "text" {
		_, _ = fmt.Fprintf(stdout, "verified %d pulled, %d not pulled\n", pulled, len(notPulled))
	}
	if errs > 0 {
		return ExitFindings
	}
	return ExitOK
}

// hashFile returns the SHA-256 and size of the file name in fsys.
func hashFile(fsys fs.FS, name string) (string, int64, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	return evidence.Hash(f)
}

// pullFunc fetches the blobs at the repository-root-relative paths.
type pullFunc func(include []string) error

func runEvidencePull(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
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
	prefix := func() (string, error) { return hostexec.Prefix(root) }
	pull := func(include []string) error { return hostexec.LFSPull(root, include) }
	return pullEvidence(dir, inv.value("pass"), prefix, pull, inv.stdout, inv.stderr)
}

// pullEvidence fetches the blobs of the frames (of pass, if given) that are
// still LFS pointers, naming exactly their paths, relative to the
// repository root (prefix is the project's path inside it). With none, it
// says so and does not call pull. Git failing is 2; git-lfs missing is 2
// and names git lfs install.
func pullEvidence(fsys fs.FS, pass string, prefix func() (string, error), pull pullFunc, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	sel, err := selected(p, pass)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitFindings
	}
	var blobs []string
	var asked []indexed
	seen := map[string]bool{}
	for _, x := range sel {
		blob := evidence.BlobPath(p.Config.Content, x.f)
		state, _, err := evidence.Inspect(p.FS, blob)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: frame %s: %v\n", x.f.ID, err)
			return ExitUsage
		}
		if state != evidence.NotPulled {
			continue
		}
		asked = append(asked, x)
		if !seen[blob] {
			seen[blob] = true
			blobs = append(blobs, blob)
		}
	}
	if len(blobs) == 0 {
		_, _ = fmt.Fprintln(stdout, "nothing to pull")
		return ExitOK
	}
	pre, err := prefix()
	if err != nil && !errors.Is(err, hostexec.ErrNotWorkTree) {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gantry: not a git work tree; there is nothing to pull from")
		return ExitUsage
	}
	include := make([]string, len(blobs))
	for i, b := range blobs {
		include[i] = path.Join(pre, b)
	}
	switch err := pull(include); {
	case errors.Is(err, hostexec.ErrNoLFS):
		_, _ = fmt.Fprintln(stderr, "gantry: git-lfs is not installed; install it and run git lfs install")
		return ExitUsage
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	// Git can succeed and still leave a pointer (an exclude, a missing
	// object), so look again before saying what came down.
	var still []string
	for _, x := range asked {
		state, _, err := evidence.Inspect(p.FS, evidence.BlobPath(p.Config.Content, x.f))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "gantry: frame %s: %v\n", x.f.ID, err)
			return ExitUsage
		}
		if state == evidence.NotPulled {
			still = append(still, x.f.ID)
		}
	}
	_, _ = fmt.Fprintf(stdout, "pulled %s\n", plural(len(asked)-len(still), "frame"))
	if len(still) > 0 {
		_, _ = fmt.Fprintf(stderr, "gantry: git lfs pull succeeded but %s\n", strings.Replace(evidence.NotPulledMessage(still), "; run gantry evidence pull", "; check lfs.fetchexclude, the LFS remote and git lfs env", 1))
		return ExitFindings
	}
	return ExitOK
}
