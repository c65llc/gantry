// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"strings"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// PrimerLine is one entry in a primer's "what keeps going wrong" list. The
// admission rule is that Defect names a defect whose owes name this line.
type PrimerLine struct{ ID, Wrong, Right, Reference, Why, Defect string }

// Primer is a platform's primer: free prose in Body, and the structured
// lines in its front matter. Positions maps a YAML path (lines[0].defect) to
// its line in File.
type Primer struct {
	Platform  string
	Lines     []PrimerLine
	Body      []byte         `yaml:"-"`
	BodyLine  int            `yaml:"-"` // the file line Body starts on
	File      string         `yaml:"-"`
	Positions map[string]int `yaml:"-"`
}

// ParsePrimer reads a primer (primers/<platform>.md). The Primer is nil when
// there are diagnostics.
func ParsePrimer(file string, src []byte) (*Primer, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Primer())
	p, ds := decode[Primer](file, doc)
	if p != nil {
		p.Body, p.BodyLine, p.File, p.Positions = doc.body, doc.bodyLine, file, yamlschema.Lines(doc.root)
	}
	return p, ds
}

// PrimerWords returns the lowercase ASCII words used to suggest a line ID.
func PrimerWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}
