// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package generate

import (
	"slices"
	"strings"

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
		b.WriteString("\n### " + rulingHeading(p, r, oneLine(rebaseWithDesign(p, r.Noun, project.SourceFile(r), file)), file) + "\n\n")
		if r.Status != "ruled" {
			b.WriteString("Status: " + r.Status + ".\n\n")
		}
		if p.Exempted(r, pf) {
			b.WriteString("Not followed here (extends.exempt): " + oneLine(p.Extends.Exempt[r.ID].Reason) + "\n\n")
		}
		if c.Default != "" {
			b.WriteString(strings.ReplaceAll(rebaseWithDesign(p, c.Default, project.SourceFile(r), file), "\r\n", "\n") + "\n")
		}
		if links := rulingDesignLinks(p, r, file); len(links) > 0 {
			b.WriteString("\nDesign: " + strings.Join(links, ", ") + "\n")
		}
		if len(c.Apps) > 0 {
			if c.Default != "" {
				b.WriteString("\n")
			}
			for _, app := range sortedKeys(c.Apps) {
				b.WriteString(bullet("", app+": "+rebaseWithDesign(p, c.Apps[app], project.SourceFile(r), file)))
			}
		}
	}
	if !found {
		b.WriteString("\nNo rulings yet.\n")
	}

	b.WriteString("\n## Primer\n\n")
	pr := p.Primers[pf]
	if pr != nil {
		b.WriteString(primerProse(p, pr, pf, file))
	}
	if pr != nil && len(pr.Lines) > 0 {
		for _, l := range pr.Lines {
			// Both IDs are schema-validated lowercase slugs.
			anchor := `<a id="primer-` + pf + "-" + l.ID + `"></a>`
			wrong := rebaseWithDesign(p, l.Wrong, pr.File, file)
			right := rebaseWithDesign(p, l.Right, pr.File, file)
			b.WriteString(bullet("", anchor+"**"+oneLine(l.ID)+"**\n- ❌ "+wrong+"\n- ✅ "+right+referenceWhy(p, l, pr.File, file)))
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

// primerProse includes a primer body when it declares linkable sections.
func primerProse(p *project.Project, pr *records.Primer, platform, file string) string {
	body := string(pr.Body)
	sections := records.PrimerSections(body)
	if len(sections) == 0 {
		return ""
	}
	var b strings.Builder
	previous := 0
	for _, section := range sections {
		b.WriteString(body[previous:section.Start])
		b.WriteString("\n<a id=\"section-" + platform + "-" + section.ID + "\"></a>\n")
		previous = section.End
	}
	b.WriteString(body[previous:])
	return strings.Trim(rebaseWithDesign(p, b.String(), pr.File, file), "\r\n") + "\n\n"
}

// referenceWhy is a primer line's Reference and Why items, each on its own
// line, when set.
func referenceWhy(p *project.Project, l records.PrimerLine, from, to string) string {
	var s string
	if l.Reference != "" {
		s += "\n- Reference: " + oneLine(rebaseWithDesign(p, l.Reference, from, to))
	}
	if l.Why != "" {
		s += "\n- Why: " + oneLine(rebaseWithDesign(p, l.Why, from, to))
	}
	return s
}
