// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package motiongate is the motion gate: it holds every animation the
// traces of a pass measured to the Airframe transition token it should
// play, and reports each as within the tolerance, accepted by an
// amendment, or over. It reads through the project and never touches the
// OS.
package motiongate

import (
	"fmt"
	"io/fs"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/motion"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// The tolerances within which an animation matches its token: duration
// and delay in milliseconds (a frame at 60 Hz), and any cubic-bezier
// control point.
const (
	TimeTolerance  = 16.0
	CurveTolerance = 0.02
)

// The checks the gate reports, and the rules of its findings.
const (
	CheckDuration = "duration"
	CheckDelay    = "delay"
	CheckCurve    = "curve"
	RuleToken     = "token"
	RuleTraces    = "traces"
	RuleAccepts   = "accepts"
	RuleContract  = "contract"
)

// The verdicts on an animation.
const (
	Within   = "within"
	Accepted = "accepted"
	Over     = "over"
)

// How an animation was matched to its token.
const (
	ByName    = "named"   // the trace named the token
	ByNearest = "nearest" // the nearest transition token
)

// Options say what a run checks: the gate ID the report names and the
// pass whose traces it reads.
type Options struct {
	Gate, Pass string
}

// Drift is how far an observed animation is from its token: duration and
// delay in milliseconds, and the largest control-point difference, which
// counts only when Curved (a linear() or steps() easing has no curve to
// compare).
type Drift struct {
	Duration, Delay, Curve float64
	Curved                 bool
}

// Observation is one measured animation held to its token: the trace
// frame and the animation's index in it, the animation, the token and how
// it was matched, the value it was held to, its drift and verdict.
type Observation struct {
	Frame     records.Frame
	Index     int
	Animation motion.Animation
	Reduced   bool
	Token     string
	Match     string
	Expected  motion.Transition
	Drift     Drift
	Verdict   string
}

// Result is a run's gate report and every observation it judged.
type Result struct {
	Report       gate.Report
	Observations []Observation
}

// acceptance is the latest amendment that accepts a token's drift.
type acceptance struct {
	duration, delay, curve float64
	date, file, ruling     string
	summary                string
}

type runner struct {
	p       *project.Project
	c       motion.Contract
	o       Options
	rep     gate.Report
	obs     []Observation
	accept  map[string]acceptance
	nearest []string
	scanned map[string]int
	files   int
	// still is how many reduced-motion traces recorded no animation:
	// nothing moving is what reduced motion asks, so each is an item every
	// check examined and passed.
	still int
}

// Run checks every trace in the pass against the contract c. An
// animation over its tolerance is a finding unless an amendment accepts
// its drift for that token, which is then an exemption with the
// amendment's summary as the reason. A trace that cannot be read or
// parsed, an animation naming a token that is not a transition token, a
// pass with no traces and an amendment that accepts drift on a token the
// contract lacks are findings too.
//
// An animation that names no token is held to the nearest of the
// transition tokens the live rulings list in motion:, or of every
// transition token in the contract when no ruling lists any.
func Run(p *project.Project, c motion.Contract, o Options) Result {
	r := runner{p: p, c: c, o: o, scanned: map[string]int{}, files: 1}
	r.rep.Gate = o.Gate
	r.rep.Findings, r.rep.Exemptions = []gate.Finding{}, []gate.Exemption{}
	for _, why := range c.Problems {
		r.find("", RuleContract, "%s, so animations meant for that project were held to another's tokens; fix it, or pass --tokens", why)
	}
	r.accepted()
	r.candidates()
	r.check()
	r.rep.Checks = []gate.Check{
		{ID: CheckDuration, Scanned: r.scanned[CheckDuration]},
		{ID: CheckDelay, Scanned: r.scanned[CheckDelay]},
		{ID: CheckCurve, Scanned: r.scanned[CheckCurve]},
	}
	r.rep.Scanned.Items = len(r.obs) + r.still
	r.rep.Scanned.Files = r.files
	r.rep.Selftest = Selftest()
	return Result{Report: r.rep, Observations: r.obs}
}

func (r *runner) find(file, rule, format string, args ...any) {
	r.rep.Findings = append(r.rep.Findings, gate.Finding{File: file, Rule: rule, Message: fmt.Sprintf(format, args...)})
}

// accepted reads every amendment that accepts a token's drift, the
// latest by date (then by order) winning for each token.
func (r *runner) accepted() {
	r.accept = map[string]acceptance{}
	for _, id := range slices.Sorted(maps.Keys(r.p.Rulings)) {
		ru := r.p.Rulings[id]
		for _, a := range ru.Amendments {
			if a.Accepts == nil || a.Accepts.Token == "" {
				continue
			}
			tok := a.Accepts.Token
			if _, ok := r.c.Tokens[tok]; !ok {
				r.find(ru.File, RuleAccepts, "the amendment of %s accepts motion drift on %s, which is not a transition token in %s", a.Date, tok, r.c.File)
				continue
			}
			if cur, ok := r.accept[tok]; ok && cur.date > a.Date {
				continue
			}
			r.accept[tok] = acceptance{
				duration: orTolerance(a.Accepts.Duration, TimeTolerance), delay: orTolerance(a.Accepts.Delay, TimeTolerance),
				curve: orTolerance(a.Accepts.Curve, CurveTolerance), date: a.Date, file: ru.File, ruling: ru.ID, summary: a.Summary,
			}
		}
	}
}

// orTolerance is the accepted drift v, never less than the gate's own.
func orTolerance(v *float64, tolerance float64) float64 {
	if v == nil {
		return tolerance
	}
	return math.Max(*v, tolerance)
}

// candidates is the tokens an unnamed animation may be matched to: those
// live rulings list in motion: that the contract has, or every token.
func (r *runner) candidates() {
	seen := map[string]bool{}
	for _, ru := range r.p.Rulings {
		if ru.Status == "retired" || ru.Status == "superseded" {
			continue
		}
		for _, t := range ru.Motion {
			if _, ok := r.c.Tokens[t]; ok {
				seen[t] = true
			}
		}
	}
	r.nearest = slices.Sorted(maps.Keys(seen))
	if len(r.nearest) == 0 {
		r.nearest = r.c.Names()
	}
}

func (r *runner) check() {
	var traces []records.Frame
	for _, f := range r.p.Manifest.Frames {
		if f.Pass == r.o.Pass && evidence.KindOf(f) == evidence.KindTrace {
			traces = append(traces, f)
		}
	}
	if len(traces) == 0 {
		r.find(r.p.Manifest.File, RuleTraces, "pass %s has no traces; record one with gantry evidence add <file> --kind trace --pass %s", r.o.Pass, r.o.Pass)
		return
	}
	for _, f := range traces {
		r.trace(f)
	}
}

// trace judges every animation of the trace frame f.
func (r *runner) trace(f records.Frame) {
	blob := evidence.BlobPath(r.p.Config.Content, f)
	data, err := fs.ReadFile(r.p.FS, blob)
	switch {
	case err != nil:
		r.find(blob, RuleTraces, "trace %s cannot be read: %v", f.ID, err)
		return
	case isPointer(data):
		r.find(blob, RuleTraces, "trace %s is not pulled; run gantry evidence pull --pass %s", f.ID, r.o.Pass)
		return
	}
	t, err := motion.ParseTrace(data)
	if err != nil {
		r.find(blob, RuleTraces, "trace %s is %v", f.ID, err)
		return
	}
	r.files++
	if len(t.Animations) == 0 && t.ReducedMotion {
		r.still++
		for _, c := range []string{CheckDuration, CheckDelay, CheckCurve} {
			r.scanned[c]++
		}
	}
	for i, a := range t.Animations {
		r.animation(f, blob, i, a, t.ReducedMotion)
	}
}

// animation holds one animation to its token.
func (r *runner) animation(f records.Frame, blob string, i int, a motion.Animation, reduced bool) {
	easing, _ := motion.ParseEasing(a.Easing) // ParseTrace checked it
	what := fmt.Sprintf("trace %s animation %d (%s)", f.ID, i, a.Target)
	o := Observation{Frame: f, Index: i, Animation: a, Reduced: reduced, Token: a.Token, Match: ByName}
	switch {
	case a.Token != "":
		tok, ok := r.c.Tokens[a.Token]
		if !ok {
			r.find(blob, RuleToken, "%s names token %s, which is not a transition token in %s", what, a.Token, r.c.File)
			return
		}
		o.Expected = tok.For(reduced)
	case len(r.nearest) == 0:
		r.find(blob, RuleToken, "%s names no token, and %s has no transition tokens to hold it to", what, r.c.File)
		return
	default:
		o.Match = ByNearest
		o.Token, o.Expected = r.closest(a, easing, reduced)
	}
	o.Drift = drift(a, easing, o.Expected)
	// The curve check examines every easing: a linear() or steps() one is
	// examined and found to have no curve the version 1 contract can hold
	// it to, which its verdict says.
	r.scanned[CheckDuration]++
	r.scanned[CheckDelay]++
	r.scanned[CheckCurve]++
	o.Verdict = r.judge(blob, what, o)
	r.obs = append(r.obs, o)
}

// closest is the candidate token nearest to a, by the sum of its drifts
// each over its tolerance; ties go to the first name.
func (r *runner) closest(a motion.Animation, e motion.Easing, reduced bool) (string, motion.Transition) {
	best, bestScore := "", math.Inf(1)
	var bestValue motion.Transition
	for _, name := range r.nearest {
		v := r.c.Tokens[name].For(reduced)
		d := drift(a, e, v)
		score := d.Duration/TimeTolerance + d.Delay/TimeTolerance
		if d.Curved {
			score += d.Curve / CurveTolerance
		}
		if score < bestScore {
			best, bestScore, bestValue = name, score, v
		}
	}
	return best, bestValue
}

// drift is how far a is from v.
func drift(a motion.Animation, e motion.Easing, v motion.Transition) Drift {
	d := Drift{Duration: math.Abs(*a.Duration - v.Duration), Delay: math.Abs(*a.Delay - v.Delay), Curved: e.Curve}
	if e.Curve {
		for k := range 4 {
			d.Curve = math.Max(d.Curve, math.Abs(e.Bezier[k]-v.Curve[k]))
		}
	}
	return d
}

// over reports which dimensions of d exceed the limits, worst first by
// how many times its limit it is.
func over(d Drift, duration, delay, curve float64) []string {
	type part struct {
		name  string
		ratio float64
	}
	var parts []part
	if d.Duration > duration {
		parts = append(parts, part{CheckDuration, d.Duration / duration})
	}
	if d.Delay > delay {
		parts = append(parts, part{CheckDelay, d.Delay / delay})
	}
	if d.Curved && d.Curve > curve {
		parts = append(parts, part{CheckCurve, d.Curve / curve})
	}
	slices.SortStableFunc(parts, func(a, b part) int {
		switch {
		case a.ratio > b.ratio:
			return -1
		case a.ratio < b.ratio:
			return 1
		}
		return 0
	})
	names := make([]string, len(parts))
	for i, p := range parts {
		names[i] = p.name
	}
	return names
}

// judge is o's verdict, adding its finding or exemption.
func (r *runner) judge(blob, what string, o Observation) string {
	bad := over(o.Drift, TimeTolerance, TimeTolerance, CurveTolerance)
	if len(bad) == 0 {
		return Within
	}
	desc := describe(what, o)
	acc, ok := r.accept[o.Token]
	if ok && len(over(o.Drift, acc.duration, acc.delay, acc.curve)) == 0 {
		r.rep.Exemptions = append(r.rep.Exemptions, gate.Exemption{
			File: acc.file, Marker: fmt.Sprintf("accepts %s drift (%s)", o.Token, acc.date), Reason: acc.summary,
		})
		return Accepted
	}
	if ok {
		r.find(blob, bad[0], "%s, more than the amendment of %s to %s accepts (duration %s, delay %s, curve %.3f)",
			desc, acc.date, acc.ruling, ms(acc.duration), ms(acc.delay), acc.curve)
		return Over
	}
	r.find(blob, bad[0], "%s, over the tolerance (%s, %.2f on the curve); fix the animation, or accept the drift with gantry amend <ruling> --summary \"<why>\" --replaces none --accepts-token %s%s",
		desc, ms(TimeTolerance), CurveTolerance, o.Token, acceptFlags(o.Drift))
	return Over
}

// describe says what o is, what it was held to and how far it drifts.
func describe(what string, o Observation) string {
	held := "token " + o.Token
	if o.Match == ByNearest {
		held = "the nearest token, " + o.Token
	}
	if o.Reduced {
		held += " (reduced motion)"
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("duration %s against %s", ms(*o.Animation.Duration), ms(o.Expected.Duration)))
	parts = append(parts, fmt.Sprintf("delay %s against %s", ms(*o.Animation.Delay), ms(o.Expected.Delay)))
	if o.Drift.Curved {
		parts = append(parts, fmt.Sprintf("easing %s against cubic-bezier(%s), %.3f apart", o.Animation.Easing, curve(o.Expected.Curve), o.Drift.Curve))
	} else {
		parts = append(parts, fmt.Sprintf("easing %s not compared", o.Animation.Easing))
	}
	return fmt.Sprintf("%s, held to %s, drifts: %s", what, held, strings.Join(parts, "; "))
}

// acceptFlags are the amend flags that would accept d: one for each
// dimension over the tolerance, rounded up.
func acceptFlags(d Drift) string {
	s := ""
	for _, name := range over(d, TimeTolerance, TimeTolerance, CurveTolerance) {
		switch name {
		case CheckDuration:
			s += fmt.Sprintf(" --duration %g", math.Ceil(d.Duration))
		case CheckDelay:
			s += fmt.Sprintf(" --delay %g", math.Ceil(d.Delay))
		default:
			s += fmt.Sprintf(" --curve %g", math.Ceil(d.Curve*100)/100)
		}
	}
	return s
}

func ms(v float64) string { return fmt.Sprintf("%gms", math.Round(v*100)/100) }

func curve(c [4]float64) string {
	return fmt.Sprintf("%g, %g, %g, %g", c[0], c[1], c[2], c[3])
}

// isPointer reports whether data is a Git LFS pointer, not the blob.
func isPointer(data []byte) bool {
	_, ok := evidence.ParsePointer(data)
	return ok
}
