// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// PrimerRef names a line in a platform's primer.
type PrimerRef struct{ Platform, Line string }

// Owe is one thing a defect owes before it can close. Kind is gate,
// primer, assertion or amendment, and exactly one of the other fields is
// set to match: Assertion, Primer, Gate (a check, "gate#check-id") or
// Amendment (the amendment that is owed, "<ruling-id>@<date>", for example
// "mobile-tab-bar@2026-09-15").
type Owe struct {
	Kind      string
	Assertion *Assertion
	Primer    *PrimerRef
	Gate      string
	Amendment string
}

// UnmarshalYAML reads {kind, ref}, decoding ref by kind.
func (o *Owe) UnmarshalYAML(n *yaml.Node) error {
	var m struct {
		Kind string
		Ref  yaml.Node
	}
	if err := n.Decode(&m); err != nil {
		return err
	}
	*o = Owe{Kind: m.Kind}
	switch m.Kind {
	case "assertion":
		o.Assertion = new(Assertion)
		return m.Ref.Decode(o.Assertion)
	case "primer":
		o.Primer = new(PrimerRef)
		return m.Ref.Decode(o.Primer)
	case "gate":
		return m.Ref.Decode(&o.Gate)
	case "amendment":
		return m.Ref.Decode(&o.Amendment)
	}
	return fmt.Errorf("unknown owe kind %q", m.Kind)
}

// Defect is a seen defect. Lines maps a YAML path (owes[0].ref) to its line
// in File.
type Defect struct {
	ID, Title, Severity, Class, Status, Issue string
	Source                                    string `yaml:"source,omitempty" json:",omitempty"`
	LegacyDuplicateOf                         string `yaml:"legacyDuplicateOf"`
	WontfixReason                             string `yaml:"wontfixReason"`
	Platforms, Apps, Rulings, Frames          []string
	Owes                                      []Owe
	Body                                      []byte         `yaml:"-"`
	BodyLine                                  int            `yaml:"-"` // the file line Body starts on
	File                                      string         `yaml:"-"`
	Lines                                     map[string]int `yaml:"-"`
}

// ParseDefect reads a defect (defects/<id>.md). The Defect is nil when there
// are diagnostics.
func ParseDefect(file string, src []byte) (*Defect, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Defect())
	d, ds := decode[Defect](file, doc)
	if d != nil {
		d.Body, d.BodyLine, d.File, d.Lines = doc.body, doc.bodyLine, file, yamlschema.Lines(doc.root)
	}
	return d, ds
}
