// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// historyRuleIDs are the history rung's rules, in report order.
var historyRuleIDs = []string{
	"baseline-grew", "defect-id-collision", "defect-id-removed", "defect-id-suffix-new", "ruling-edited-without-amendment", "shipped-unseen",
}

// titled is a defect file whose id and title are given.
func titled(id, title string) []byte {
	return []byte("---\nid: " + id + "\ntitle: " + title + "\nstatus: open\n---\n")
}

// withDefects is clean() plus the defects, given as id, title pairs.
func withDefects(pairs ...string) project.MemFS {
	m := clean()
	for _, pair := range slices.Collect(slices.Chunk(pairs, 2)) {
		m["docs/design/defects/"+pair[0]+".md"] = titled(pair[0], pair[1])
	}
	return m
}

// lintAgainst lints head with base as the --base project.
func lintAgainst(t *testing.T, head, base project.MemFS) Result {
	t.Helper()
	p, ds := load(t, head)
	b, _ := load(t, base)
	return Run(p, ds, Options{Base: b, BaseRequested: true})
}

// lintFrom lints head against base, with ancestor the merge-base project.
func lintFrom(t *testing.T, head, base, ancestor project.MemFS) Result {
	t.Helper()
	p, ds := load(t, head)
	b, _ := load(t, base)
	a, _ := load(t, ancestor)
	return Run(p, ds, Options{Base: b, Ancestor: a, BaseRequested: true})
}

func TestHistorySkippedWithoutBase(t *testing.T) {
	res := lintFS(t, clean())
	for _, id := range historyRuleIDs {
		r := row(t, res, id)
		assert.Equal(t, diag.RungHistory, r.Rung)
		assert.Equal(t, "no --base", r.Skipped, id)
	}
}

func TestHistoryQuietWhenNothingChanged(t *testing.T) {
	m := withDefects("D-1", "One", "D-2", "Two")
	res := lintAgainst(t, m, m)
	for _, id := range historyRuleIDs {
		assert.Empty(t, only(res, id), id)
		assert.Empty(t, row(t, res, id).Skipped, id)
	}
	assert.Equal(t, 2, row(t, res, "defect-id-collision").Examined)
	assert.Equal(t, 1, row(t, res, "ruling-edited-without-amendment").Examined)
}

func TestDefectIDCollision(t *testing.T) {
	ancestor := withDefects("D-0001", "One")
	base := withDefects("D-0001", "One", "D-0007", "Seven on main")
	head := withDefects("D-0001", "One", "D-0007", "Seven on the branch", "D-0009", "Nine")
	res := lintFrom(t, head, base, ancestor)
	got := only(res, "defect-id-collision")
	require.Len(t, got, 1)
	d := got[0]
	assert.Equal(t, "docs/design/defects/D-0007.md", d.File)
	assert.Equal(t, "id", d.Path)
	assert.Equal(t, 2, d.Line)
	assert.Equal(t, diag.Error, d.Severity)
	assert.Contains(t, d.Message, `D-0007 is "Seven on main" at the base but "Seven on the branch" here`)
	assert.Contains(t, d.Message, "D-0010", "the next free ID counts head's D-0009")
	require.NotNil(t, d.Fix)
	assert.Equal(t, "renumber to D-0010 and rename the file to D-0010.md", d.Fix.Description)
	require.NotNil(t, d.Fix.Replace)
	assert.Equal(t, diag.Replacement{File: "docs/design/defects/D-0007.md", Path: "id", Value: "D-0010"}, *d.Fix.Replace)
}

func TestDefectRetitleIsNotACollision(t *testing.T) {
	ancestor := withDefects("D-0001", "One", "D-0007", "Seven")
	base := withDefects("D-0001", "One", "D-0007", "Seven reworded on main")
	head := withDefects("D-0001", "One", "D-0007", "Seven reworded on the branch")
	assert.Empty(t, only(lintFrom(t, head, base, ancestor), "defect-id-collision"))
	// The same retitle with a nil ancestor, as no merge-base gives, is a race.
	assert.Len(t, only(lintAgainst(t, head, base), "defect-id-collision"), 1)
}

func TestDefectIDCollisionsGetDistinctFixes(t *testing.T) {
	ancestor := clean()
	base := withDefects("D-0001", "A", "D-0002", "B")
	head := withDefects("D-0001", "A2", "D-0002", "B2")
	got := only(lintFrom(t, head, base, ancestor), "defect-id-collision")
	require.Len(t, got, 2)
	assert.Equal(t, "D-0003", got[0].Fix.Replace.Value)
	assert.Equal(t, "D-0004", got[1].Fix.Replace.Value)
}

