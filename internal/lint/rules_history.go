// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// historyRules are the history rung's rules: they compare the project with
// itself at the --base ref, so they run only when --base is given.
var historyRules = []Rule{
	historyRule("baseline-grew", "The lint baseline has an entry that neither the base's baseline nor the merge-base's has, or one of those cannot be read: the baseline may only shrink, so fix the finding instead.", ruleBaselineGrew),
	historyRule("defect-id-collision", "A defect ID is on both sides with a different title: two branches took the same number. The finding carries the next free ID.", ruleDefectIDCollision),
	historyRule("defect-id-removed", "A defect ID that exists at the base is gone: IDs are addresses, never deleted or renumbered.", ruleDefectIDRemoved),
	historyRule("defect-id-suffix-new", "A new defect ID carries a letter suffix: suffixes only mark legacy duplicates, so a new defect takes the next number.", ruleDefectIDSuffixNew),
	historyRule("ruling-edited-without-amendment", "A ruling's front matter, apart from its amendments and refs, differs from the base, and no amendment was added.", ruleRulingEditedWithoutAmendment),
	historyRule(ShippedUnseen, "A ruling moved from proposed to ruled, or a Starboard screen moved to shipped, with no new evidence frame that shows it.", ruleShippedUnseen),
}

// historyRule registers a correctness rule of the history rung.
func historyRule(id, summary string, run func(*project.Project, *Context) ([]diag.Diagnostic, int)) Rule {
	r := correctness(diag.RungHistory, id, summary, run)
	r.NeedsBase = true
	return r
}

// ruleBaselineGrew reports each entry of the lint baseline that neither the
// base's baseline nor the merge-base's has: an entry the branch started with
// is not growth, even when the base has since dropped it. A base or
// merge-base baseline that cannot be read is a finding of its own, never a
// silent pass. A head baseline that cannot be read is not judged here: lint
// refuses to run on one.
func ruleBaselineGrew(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	head, herr := loadBaseline(p)
	if herr != nil {
		return nil, 0
	}
	known := map[baseline.Key]bool{}
	var out []diag.Diagnostic
	for _, side := range []struct {
		name string
		p    *project.Project
	}{{"base", ctx.Base}, {"merge-base", ctx.Ancestor}} {
		if side.p == nil {
			continue
		}
		was, err := loadBaseline(side.p)
		if err != nil {
			out = append(out, finding("baseline-grew", baseline.File, "", 0, fmt.Sprintf(
				"the %s baseline is unreadable (%v), so whether the baseline grew cannot be checked; repair it at the %s",
				side.name, err, side.name)))
			continue
		}
		for _, e := range was {
			known[e.Key()] = true
		}
	}
	if len(out) > 0 {
		return out, len(head)
	}
	for i, e := range head {
		if known[e.Key()] {
			continue
		}
		where := e.File
		if e.Path != "" {
			where += " (" + e.Path + ")"
		}
		out = append(out, finding("baseline-grew", baseline.File, fmt.Sprintf("entries[%d]", i), 0, fmt.Sprintf(
			"the baseline gained %s at %s: %s. The baseline may only shrink; fix the finding instead of baselining it",
			e.Rule, where, e.Message)))
	}
	return out, len(head)
}

// loadBaseline is p's lint baseline; a project with no files has none.
func loadBaseline(p *project.Project) ([]baseline.Entry, error) {
	if p.FS == nil {
		return nil, nil
	}
	return baseline.Load(p.FS)
}

// nextDefectNumber is one past the highest defect number in the projects,
// counting the files that did not load by their names.
func nextDefectNumber(p, base *project.Project) int {
	return records.NextDefectNumber(append(p.DefectNames(), base.DefectNames()...), p.Config.DefectID)
}

// startedAt reports whether the ancestor (nil is empty) has the defect.
func startedAt(ancestor *project.Project, id string) bool {
	if ancestor == nil {
		return false
	}
	_, ok := ancestor.Defects[id]
	return ok
}

