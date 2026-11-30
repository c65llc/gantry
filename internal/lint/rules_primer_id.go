// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const (
	primerIDDuplicate = "primer-line-id-duplicate"
	primerIDUnclear   = "primer-line-id-unclear"
)

var primerIDRules = []Rule{
	correctness(diag.RungRefs, primerIDDuplicate, "Two lines in one primer use the same ID.", rulePrimerIDDuplicate),
	{ID: primerIDUnclear, Rung: diag.RungRefs, Default: diag.Warn, Run: rulePrimerIDUnclear,
		Summary: "A primer line ID looks truncated or names different guidance on another platform."},
}

func rulePrimerIDDuplicate(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, pr := range sortedPrimers(p) {
		seen := map[string]bool{}
		for i, line := range pr.Lines {
			examined++
			if seen[line.ID] {
				out = append(out, primerIDFinding(primerIDDuplicate, pr, i, fmt.Sprintf("primer line ID %q is already used above", line.ID)))
			}
			seen[line.ID] = true
		}
	}
	return out, examined
}

func rulePrimerIDUnclear(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	type origin struct{ platform, wrong string }
	seen := map[string]origin{}
	for _, pr := range sortedPrimers(p) {
		for i, line := range pr.Lines {
			examined++
			wrong := strings.Join(strings.Fields(line.Wrong), " ")
			var why string
			first, found := seen[line.ID]
			if !found {
				seen[line.ID] = origin{pr.Platform, wrong}
			}
			switch {
			case truncatedPrimerID(line.ID, wrong):
				why = "appears to end in a truncated word"
			case found && first.platform != pr.Platform && first.wrong != wrong:
				why = "also names different guidance on " + first.platform
			default:
				continue
			}
			out = append(out, primerIDFinding(primerIDUnclear, pr, i, fmt.Sprintf("primer line ID %q %s", line.ID, why)))
		}
	}
	return out, examined
}

func truncatedPrimerID(id, wrong string) bool {
	parts := strings.Split(id, "-")
	last := len(parts) - 1
	if last == 0 || len(parts[last]) != 1 {
		return false
	}
	words := records.PrimerWords(wrong)
	if len(words) <= last || len(words[last]) <= 1 || !strings.HasPrefix(words[last], parts[last]) {
		return false
	}
	return strings.Join(words[:last], "-") == strings.Join(parts[:last], "-")
}

func primerIDFinding(rule string, pr *records.Primer, index int, msg string) diag.Diagnostic {
	at := fmt.Sprintf("lines[%d].id", index)
	return finding(rule, pr.File, at, pr.Positions[at], msg)
}