func TestDefectIDCollisionSkipsAnUnloadedFilesNumber(t *testing.T) {
	base := withDefects("D-0001", "A", "D-0003", "Three on main")
	head := withDefects("D-0001", "A2")
	// Neither file loads, but each holds its number by its name.
	head["docs/design/defects/D-0005.md"] = []byte("---\nid: [\n---\n")
	base["docs/design/defects/D-0006b.md"] = []byte("---\nid: [\n---\n")
	got := only(lintFrom(t, head, base, clean()), "defect-id-collision")
	require.Len(t, got, 1)
	assert.Equal(t, "D-0007", got[0].Fix.Replace.Value)
}

func TestSortedDefectsIsNumeric(t *testing.T) {
	m := withDefects("D-10", "Ten", "D-9", "Nine", "D-2b", "Two b", "D-2", "Two")
	m["docs/design/defects/D-5_.md"] = titled("D-5_", "Odd")
	p, _ := load(t, m)
	var ids []string
	for _, d := range sortedDefects(p) {
		ids = append(ids, d.ID)
	}
	assert.Equal(t, []string{"D-2", "D-2b", "D-9", "D-10", "D-5_"}, ids)
}

func TestDefectIDRemoved(t *testing.T) {
	base := withDefects("D-1", "One", "D-2", "Two")
	head := withDefects("D-1", "One")
	got := only(lintAgainst(t, head, base), "defect-id-removed")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/defects/D-2.md", got[0].File)
	assert.Contains(t, got[0].Message, "D-2 is at the base and gone here")
	assert.Equal(t, diag.Error, got[0].Severity)

	// A defect that is still there but does not parse is not removed.
	head["docs/design/defects/D-2.md"] = []byte("---\nid: D-2\ntitle: [\n---\n")
	assert.Empty(t, only(lintAgainst(t, head, base), "defect-id-removed"))
}

func TestDefectIDSuffixNew(t *testing.T) {
	base := withDefects("D-249", "Old", "D-249b", "Old twin")
	head := withDefects("D-249", "Old", "D-249b", "Old twin", "D-250", "New", "D-250b", "New twin")
	got := only(lintAgainst(t, head, base), "defect-id-suffix-new")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/defects/D-250b.md", got[0].File)
	assert.Contains(t, got[0].Message, "D-250b")
	assert.Equal(t, 2, row(t, lintAgainst(t, head, base), "defect-id-suffix-new").Examined, "the suffixed IDs on head")
}

// editedCell is cleanRuling with the web cell rewritten.
func editedCell() string {
	return strings.Replace(cleanRuling, `web: "n/a: web has no tab bar"`, `web: "n/a: changed"`, 1)
}

func TestRulingEditedWithoutAmendment(t *testing.T) {
	base := clean()
	head := clean()
	head["docs/design/rulings/tab-bar.md"] = []byte(editedCell())
	res := lintAgainst(t, head, base)
	got := only(res, "ruling-edited-without-amendment")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[0].File)
	assert.Equal(t, "cells", got[0].Path)
	assert.Equal(t, 6, got[0].Line)
	assert.Contains(t, got[0].Message, "tab-bar changed (cells) with no new amendment")
	assert.Equal(t, 1, row(t, res, "ruling-edited-without-amendment").Examined)
}

const amendedTail = `amendments:
  - {date: 2026-11-02, pass: "001", by: reviewer, summary: s, change: answer, replaces: none}
`

