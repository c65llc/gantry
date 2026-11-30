// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"regexp"
	"strings"

	"github.com/c65llc/gantry/internal/refs"
)

// PrimerSection is an explicit marker and its location in a primer body.
type PrimerSection struct {
	ID         string
	Start, End int // marker byte range, excluding the line break
	Line       int // zero-based within the body
}

var (
	primerSectionMarker = regexp.MustCompile(`^ {0,3}<!-- gantry:section ([a-z][a-z0-9]*(?:-[a-z0-9]+)*) -->[ \t\r]*$`)
	primerHeading       = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+\S`)
)

// PrimerSections finds stable IDs declared directly above ATX headings.
// Code fences and inline code do not declare sections.
func PrimerSections(body string) []PrimerSection {
	if !strings.Contains(body, "gantry:section") {
		return nil
	}
	text := string(refs.MaskCode([]byte(body)))
	var out []PrimerSection
	start, line := 0, 0
	for current := range strings.SplitSeq(text, "\n") {
		end := start + len(current)
		if end < len(text) {
			if m := primerSectionMarker.FindStringSubmatch(current); len(m) > 0 {
				next, _, _ := strings.Cut(body[end+1:], "\n")
				if primerHeading.MatchString(next) {
					out = append(out, PrimerSection{ID: m[1], Start: start, End: end, Line: line})
				}
			}
		}
		start, line = end+1, line+1
	}
	return out
}
