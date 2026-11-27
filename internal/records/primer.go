// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
)

// PrimerLine is one entry in a primer's "what keeps going wrong" list. The
// admission rule is that Defect names a defect whose owes name this line.
type PrimerLine struct{ ID, Wrong, Right, Reference, Why, Defect string }

// Primer is a platform's primer: free prose in Body, and the structured
// lines in its front matter.
type Primer struct {
	Platform string
	Lines    []PrimerLine
	Body     []byte `yaml:"-"`
	File     string `yaml:"-"`
}

// ParsePrimer reads a primer (primers/<platform>.md). The Primer is nil when
// there are diagnostics.
func ParsePrimer(file string, src []byte) (*Primer, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Primer())
	p, ds := decode[Primer](file, doc)
	if p != nil {
		p.Body, p.File = doc.body, file
	}
	return p, ds
}
