// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// assertionsRules are the assertions rung's rules: does the test, gate check
// or function a ruling names still exist.
var assertionsRules = []Rule{
	correctness(diag.RungAssertions, "ruling-assertion-missing", "A ruling with status ruled has no assertions.", ruleAssertionMissing),
	correctness(diag.RungAssertions, "assertion-unresolved", "An assertion names a test that is not in its platform's test globs, a gate check the gate does not declare, or core when gantry.yaml configures no core tests.", ruleAssertionUnresolved),
	{
		ID: "cell-unasserted", Rung: diag.RungAssertions, Default: diag.Warn, Run: ruleCellUnasserted,
		Summary: "A ruled ruling has an answer for a platform (not n/a) and no assertion on that platform.",
	},
	{
		ID: "interaction-unasserted", Rung: diag.RungAssertions, Default: diag.Info, Run: ruleInteractionUnasserted,
		Summary: "A shipped Starboard region lists on: interactions (a swipe, a key, a long press) and no live ruling cites it as @screen:<id>#<region>.",
	},
	{
		ID: "test-globs-empty", Rung: diag.RungAssertions, Default: diag.Info, Run: ruleTestGlobsEmpty,
		Summary: "A test glob in gantry.yaml matches no file, so an assertion on that platform cannot resolve.",
	},
}

// skipNoSymbols is why the rules that need the test-symbol index do not run
// when the caller built none.
const skipNoSymbols = "no test-symbol index"

// ruleAssertionMissing reports each ruled ruling that lists no assertion. A
// proposed stub owes none.
func ruleAssertionMissing(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range ownRulings(p) {
		if r.Status != "ruled" {
			continue
		}
		examined++
		if len(r.Assertions) == 0 {
			line, ok := r.Lines["assertions"]
			if !ok {
				line = r.Lines["id"]
			}
			out = append(out, finding("ruling-assertion-missing", r.File, "assertions", line,
				"a ruled ruling needs an assertion: the test, gate check or function that holds it"))
		}
	}
	return out, examined
}

// ruleCellUnasserted warns, for each ruled ruling, of a cell that is not n/a
// on a platform that none of the ruling's assertions (its own or an
// amendment's) names. A base ruling's cells are checked on this project's
// platforms, but the ones extends.exempt lists.
func ruleCellUnasserted(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range sortedRulings(p) {
		if r.Status != "ruled" {
			continue
		}
		asserted := map[string]bool{}
		for _, a := range allAssertions(r) {
			asserted[a.Platform] = true
		}
		for _, pf := range slices.Sorted(maps.Keys(r.Cells)) {
			if !followed(p, r, pf) {
				continue
			}
			examined++
			if cellIsNA(r.Cells[pf]) || asserted[pf] {
				continue
			}
			at := "cells." + pf
			line, ok := r.Lines[at]
			if !ok {
				line = r.Lines["cells"]
			}
			out = append(out, finding("cell-unasserted", r.File, at, line,
				fmt.Sprintf("the %s cell has an answer and no assertion names platform %s", pf, pf)))
		}
	}
	return out, examined
}

// followed reports whether the project follows ruling r on platform pf:
// always for its own rulings; for a base ruling, when pf is one of the
// project's platforms (or core) and extends.exempt does not exempt it.
func followed(p *project.Project, r *records.Ruling, pf string) bool {
	if !project.IsBase(r) {
		return true
	}
	if _, ok := p.Config.Platforms[pf]; !ok && pf != "core" {
		return false
	}
	return !p.Exempted(r, pf)
}

// cellIsNA reports whether a cell answers n/a everywhere: its default is n/a
// and no app overrides it.
func cellIsNA(c records.Cell) bool {
	if !strings.HasPrefix(c.Default, "n/a") {
		return false
	}
	for _, v := range c.Apps {
		if !strings.HasPrefix(v, "n/a") {
			return false
		}
	}
	return true
}

// allAssertions is a ruling's assertions followed by each amendment's.
func allAssertions(r *records.Ruling) []records.Assertion {
	out := slices.Clone(r.Assertions)
	for _, am := range r.Amendments {
		out = append(out, am.Assertions...)
	}
	return out
}

// ruleAssertionUnresolved checks every assertion of every ruling, whatever
// its status, and of every amendment, against the test-symbol index and the
// gates in gantry.yaml. A ui-test, unit-test or geometry-fn must be in the
// index of its own platform: a test that exists only under another
// platform's globs does not count. An assertion of an unknown kind is
// schema-invalid's, so it is not examined here. A base ruling's assertions
// must resolve in this project's own test files, on the platforms it
// follows the ruling on (followed). In a base (base: true), which has no
// tests or gates of its own, an assertion is checked for its shape only:
// the apps that extend the base resolve it against theirs.
func ruleAssertionUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range sortedRulings(p) {
		check := func(at string, a records.Assertion) {
			if a.Kind != "gate-check" && !followed(p, r, a.Platform) {
				return
			}
			if project.IsBase(r) && p.Exempted(r, "") {
				return
			}
			msg, ok := unresolvedAssertion(p, ctx, a)
			if !ok {
				return
			}
			examined++
			if msg != "" && project.IsBase(r) {
				msg = fmt.Sprintf("base ruling %s: %s; this project follows base %q, so its own tests must hold the ruling (or extends.exempt says why not)", r.ID, msg, r.Base)
			}
			if msg != "" {
				out = append(out, finding("assertion-unresolved", r.File, at, r.Lines[at], msg))
			}
		}
		for i, a := range r.Assertions {
			check(fmt.Sprintf("assertions[%d]", i), a)
		}
		for n, am := range r.Amendments {
			for i, a := range am.Assertions {
				check(fmt.Sprintf("amendments[%d].assertions[%d]", n, i), a)
			}
		}
	}
	return out, examined
}

