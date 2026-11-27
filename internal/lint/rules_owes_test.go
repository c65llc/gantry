// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// owesConfig has an unseen class (a gate or assertion owe, the assertion a
// ui-test), an allOf class, a class owing an amendment, and one gate.
const owesConfig = `version: 1
platforms:
  ios:
    tests: ["ios/**/*.swift"]
  web: {}
apps: [slides]
defects:
  classes:
    unseen:  { owes: { anyOf: [gate, assertion, primer], assertionKinds: [ui-test] } }
    both:    { owes: { allOf: [primer, gate] } }
    unruled: { owes: { anyOf: [amendment] } }
gates:
  chrome:
    run: ./gate.sh
    checks: [pattern-has-row]
`

const (
	uiOwe     = "  - {kind: assertion, ref: {kind: ui-test, ref: RailIOSTests.testPlacesLeads, platform: ios}}\n"
	unitOwe   = "  - {kind: assertion, ref: {kind: unit-test, ref: RailIOSTests.testPlacesLeads, platform: ios}}\n"
	primerOwe = "  - {kind: primer, ref: {platform: ios, line: hit-probe}}\n"
	gateOwe   = "  - {kind: gate, ref: \"chrome#pattern-has-row\"}\n"
)

// owesFS is a project with one defect (D-1) of the given class, status and
// extra front matter, an ios primer line hit-probe, and the tab-bar ruling.
func owesFS(class, status, extra string) project.MemFS {
	return project.MemFS{
		"gantry.yaml":                    []byte(owesConfig),
		"docs/design/rulings/tab-bar.md": []byte(ruling("tab-bar", "Tab bar")),
		"docs/design/primers/ios.md":     []byte("---\nplatform: ios\nlines:\n  - {id: hit-probe, wrong: a, right: b, defect: D-1}\n---\n"),
		"ios/RailTests.swift":            []byte("class RailIOSTests { func testPlacesLeads() {} }\n"),
		"docs/design/defects/D-1.md":     []byte("---\nid: D-1\ntitle: T\nclass: " + class + "\nstatus: " + status + "\n" + extra + "---\n"),
	}
}

func owes(items ...string) string { return "owes:\n" + strings.Join(items, "") }

func TestUnseenClosedWithPrimerOnlyFails(t *testing.T) {
	res := lintWithSymbols(t, owesFS("unseen", "closed", owes(primerOwe)))
	got := only(res, "defect-closed-owing")
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/defects/D-1.md", got[0].File)
	assert.Contains(t, got[0].Message, "ui-test")
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Equal(t, 1, row(t, res, "defect-closed-owing").Examined)
}

func TestUnseenClosedWithUITestPasses(t *testing.T) {
	res := lintWithSymbols(t, owesFS("unseen", "closed", owes(primerOwe, uiOwe)))
	assert.Empty(t, only(res, "defect-closed-owing"))
	assert.Empty(t, only(res, "owes-unresolved"))
}

func TestUnseenClosedWithUnitTestFails(t *testing.T) {
	res := lintWithSymbols(t, owesFS("unseen", "closed", owes(unitOwe)))
	require.Len(t, only(res, "defect-closed-owing"), 1)
	assert.Empty(t, only(res, "owes-unresolved"), "the unit-test does resolve; it is the wrong kind")
}

func TestUnseenClosedWithGateCheckPasses(t *testing.T) {
	res := lintWithSymbols(t, owesFS("unseen", "closed", owes(gateOwe)))
	assert.Empty(t, only(res, "defect-closed-owing"))
}

func TestClosedWithNoOwesFails(t *testing.T) {
	got := only(lintWithSymbols(t, owesFS("unseen", "closed", "")), "defect-closed-owing")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "owes nothing")
}

func TestClosedWithoutClassNeedsOnlyAnOwe(t *testing.T) {
	m := owesFS("unseen", "closed", owes(primerOwe))
	m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: T\nstatus: closed\n" + owes(primerOwe) + "---\n")
	assert.Empty(t, only(lintWithSymbols(t, m), "defect-closed-owing"))
}

func TestAnyOfNeedsAListedKind(t *testing.T) {
	got := only(lintWithSymbols(t, owesFS("unruled", "closed", owes(primerOwe))), "defect-closed-owing")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "amendment")
}

