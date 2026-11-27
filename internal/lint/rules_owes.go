// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// owesRules are the owes rung's rules: a defect closes only by discharging
// what its root-cause class owes.
var owesRules = []Rule{
	correctness(diag.RungOwes, "defect-closed-owing", "A closed defect owes nothing or less than its class requires, or a wontfix defect gives no reason.", ruleDefectClosedOwing),
	correctness(diag.RungOwes, "owes-unresolved", "An owe names an assertion, primer line, gate check or amendment that does not exist.", ruleOwesUnresolved),
	correctness(diag.RungOwes, "amendment-replaces-missing", "An amendment says neither what it replaces nor `replaces: none`.", ruleAmendmentReplacesMissing),
}

// ruleDefectClosedOwing checks each closed defect carries what its class
// owes, and each wontfix defect says why. An open or fixed defect owes
// nothing yet, and a defect with no (or an unknown) class owes only that
// something is owed: unknown-class reports the latter.
func ruleDefectClosedOwing(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, d := range sortedDefects(p) {
		var msg, at string
		switch d.Status {
		case "closed":
			msg = closedOwing(p.Config, d)
			at = "owes"
		case "wontfix":
			if d.WontfixReason == "" {
				msg, at = "a wontfix defect needs a wontfixReason saying why", "wontfixReason"
			}
		default:
			continue
		}
		examined++
		if msg == "" {
			continue
		}
		line, ok := d.Lines[at]
		if !ok {
			line = d.Lines["status"]
		}
		out = append(out, finding("defect-closed-owing", d.File, at, line, msg))
	}
	return out, examined
}

// closedOwing is what a closed defect still owes, or "".
func closedOwing(cfg *config.Config, d *records.Defect) string {
	if len(d.Owes) == 0 {
		return "a closed defect owes nothing: it closes by discharging a gate check, a primer line, an assertion or a ruling amendment"
	}
	c, ok := cfg.Classes[d.Class]
	if !ok {
		return ""
	}
	has := func(kind string) bool {
		return slices.ContainsFunc(d.Owes, func(o records.Owe) bool { return o.Kind == kind })
	}
	if len(c.AnyOf) > 0 && !slices.ContainsFunc(c.AnyOf, has) {
		return fmt.Sprintf("class %s owes one of %s, and no owe is of those kinds", d.Class, strings.Join(c.AnyOf, ", "))
	}
	for _, kind := range c.AllOf {
		if !has(kind) {
			return fmt.Sprintf("class %s owes every one of %s, and none is a %s owe", d.Class, strings.Join(c.AllOf, ", "), kind)
		}
	}
	if len(c.AssertionKinds) > 0 && !slices.ContainsFunc(d.Owes, func(o records.Owe) bool { return satisfiesKinds(o, c.AssertionKinds) }) {
		return fmt.Sprintf("class %s owes an assertion of kind %s", d.Class, strings.Join(c.AssertionKinds, ", "))
	}
	return ""
}

// satisfiesKinds reports whether o is an assertion of one of kinds. A gate
// check is a ui-test the gate runs, so a gate owe also satisfies kinds that
// list ui-test.
func satisfiesKinds(o records.Owe, kinds []string) bool {
	switch o.Kind {
	case "assertion":
		return slices.Contains(kinds, o.Assertion.Kind)
	case "gate":
		return slices.Contains(kinds, "ui-test")
	}
	return false
}

// ruleOwesUnresolved checks every owe of every defect, whatever its status,
// resolves: an assertion as a ruling's does, a primer to a line of that
// platform's primer, a gate to a check the gate declares, an amendment to
// the amendment of that date on that ruling.
func ruleOwesUnresolved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, d := range sortedDefects(p) {
		for i, o := range d.Owes {
			msg, ok := unresolvedOwe(p, ctx, o)
			if !ok {
				continue
			}
			examined++
			if msg == "" {
				continue
			}
			at := fmt.Sprintf("owes[%d].ref", i)
			line, found := d.Lines[at]
			if !found {
				line = d.Lines[fmt.Sprintf("owes[%d]", i)]
			}
			out = append(out, finding("owes-unresolved", d.File, at, line, msg))
		}
	}
	return out, examined
}

// unresolvedOwe is why o does not resolve, or "". ok is false for an owe
// that is not examined: one whose kind is not known.
func unresolvedOwe(p *project.Project, ctx *Context, o records.Owe) (msg string, ok bool) {
	switch o.Kind {
	case "assertion":
		return unresolvedAssertion(p, ctx, *o.Assertion)
	case "primer":
		return unresolvedPrimerOwe(p, *o.Primer), true
	case "gate":
		return unresolvedGateOwe(p, o.Gate), true
	case "amendment":
		return unresolvedAmendmentOwe(p, o.Amendment), true
	}
	return "", false
}

func unresolvedPrimerOwe(p *project.Project, ref records.PrimerRef) string {
	pr, ok := p.Primers[ref.Platform]
	switch {
	case !ok:
		return fmt.Sprintf("there is no primer for platform %s", ref.Platform)
	case !slices.ContainsFunc(pr.Lines, func(l records.PrimerLine) bool { return l.ID == ref.Line }):
		return fmt.Sprintf("the %s primer has no line %s", ref.Platform, ref.Line)
	}
	return ""
}

// unresolvedGateOwe is why a gate owe does not resolve, or "". A gate owe
// names a check inside a gate, never the gate alone.
func unresolvedGateOwe(p *project.Project, ref string) string {
	if gate, check, ok := strings.Cut(ref, "#"); !ok || gate == "" || check == "" {
		return fmt.Sprintf("name a check: %s#<check>", strings.TrimSuffix(ref, "#"))
	}
	return unresolvedGateCheck(p, records.Assertion{Ref: ref})
}

// unresolvedAmendmentOwe is why an amendment owe, <ruling-id>@<date>, does
// not resolve, or "".
func unresolvedAmendmentOwe(p *project.Project, ref string) string {
	id, date, ok := strings.Cut(ref, "@")
	if !ok || id == "" || date == "" {
		return fmt.Sprintf("an amendment owe is <ruling-id>@<date>, not %q", ref)
	}
	r, ok := p.Rulings[id]
	switch {
	case !ok:
		return fmt.Sprintf("there is no ruling %s", id)
	case !slices.ContainsFunc(r.Amendments, func(a records.Amendment) bool { return a.Date == date }):
		return fmt.Sprintf("ruling %s has no amendment dated %s", id, date)
	}
	return ""
}

// ruleAmendmentReplacesMissing reports each amendment that neither names
// what it replaces nor says `replaces: none`.
func ruleAmendmentReplacesMissing(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, r := range sortedRulings(p) {
		for i, am := range r.Amendments {
			examined++
			if am.Replaces != (records.Replaces{}) {
				continue
			}
			at := fmt.Sprintf("amendments[%d]", i)
			out = append(out, finding("amendment-replaces-missing", r.File, at, r.Lines[at],
				"an amendment says what it replaces ({ruling, pass, section}) or `replaces: none`"))
		}
	}
	return out, examined
}
