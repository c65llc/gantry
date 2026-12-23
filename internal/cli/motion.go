// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/motion"
	"github.com/c65llc/gantry/internal/motiongate"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/scaffold"
)

// motionOpts are the flags of `motion`.
type motionOpts struct {
	motiongate.Options
	// tokens is the token contract to read instead of the one each Airframe
	// project's airframe.yaml names.
	tokens string
	// asText prints the report for a reader, not for gantry sweep.
	asText bool
	defectOpts
}

// runMotionHelper prints the web trace helper, or its declarations.
func runMotionHelper(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	text := motion.Helper
	if *inv.bools["types"] {
		text = motion.HelperTypes
	}
	_, _ = io.WriteString(inv.stdout, text)
	return ExitOK
}

func runMotion(inv *invocation) int {
	if !inv.noArgs() {
		return ExitUsage
	}
	o := motionOpts{Options: motiongate.Options{Gate: cmpOr(inv.value("gate"), "motion"), Pass: inv.value("pass")}, tokens: inv.value("tokens"), asText: isRead(inv.stdout) && !*inv.bools["json"]}
	var why string
	if o.defectOpts, why = readDefectOpts(inv); why != "" {
		return inv.usageError("%s", why)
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
	return checkMotion(dir, o, inv.stdout, inv.stderr)
}

// checkMotion holds the pass's traces to the token contract and prints
// the gate report. It returns 1 when the report has findings, and 2 when
// the project does not load, the pass does not exist, the contract cannot
// be read or a defect cannot be filed.
func checkMotion(fsys project.WriteFS, o motionOpts, stdout, stderr io.Writer) int {
	p, code := loadForEvidence(fsys, stderr)
	if p == nil {
		return code
	}
	if o.Pass == "" {
		ids := slices.Sorted(maps.Keys(p.Passes))
		if len(ids) == 0 {
			_, _ = fmt.Fprintln(stderr, "gantry: the project has no passes; record traces in one with gantry evidence add --kind trace --pass")
			return ExitUsage
		}
		o.Pass = ids[len(ids)-1]
	}
	if _, ok := p.Passes[o.Pass]; !ok {
		_, _ = fmt.Fprintf(stderr, "gantry: %s\n", p.NoPass(o.Pass))
		return ExitUsage
	}
	if o.fileDefects {
		if why := defectOptsProblem(p, o.defectOpts); why != "" {
			_, _ = fmt.Fprintf(stderr, "gantry: --file-defects: %s\n", why)
			return ExitUsage
		}
	}
	c, err := loadContract(p, o.tokens)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		return ExitUsage
	}
	res := motiongate.Run(p, c, o.Options)
	if o.fileDefects {
		if code := fileMotionDrift(fsys, p, res.Observations, o, stderr); code != ExitOK {
			return code
		}
	}
	writeGateReport(stdout, res.Report, o.asText)
	if len(res.Report.Findings) > 0 {
		return ExitFindings
	}
	return ExitOK
}

// loadContract reads the token contract: the file tokens names, or else
// the contract of each Airframe project gantry.yaml names (the root's
// alone by default), their transition tokens together.
func loadContract(p *project.Project, tokens string) (motion.Contract, error) {
	if tokens != "" {
		name := path.Clean(tokens)
		if !fs.ValidPath(name) || name == "." {
			return motion.Contract{}, fmt.Errorf("--tokens %s must be a file inside the project, written with /", tokens)
		}
		return readContract(p, name)
	}
	merged := motion.Contract{Tokens: map[string]motion.Token{}}
	var files, problems []string
	for _, root := range p.Config.AirframeRoots() {
		name, err := motion.LocateContract(p.FS, root)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		c, err := readContract(p, name)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		files = append(files, c.File)
		for k, v := range c.Tokens {
			if _, ok := merged.Tokens[k]; !ok {
				merged.Tokens[k] = v
			}
		}
	}
	if len(files) == 0 {
		return motion.Contract{}, fmt.Errorf("no token contract to hold traces to (%s); run airframe build, or pass --tokens <tokens.json>", strings.Join(problems, "; "))
	}
	merged.File = strings.Join(files, " and ")
	merged.Problems = problems
	return merged, nil
}

func readContract(p *project.Project, name string) (motion.Contract, error) {
	data, err := fs.ReadFile(p.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return motion.Contract{}, fmt.Errorf("there is no token contract at %s; run airframe build", name)
	}
	if err != nil {
		return motion.Contract{}, err
	}
	return motion.ParseContract(name, data)
}

// fileMotionDrift files one open defect for each token with an animation
// over its tolerance, citing @token:<name> in its title and the traces
// that measured it as frames. A token with an open defect that cites it
// already is left alone. Each filed defect is listed on stderr, since
// stdout is the gate report.
func fileMotionDrift(fsys project.WriteFS, p *project.Project, obs []motiongate.Observation, o motionOpts, stderr io.Writer) int {
	byToken := map[string][]motiongate.Observation{}
	for _, ob := range obs {
		if ob.Verdict == motiongate.Over {
			byToken[ob.Token] = append(byToken[ob.Token], ob)
		}
	}
	for _, tok := range slices.Sorted(maps.Keys(byToken)) {
		ref := "@token:" + tok
		if open := openDefectCiting(p, ref); open != "" {
			_, _ = fmt.Fprintf(stderr, "%s already has open defect %s; not filed again\n", tok, open)
			continue
		}
		var frames, platforms []string
		for _, ob := range byToken[tok] {
			if !slices.Contains(frames, ob.Frame.ID) {
				frames = append(frames, ob.Frame.ID)
			}
			if !slices.Contains(platforms, ob.Frame.Platform) {
				platforms = append(platforms, ob.Frame.Platform)
			}
		}
		n := len(byToken[tok])
		noun := "animations"
		if n == 1 {
			noun = "animation"
		}
		title := fmt.Sprintf("%s plays off its token in pass %s (%d %s over tolerance)", ref, o.Pass, n, noun)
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