// baseNote is assertion-unresolved's tally note in a base (base: true).
const baseNote = "base: true; checked for shape only, resolved by the apps that extend this base"

// unresolvedAssertion is why a does not resolve, or "" when it does. ok is
// false for a kind that is not examined: an unknown kind is schema-invalid's.
// A defect's assertion owe resolves the same way as a ruling's assertion.
// In a base, a test-like assertion resolves when it names one of the
// base's platforms or core, and a gate-check when its ref is
// <gate>#<check>.
func unresolvedAssertion(p *project.Project, ctx *Context, a records.Assertion) (msg string, ok bool) {
	switch a.Kind {
	case "ui-test", "unit-test", "geometry-fn":
		return unresolvedTest(p, ctx, a), true
	case "gate-check":
		return unresolvedGateCheck(p, a), true
	}
	return "", false
}

// unresolvedTest is why a test-like assertion does not resolve, or "".
func unresolvedTest(p *project.Project, ctx *Context, a records.Assertion) string {
	var tests []string
	switch pf, ok := p.Config.Platforms[a.Platform]; {
	case a.Platform == "core" && p.Config.Base:
		return ""
	case a.Platform == "core":
		if p.Config.Core == nil {
			return "no core: tests configured in " + config.FileName
		}
		tests = p.Config.Core.Tests
	case !ok:
		return fmt.Sprintf("%s is not a configured platform", a.Platform)
	case p.Config.Base:
		return ""
	default:
		tests = pf.Tests
	}
	if len(tests) == 0 {
		return fmt.Sprintf("%s configures no test globs in %s, so %s cannot resolve", a.Platform, config.FileName, a.Ref)
	}
	if ctx.Symbols.Has(a.Platform, a.Ref) {
		return ""
	}
	return fmt.Sprintf("%s %s is not declared in the %s test files (%s)", a.Kind, a.Ref, a.Platform, strings.Join(tests, ", "))
}

// unresolvedGateCheck is why a gate-check assertion does not resolve, or "".
func unresolvedGateCheck(p *project.Project, a records.Assertion) string {
	gate, check, ok := strings.Cut(a.Ref, "#")
	if !ok || gate == "" || check == "" {
		return fmt.Sprintf("a gate-check ref is <gate>#<check>, not %q", a.Ref)
	}
	if p.Config.Base {
		return ""
	}
	g, ok := p.Config.Gates[gate]
	switch {
	case !ok:
		return fmt.Sprintf("there is no gate %s in %s", gate, config.FileName)
	case !slices.Contains(g.Checks, check):
		return fmt.Sprintf("gate %s declares no check %s", gate, check)
	}
	return ""
}

// ruleTestGlobsEmpty reports, as info, each test glob of a platform (or
// core) that matches no file, so an empty scan is never silently clean.
func ruleTestGlobsEmpty(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	var root *yaml.Node
	check := func(name string, loc []string, tests []string) {
		for i, glob := range tests {
			examined++
			// A malformed glob already failed the index build.
			if files, _ := doublestar.Glob(p.FS, glob, doublestar.WithFilesOnly()); len(files) > 0 {
				continue
			}
			if root == nil {
				root, _ = yamlschema.Decode(config.FileName, p.Sources[config.FileName])
			}
			_, line := yamlschema.Locate(root, append(slices.Clone(loc), fmt.Sprint(i)))
			out = append(out, finding("test-globs-empty", config.FileName, fmt.Sprintf("%s[%d]", strings.Join(loc, "."), i), line,
				fmt.Sprintf("%s: no file matches %q", name, glob)))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Config.Platforms)) {
		check(name, []string{"platforms", name, "tests"}, p.Config.Platforms[name].Tests)
	}
	if p.Config.Core != nil {
		check("core", []string{"core", "tests"}, p.Config.Core.Tests)
	}
	return out, examined
}

// ruleInteractionUnasserted reports each shipped Starboard region with on:
// interactions that no live ruling cites, in any state: nothing says how
// the gesture should behave, so nothing holds it. It is info: a project
// adopting Gantry has many, and each is a ruling to write, not an error.
func ruleInteractionUnasserted(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	if len(p.Siblings.Interactions) == 0 {
		return nil, 0
	}
	rulingFiles := map[string]bool{}
	for _, r := range p.Rulings {
		rulingFiles[r.File] = true
	}
	cited := map[string]bool{}
	for _, c := range citations(p) {
		if c.Kind == "screen" && c.Fragment != "" && c.live && rulingFiles[c.file] {
			cited[c.ID+"#"+c.Fragment] = true
		}
	}
	var out []diag.Diagnostic
	examined := 0
	for _, id := range slices.Sorted(maps.Keys(p.Siblings.Interactions)) {
		for _, in := range p.Siblings.Interactions[id] {
			examined++
			if cited[id+"#"+in.Region] {
				continue
			}
			ref := "@screen:" + id + "#" + in.Region
			d := finding("interaction-unasserted", p.Siblings.ScreensFile, "screens."+id, 0, fmt.Sprintf(
				"screen %s region %s has shipped interactions (%s) that no ruling cites; say how they behave in a ruling that cites %s, with an assertion that holds it",
				id, in.Region, strings.Join(in.Triggers, ", "), ref))
			d.Subject = ref
			out = append(out, d)
		}
	}
	return out, examined
}
