// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package diag holds the findings every Gantry command reports, the rungs of
// the verification ladder, the per-rule tally, and the reporters.
package diag

import (
	"cmp"
	"slices"
	"strings"
)

// Severity is how serious a finding is.
type Severity string

// The severities a rule can have. Off silences a rule.
const (
	Error Severity = "error"
	Warn  Severity = "warn"
	Info  Severity = "info"
	Off   Severity = "off"
)

// Rung is one step of the verification ladder a rule belongs to.
type Rung string

// The rungs, named as they appear in the tally.
const (
	RungSchema     Rung = "schema"
	RungRefs       Rung = "refs"
	RungAssertions Rung = "assertions"
	RungOwes       Rung = "owes"
	RungHistory    Rung = "history"
	RungGates      Rung = "gates"
	RungEvidence   Rung = "evidence"
)

// RungOrder is the order rungs are reported in.
var RungOrder = []Rung{
	RungSchema, RungRefs, RungAssertions, RungOwes, RungHistory, RungGates, RungEvidence,
}

// Replacement sets the value at Path inside File.
type Replacement struct {
	File  string `json:"file"`
	Path  string `json:"path"`
	Value string `json:"value"`
}

// Fix describes a safe automatic fix for a finding.
type Fix struct {
	Description string       `json:"description"`
	Replace     *Replacement `json:"replace,omitempty"`
}

// Diagnostic is one finding. File is relative to the project root and uses
// "/". Path locates the value inside the file in dotted, indexed form. Line
// is 1-based; 0 means unknown. Docs is the rule's documentation page,
// DocsURL(Rule).
type Diagnostic struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	File     string   `json:"file"`
	Path     string   `json:"path"`
	Line     int      `json:"line,omitempty"`
	Message  string   `json:"message"`
	Fix      *Fix     `json:"fix,omitempty"`
	Docs     string   `json:"docs,omitempty"`
	// Subject distinguishes findings that can share a rule, file and path.
	Subject string `json:"-"`
}

// TallyRow records what one rule examined and found, so a rule that checked
// nothing is visible. Findings counts those reported; Baselined counts those
// the lint baseline suppressed. Skipped holds the reason the rule did not
// run, if any; Note says how a rule that ran ran, when that is not the
// usual way (assertion-unresolved in a base checks shape only).
type TallyRow struct {
	Rung      Rung   `json:"rung"`
	Rule      string `json:"rule"`
	Examined  int    `json:"examined"`
	Findings  int    `json:"findings"`
	Baselined int    `json:"baselined,omitempty"`
	Skipped   string `json:"skipped"`
	Note      string `json:"note,omitempty"`
}

// docsBase is where the rule pages are published, one directory per rule.
const docsBase = "https://gantry.uijig.com/rules/"

// DocsURL is the documentation page of the rule with the given ID.
func DocsURL(rule string) string { return docsBase + rule + "/" }

// Sort orders ds by File, Line, Path, Rule, then Message.
func Sort(ds []Diagnostic) {
	slices.SortStableFunc(ds, func(a, b Diagnostic) int {
		return cmp.Or(
			strings.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			strings.Compare(a.Path, b.Path),
			strings.Compare(a.Rule, b.Rule),
			strings.Compare(a.Message, b.Message),
		)
	})
}

// sorted returns a sorted copy of ds, leaving the caller's slice untouched.
func sorted(ds []Diagnostic) []Diagnostic {
	out := slices.Clone(ds)
	Sort(out)
	return out
}

// sortedTally returns a copy of rows in RungOrder, then by rule. Rungs not in
// RungOrder sort last, by name.
func sortedTally(rows []TallyRow) []TallyRow {
	out := slices.Clone(rows)
	idx := func(r Rung) int {
		if i := slices.Index(RungOrder, r); i >= 0 {
			return i
		}
		return len(RungOrder)
	}
	slices.SortStableFunc(out, func(a, b TallyRow) int {
		return cmp.Or(
			cmp.Compare(idx(a.Rung), idx(b.Rung)),
			strings.Compare(string(a.Rung), string(b.Rung)),
			strings.Compare(a.Rule, b.Rule),
		)
	})
	return out
}