func TestAllOfRequiresEveryKind(t *testing.T) {
	res := lintWithSymbols(t, owesFS("both", "closed", owes(primerOwe)))
	got := only(res, "defect-closed-owing")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "gate")
	res = lintWithSymbols(t, owesFS("both", "closed", owes(primerOwe, gateOwe)))
	assert.Empty(t, only(res, "defect-closed-owing"))
}

func TestOpenDefectOweStillResolved(t *testing.T) {
	bad := "  - {kind: assertion, ref: {kind: ui-test, ref: Gone.test, platform: ios}}\n" +
		"  - {kind: primer, ref: {platform: ios, line: nope}}\n" +
		"  - {kind: primer, ref: {platform: web, line: x}}\n" +
		"  - {kind: gate, ref: \"chrome#missing\"}\n" +
		"  - {kind: gate, ref: \"ghost#c\"}\n"
	res := lintWithSymbols(t, owesFS("unseen", "open", owes(bad)))
	assert.Empty(t, only(res, "defect-closed-owing"), "an open defect owes nothing yet")
	got := only(res, "owes-unresolved")
	require.Len(t, got, 5)
	assert.Equal(t, "owes[0].ref", got[0].Path)
	assert.Equal(t, 7, got[0].Line)
	assert.Contains(t, got[0].Message, "Gone.test")
	assert.Contains(t, got[1].Message, "nope")
	assert.Contains(t, got[2].Message, "no primer")
	assert.Contains(t, got[3].Message, "missing")
	assert.Contains(t, got[4].Message, "ghost")
	assert.Equal(t, 5, row(t, res, "owes-unresolved").Examined)
}

func TestGateOweMustNameACheck(t *testing.T) {
	res := lintWithSymbols(t, owesFS("unseen", "open", owes("  - {kind: gate, ref: chrome}\n")))
	got := only(res, "owes-unresolved")
	require.Len(t, got, 1)
	assert.Equal(t, "name a check: chrome#<check>", got[0].Message)
}

func TestAmendmentOweResolves(t *testing.T) {
	m := owesFS("unruled", "open", owes(
		"  - {kind: amendment, ref: \"tab-bar@2026-11-01\"}\n"+
			"  - {kind: amendment, ref: \"tab-bar@2026-01-01\"}\n"+
			"  - {kind: amendment, ref: \"ghost@2026-11-01\"}\n"+
			"  - {kind: amendment, ref: tab-bar}\n"))
	m["docs/design/rulings/tab-bar.md"] = amended("tab-bar", "none")
	got := only(lintWithSymbols(t, m), "owes-unresolved")
	require.Len(t, got, 3)
	assert.Contains(t, got[0].Message, "no amendment dated 2026-01-01")
	assert.Contains(t, got[1].Message, "ghost")
	assert.Contains(t, got[2].Message, "<ruling-id>@<date>")
}

func TestOwesUnresolvedSkippedWithoutSymbols(t *testing.T) {
	res := lintFS(t, owesFS("unseen", "open", owes(uiOwe)))
	assert.Equal(t, skipNoSymbols, row(t, res, "owes-unresolved").Skipped)
	assert.Empty(t, row(t, res, "defect-closed-owing").Skipped)
}

func TestWontfixNeedsReason(t *testing.T) {
	got := only(lintWithSymbols(t, owesFS("unseen", "wontfix", "")), "defect-closed-owing")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "wontfixReason")
	res := lintWithSymbols(t, owesFS("unseen", "wontfix", "wontfixReason: by design\n"))
	assert.Empty(t, only(res, "defect-closed-owing"))
}

func TestAmendmentReplacesNone(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = amended("tab-bar", "none")
	assert.Empty(t, only(lintFS(t, m), "amendment-replaces-missing"))

	m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(ruling("tab-bar", "Tab bar"), "---\nBody.",
		"amendments:\n  - date: 2026-11-01\n    summary: S\n    by: the owner\n    change: answer\n---\nBody.", 1))
	res := lintFS(t, m)
	got := only(res, "amendment-replaces-missing")
	require.Len(t, got, 1)
	assert.Equal(t, "amendments[0]", got[0].Path)
	assert.Equal(t, 1, row(t, res, "amendment-replaces-missing").Examined)
}