// ruleDefectIDCollision reports a defect whose ID is on both sides with a
// different title, and was not at the merge-base: the parallel-branch race,
// where two branches each took the next number. An ID the branch started
// with and retitled is an edit, not a collision. The suggested ID is the first free one over both sides,
// and a second collision in the same run takes the one after.
func ruleDefectIDCollision(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	next := nextDefectNumber(p, ctx.Base)
	for _, d := range sortedDefects(p) {
		was, ok := ctx.Base.Defects[d.ID]
		if !ok {
			continue
		}
		examined++
		if startedAt(ctx.Ancestor, d.ID) || was.Title == d.Title {
			continue
		}
		free := records.FormatDefectID(next, p.Config.DefectID)
		next++
		f := finding("defect-id-collision", d.File, "id", d.Lines["id"], fmt.Sprintf(
			"%s is %q at the base but %q here: another branch took this number; renumber this defect to %s",
			d.ID, was.Title, d.Title, free))
		f.Fix = &diag.Fix{
			Description: fmt.Sprintf("renumber to %s and rename the file to %s.md", free, free),
			Replace:     &diag.Replacement{File: d.File, Path: "id", Value: free},
		}
		out = append(out, f)
	}
	return out, examined
}

// forkPoint is the project this branch started from: the merge-base when the
// caller loaded one, else the base. What this branch removed or edited is
// judged from there, so work that landed on the base after the fork is never
// charged to the branch.
func forkPoint(ctx *Context) *project.Project {
	if ctx.Ancestor != nil {
		return ctx.Ancestor
	}
	return ctx.Base
}

// ruleDefectIDRemoved reports a defect the branch started with that is gone.
// A defect whose file is still there but did not parse is not gone: its own
// finding says why.
func ruleDefectIDRemoved(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	from := forkPoint(ctx)
	for _, was := range sortedDefects(from) {
		if _, here := p.Defects[was.ID]; here {
			continue
		}
		if _, there := p.Sources[was.File]; there {
			continue
		}
		out = append(out, finding("defect-id-removed", was.File, "id", 0, fmt.Sprintf(
			"%s is at the base and gone here: an ID is an address, so keep the defect and mark it wontfix", was.ID)))
	}
	return out, len(from.Defects)
}

// ruleDefectIDSuffixNew reports a suffixed defect ID the base does not have.
func ruleDefectIDSuffixNew(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, d := range sortedDefects(p) {
		if _, suffix, ok := records.ParseDefectID(d.ID, p.Config.DefectID); !ok || suffix == "" {
			continue
		}
		examined++
		if _, was := ctx.Base.Defects[d.ID]; was {
			continue
		}
		out = append(out, finding("defect-id-suffix-new", d.File, "id", d.Lines["id"], fmt.Sprintf(
			"%s is new and carries a letter suffix: suffixes mark legacy duplicates only; take the next number, %s",
			d.ID, records.FormatDefectID(nextDefectNumber(p, ctx.Base), p.Config.DefectID))))
	}
	return out, examined
}

// answerKeys returns the front matter of a ruling file as decoded data, less
// the amendments and refs, which are meant to change. Decoded data, not
// text, is what is compared: key order and quoting are not edits. The file
// is a loaded ruling's, so its front matter is a mapping that splits and
// decodes.
func answerKeys(src []byte) map[string]any {
	node, _, _, _ := frontmatter.Split(src)
	var m map[string]any
	_ = node.Decode(&m)
	delete(m, "amendments")
	delete(m, "refs")
	return m
}

// ruleRulingEditedWithoutAmendment reports a ruling whose answer changed
// since the fork point while its amendments did not grow.
func ruleRulingEditedWithoutAmendment(p *project.Project, ctx *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	from := forkPoint(ctx)
	for _, r := range ownRulings(p) {
		was, ok := from.Rulings[r.ID]
		if !ok {
			continue // a new ruling is not an edit
		}
		if was.Status == "proposed" && r.Status == "proposed" {
			continue // a proposal has no settled answer to lose
		}
		before, after := answerKeys(from.Sources[was.File]), answerKeys(p.Sources[r.File])
		examined++
		var changed []string
		for _, key := range slices.Sorted(maps.Keys(mergeKeys(before, after))) {
			if !reflect.DeepEqual(before[key], after[key]) {
				changed = append(changed, key)
			}
		}
		if len(changed) == 0 || len(r.Amendments) > len(was.Amendments) {
			continue
		}
		line, ok := r.Lines[changed[0]]
		if !ok {
			line = r.Lines["id"]
		}
		out = append(out, finding("ruling-edited-without-amendment", r.File, changed[0], line, fmt.Sprintf(
			"ruling %s changed (%s) with no new amendment: record the change as an amendment, or revert it",
			r.ID, strings.Join(changed, ", "))))
	}
	return out, examined
}

// mergeKeys is a set of the keys of a and b.
func mergeKeys(a, b map[string]any) map[string]bool {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	return keys
}
