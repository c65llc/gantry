// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"fmt"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const primerSectionDuplicate = "primer-section-id-duplicate"

func rulePrimerSectionDuplicate(p *project.Project, _ *Context) ([]diag.Diagnostic, int) {
	var out []diag.Diagnostic
	examined := 0
	for _, pr := range sortedPrimers(p) {
		seen := map[string]bool{}
		for _, section := range records.PrimerSections(string(pr.Body)) {
			examined++
			if seen[section.ID] {
				out = append(out, finding(primerSectionDuplicate, pr.File, section.ID, pr.BodyLine+section.Line,
					fmt.Sprintf("section ID %q is already declared above", section.ID)))
			}
			seen[section.ID] = true
		}
	}
	return out, examined
}
