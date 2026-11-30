// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package generate

import (
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/mdlinks"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// platform is platforms/<pf>.md: every ruling's answer for pf, pf's primer
// lines and the open defects that name pf.
func platform(p *project.Project, pf, file string) string {
	var b strings.Builder
	b.WriteString(header + "\n# " + oneLine(label(p, pf)) + "\n\n## Rulings\n")
	found := false
	for _, r := range sortedRulings(p) {
		c, ok := r.Cells[pf]
		if !ok {
			continue
		}
		found = true
		b.WriteString("\n### " + rulingHeading(r, oneLine(mdlinks.Rebase(r.Noun, r.File, file)), file) + "\n\n")
		if r.Status != "ruled" {
			b.WriteString("Status: " + r.Status + ".\n\n")
		}
		if c.Default != "" {
			b.WriteString(strings.ReplaceAll(mdlinks.Rebase(c.Default, r.File, file), "\r\n", "\n") + "\n")
		}
		if len(c.Apps) > 0 {
			if c.Default != "" {
				b.WriteString("\n")
			}
			for _, app := range sortedKeys(c.Apps) {
				b.WriteString(bullet("", app+": "+mdlinks.Rebase(c.Apps[app], r.File, file)))
			}
		}
	}
	if !found {
		b.WriteString("\nNo rulings yet.\n")
	}

	b.WriteString("\n## Primer\n\n")
	if pr := p.Primers[pf]; pr != nil && len(pr.Lines) > 0 {
		for _, l := range pr.Lines {
			// Both IDs are schema-validated lowercase slugs.
			anchor := `<a id="primer-` + pf + "-" + l.ID + `"></a>`
			wrong := mdlinks.Rebase(l.Wrong, pr.File, file)
			right := mdlinks.Rebase(l.Right, pr.File, file)
			b.WriteString(bullet("", anchor+"**"+oneLine(l.ID)+"**\n- ❌ "+wrong+"\n- ✅ "+right+referenceWhy(l, pr.File, file)))
		}
	} else {
		b.WriteString("No primer lines.\n")
	}

	b.WriteString("\n## Open defects\n\n")
	open := openDefects(sortedDefects(p), func(d *records.Defect) bool { return slices.Contains(d.Platforms, pf) })
	for _, d := range open {
		b.WriteString(defectLine(p, d, file))
	}
	if len(open) == 0 {
		b.WriteString("No open defects.\n")
	}
	return b.String()
}

// referenceWhy is a primer line's Reference and Why items, each on its own
// line, when set.
func referenceWhy(l records.PrimerLine, from, to string) string {
	var s string
	if l.Reference != "" {
		s += "\n- Reference: " + oneLine(mdlinks.Rebase(l.Reference, from, to))
	}
	if l.Why != "" {
		s += "\n- Why: " + oneLine(mdlinks.Rebase(l.Why, from, to))
	}
	return s
}
