// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package generate

import (
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// statuses are the ledger's sections, in order.
var statuses = []struct{ status, title string }{
	{"ruled", "Ruled"}, {"proposed", "Proposed"}, {"superseded", "Superseded"}, {"retired", "Retired"},
}

// ledger is ledger.md: one table per status, then each ruling's answers.
func ledger(p *project.Project, file string) string {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n# Ledger\n\nOne row per pattern. Read its row before changing the UI it names.\n")
	rulings := sortedRulings(p)
	defects := sortedDefects(p)
	found := false
	for _, s := range statuses {
		var in []*records.Ruling
		for _, r := range rulings {
			if r.Status == s.status {
				in = append(in, r)
			}
		}
		if len(in) == 0 {
			continue
		}
		found = true
		b.WriteString("\n## " + s.title + "\n\n")
		ledgerTable(&b, p, in, defects, file)
		for _, r := range in {
			ledgerEntry(&b, p, r, file)
		}
	}
	if !found {
		b.WriteString("\nNo rulings yet.\n")
	}
	return b.String()
}

// ledgerTable writes the summary table of rs.
func ledgerTable(b *strings.Builder, p *project.Project, rs []*records.Ruling, defects []*records.Defect, file string) {
	pfs := p.Config.PlatformOrder
	head, rule := "| Pattern | Owner |", "| --- | --- |"
	for _, pf := range pfs {
		head += " " + tableCell(label(p, pf)) + " |"
		rule += " --- |"
	}
	b.WriteString(head + " Assertions | Open defects |\n" + rule + " --- | --- |\n")
	for _, r := range rs {
		row := "| " + rulingHeading(p, r, tableCell(rebaseWithDesign(p, r.Noun, project.SourceFile(r), file)), file) + " | " + tableCell(r.Owner) + " |"
		for _, pf := range pfs {
			row += " " + summaryCell(r, pf) + " |"
		}
		var links []string
		for _, d := range openDefects(defects, func(d *records.Defect) bool { return slices.Contains(d.Rulings, r.ID) }) {
			links = append(links, defectLink(d, file))
		}
		b.WriteString(row + " " + itoa(len(r.Assertions)) + " | " + listOrDash(links) + " |\n")
	}
}

// summaryCell is n/a, ✓ (an assertion holds the platform) or · for r on pf.
func summaryCell(r *records.Ruling, pf string) string {
	switch c, ok := r.Cells[pf]; {
	case ok && strings.HasPrefix(strings.TrimSpace(c.Default), "n/a"):
		return "n/a"
	case slices.ContainsFunc(r.Assertions, func(a records.Assertion) bool { return a.Platform == pf }):
		return "✓"
	}
	return "·"
}

// ledgerEntry writes r's ### section: its cells verbatim and its newest
// amendment.
func ledgerEntry(b *strings.Builder, p *project.Project, r *records.Ruling, file string) {
	b.WriteString("\n### " + oneLine(rebaseWithDesign(p, r.Noun, project.SourceFile(r), file)) + baseNote(r) + "\n\n")
	for _, pf := range p.Config.PlatformOrder {
		if c, ok := r.Cells[pf]; ok {
			b.WriteString(cellBullets(p, label(p, pf), c, project.SourceFile(r), file))
		}
	}
	if links := rulingDesignLinks(p, r, file); len(links) > 0 {
		b.WriteString("\nDesign: " + strings.Join(links, ", ") + "\n")
	}
	if a := newestAmendment(r); a != nil {
		b.WriteString("\nLatest amendment " + oneLine(a.Date) + ": " + oneLine(rebaseWithDesign(p, a.Summary, project.SourceFile(r), file)) + "\n")
	}
}

// cellBullets is the list item for one platform's cell, then one nested item
// per app variant.
func cellBullets(p *project.Project, name string, c records.Cell, from, to string) string {
	var b strings.Builder
	b.WriteString(bullet("", name+": "+rebaseWithDesign(p, c.Default, from, to)))
	for _, app := range sortedKeys(c.Apps) {
		b.WriteString(bullet("  ", app+": "+rebaseWithDesign(p, c.Apps[app], from, to)))
	}
	return b.String()
}

// newestAmendment is the amendment with the latest date, the later one in
// the file when dates tie; nil when there is none.
func newestAmendment(r *records.Ruling) *records.Amendment {
	var best *records.Amendment
	for i := range r.Amendments {
		if best == nil || r.Amendments[i].Date >= best.Date {
			best = &r.Amendments[i]
		}
	}
	return best
}
