// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package generate

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

func itoa(n int) string { return strconv.Itoa(n) }

// sortedKeys is the keys of m, sorted.
func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// defects is defects.md: the open and fixed defects, by severity, then class,
// then ID.
func defects(p *project.Project, file string) string {
	var live []*records.Defect
	for _, d := range sortedDefects(p) {
		if d.Status == "open" || d.Status == "fixed" {
			live = append(live, d)
		}
	}
	var b strings.Builder
	b.WriteString(header + "\n# Defects\n")
	if len(live) == 0 {
		b.WriteString("\nNo open defects.\n")
		return b.String()
	}
	sevs := groupOrder(p.Config.Severities, live, func(d *records.Defect) string { return d.Severity })
	classes := groupOrder(p.Config.ClassOrder, live, func(d *records.Defect) string { return d.Class })
	for _, sev := range sevs {
		var inSev []*records.Defect
		for _, d := range live {
			if d.Severity == sev {
				inSev = append(inSev, d)
			}
		}
		if len(inSev) == 0 {
			continue
		}
		b.WriteString("\n## " + heading(sev, "(no severity)") + "\n")
		for _, cl := range classes {
			first := true
			for _, d := range inSev {
				if d.Class != cl {
					continue
				}
				if first {
					b.WriteString("\n### " + heading(cl, "(no class)") + "\n\n")
					first = false
				}
				b.WriteString(defectLine(p, d, file))
			}
		}
	}
	return b.String()
}

// heading is name, or blank when name is empty.
func heading(name, blank string) string {
	if name == "" {
		return blank
	}
	return name
}

// groupOrder is the group names, in configured order, then any other name
// the defects use, sorted, then the empty name last.
func groupOrder(configured []string, ds []*records.Defect, of func(*records.Defect) string) []string {
	out := slices.Clone(configured)
	extra := map[string]bool{}
	for _, d := range ds {
		if n := of(d); n != "" && !slices.Contains(out, n) {
			extra[n] = true
		}
	}
	out = append(out, sortedKeys(extra)...)
	return append(out, "")
}