func TestRulingEditWithAmendmentIsFine(t *testing.T) {
	head := clean()
	head["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(editedCell(), "---\nBody.", amendedTail+"---\nBody.", 1))
	p, _ := load(t, head)
	require.Len(t, p.Rulings["tab-bar"].Amendments, 1, "the fixture parses")
	assert.Empty(t, only(lintAgainst(t, head, clean()), "ruling-edited-without-amendment"))
}

func TestRulingChangesThatAreNotEdits(t *testing.T) {
	base := clean()

	// A new ruling is not an edit.
	head := clean()
	head["docs/design/rulings/other.md"] = []byte(ruling("other", "Other"))
	assert.Empty(t, only(lintAgainst(t, head, base), "ruling-edited-without-amendment"))

	// A body edit, a key reorder and a new ref are not edits to the answer.
	head = clean()
	reordered := strings.Replace(cleanRuling, "noun: Tab bar\nstatus: ruled\n", "status: ruled\nnoun: Tab bar\n", 1)
	reordered = strings.Replace(reordered, "---\nBody.", "refs: [\"@defect:D-1\"]\n---\nBody, edited.", 1)
	head["docs/design/rulings/tab-bar.md"] = []byte(reordered)
	assert.Empty(t, only(lintAgainst(t, head, base), "ruling-edited-without-amendment"))

	// A ruling that does not parse on either side is some other rule's.
	head = clean()
	head["docs/design/rulings/tab-bar.md"] = []byte("---\nid: [\n---\n")
	assert.Empty(t, only(lintAgainst(t, head, base), "ruling-edited-without-amendment"))
}

func TestDraftingAProposedRulingIsNotAnEdit(t *testing.T) {
	proposed := strings.Replace(cleanRuling, "status: ruled", "status: proposed", 1)
	base := clean()
	base["docs/design/rulings/tab-bar.md"] = []byte(proposed)
	head := clean()
	head["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(proposed, "owner: split", "owner: web", 1))
	assert.Empty(t, only(lintAgainst(t, head, base), "ruling-edited-without-amendment"))

	// Settling it is: the amendment records when it was ruled.
	assert.Len(t, only(lintAgainst(t, clean(), base), "ruling-edited-without-amendment"), 1)
}

func TestRulingEditedNamesEveryChangedKey(t *testing.T) {
	head := clean()
	edited := strings.Replace(editedCell(), "owner: split", "owner: web", 1)
	head["docs/design/rulings/tab-bar.md"] = []byte(edited)
	got := only(lintAgainst(t, head, clean()), "ruling-edited-without-amendment")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "(cells, owner)")
	assert.Equal(t, "cells", got[0].Path)
}

func TestEmptyBase(t *testing.T) {
	// A base with no records: nothing collides, nothing was removed.
	p, ds := load(t, withDefects("D-1", "One", "D-1b", "Twin"))
	empty := &project.Project{Config: p.Config}
	res := Run(p, ds, Options{Base: empty, BaseRequested: true})
	for _, id := range []string{"defect-id-collision", "defect-id-removed", "ruling-edited-without-amendment"} {
		assert.Empty(t, only(res, id), id)
	}
	assert.Len(t, only(res, "defect-id-suffix-new"), 1, "a real base would have had D-1b")

	// With the first-PR signal the suffix rule does not run.
	res = Run(p, ds, Options{Base: empty, BaseRequested: true, BaseEmpty: true})
	assert.Empty(t, only(res, "defect-id-suffix-new"))
	assert.Equal(t, "base has no gantry project", row(t, res, "defect-id-suffix-new").Skipped)
	assert.Empty(t, row(t, res, "defect-id-collision").Skipped)
}

func TestRulingKeyDroppedIsAnEdit(t *testing.T) {
	base := clean()
	base["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "owner: split\n", "owner: split\napps: [slides]\n", 1))
	got := only(lintAgainst(t, clean(), base), "ruling-edited-without-amendment")
	require.Len(t, got, 1)
	assert.Equal(t, "apps", got[0].Path)
	assert.Equal(t, 2, got[0].Line, "the key is gone, so the ruling's id line")
}

// A branch is judged against where it forked, not the base tip: work that
// landed on the base after the fork is not this branch's removal or edit.
func TestDefectAddedOnBaseSinceTheForkIsNotRemovedHere(t *testing.T) {
	ancestor := withDefects("D-1", "One")
	base := withDefects("D-1", "One", "D-2", "Two") // D-2 landed on main after the fork
	head := withDefects("D-1", "One")
	assert.Empty(t, only(lintFrom(t, head, base, ancestor), "defect-id-removed"))

	// A defect the branch did start with and then deleted is still caught.
	head = clean()
	got := only(lintFrom(t, head, base, ancestor), "defect-id-removed")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "D-1 is at the base and gone here")
}

func TestRulingAmendedOnBaseSinceTheForkIsNotAnEditHere(t *testing.T) {
	amended := []byte(strings.Replace(editedCell(), "---\nBody.", amendedTail+"---\nBody.", 1))
	ancestor, head := clean(), clean()
	base := clean()
	base["docs/design/rulings/tab-bar.md"] = amended // amended on main after the fork
	assert.Empty(t, only(lintFrom(t, head, base, ancestor), "ruling-edited-without-amendment"))

	// An edit the branch itself made since the fork, with no amendment, is caught.
	head["docs/design/rulings/tab-bar.md"] = []byte(editedCell())
	assert.Len(t, only(lintFrom(t, head, clean(), ancestor), "ruling-edited-without-amendment"), 1)
}
