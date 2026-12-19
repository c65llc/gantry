// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// Assertion names the test, check or function that holds a ruling or
// discharges a defect. Kind is ui-test, unit-test, gate-check or geometry-fn.
// Platform is a configured platform, or core.
type Assertion struct{ Kind, Ref, Platform string }

// Replaces says what an amendment replaces. None is the explicit form,
// `replaces: none`, for an amendment that replaces nothing.
type Replaces struct {
	Ruling, Pass, Section string
	None                  bool
}

// UnmarshalYAML reads the scalar none, or {ruling, pass, section}.
func (r *Replaces) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*r = Replaces{None: n.Value == "none"}
		return nil
	}
	var m struct{ Ruling, Pass, Section string }
	if err := n.Decode(&m); err != nil {
		return err
	}
	*r = Replaces{Ruling: m.Ruling, Pass: m.Pass, Section: m.Section}
	return nil
}

// Accepts is drift an amendment accepts. With Screen, a screen's drift
// from its design comp: a fidelity score up to Score passes the fidelity
// gate. With Token, an Airframe transition token's drift in measured
// traces: the motion gate passes an animation held to it while its
// duration and delay drift at most Duration and Delay milliseconds and its
// curve's control points at most Curve (each nil keeps the gate's own
// tolerance).
type Accepts struct {
	Screen string
	Score  float64
	Token  string
	// Duration, Delay and Curve are the motion drift accepted for Token.
	Duration, Delay, Curve *float64
}

// Amendment is one change to a ruling's answer. Change is answer, none (an
// "Upheld" ruling) or scope. Accepts, when set, accepts a screen's drift
// from its comp.
type Amendment struct {
	Date, Pass, By, Summary, Change string
	Replaces                        Replaces
	Assertions                      []Assertion
	Evidence                        []string
	Accepts                         *Accepts
}

// Cell is a ruling's answer for one platform. A scalar is the Default; a cell
// that varies by app sets Apps too.
type Cell struct {
	Default string
	Apps    map[string]string
}

// UnmarshalYAML reads a string, or {default, apps}.
func (c *Cell) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*c = Cell{Default: n.Value}
		return nil
	}
	var m struct {
		Default string
		Apps    map[string]string
	}
	if err := n.Decode(&m); err != nil {
		return err
	}
	*c = Cell(m)
	return nil
}

// Ruling is one pattern's current answer. Apps is nil when the ruling covers
// every app. Fields holds the profile fields (box, touch, states...) that
// the config's rulings.required lists beyond the fixed ones. Lines maps a
// YAML path (cells.ios, amendments[0].replaces) to its line in File.
type Ruling struct {
	ID, Noun, Status, SupersededBy, Owner string
	Apps                                  []string
	Cells                                 map[string]Cell
	Fields                                map[string]any
	Assertions                            []Assertion
	Refs                                  []string
	// Design cites Figma nodes or Starboard screens with design comps.
	Design []string
	// Motion is the Airframe transition tokens the ruling holds, by name:
	// the motion gate's tokens for the screens it cites.
	Motion     []string
	Amendments []Amendment
	Body       []byte
	BodyLine   int // the file line Body starts on
	File       string
	Lines      map[string]int
	// Base is the name of the base project the ruling was read from (see
	// gantry.yaml's extends), "" for the project's own. A base ruling is
	// read-only: its File is under extends/<name>/.
	Base string
}

// rulingFixed are the keys every ruling may have, whatever the profile.
var rulingFixed = []string{
	"id", "noun", "status", "supersededBy", "apps", "owner", "cells", "assertions", "refs", "design", "motion", "amendments",
}

// appList is a ruling's apps: all (nil), or a list.
type appList []string

// UnmarshalYAML reads the scalar all, or a list of app names.
func (a *appList) UnmarshalYAML(n *yaml.Node) error {
	*a = nil
	if n.Kind == yaml.ScalarNode {
		return nil
	}
	var l []string
	if err := n.Decode(&l); err != nil {
		return err
	}
	*a = l
	return nil
}

// ParseRuling reads a ruling (rulings/<id>.md). profileFields are the names a
// ruling may carry beyond the fixed ones, normally the config's
// RequiredRulingFields; any other key is a schema-invalid unknown key. The
// Ruling is nil when there are diagnostics.
func ParseRuling(file string, src []byte, profileFields []string) (*Ruling, []diag.Diagnostic) {
	doc := loadMarkdown(file, src, schema.Ruling())
	if doc.root == nil {
		return nil, doc.ds
	}
	if len(doc.ds) == 0 || doc.ds[0].Rule == schemaInvalid {
		doc.ds = append(doc.ds, unknownKeys(file, doc.root, profileFields)...)
	}
	raw, ds := decode[rulingRaw](file, doc)
	if raw == nil {
		return nil, ds
	}
	if raw.Fields == nil {
		raw.Fields = map[string]any{}
	}
	return &Ruling{
		ID: raw.ID, Noun: raw.Noun, Status: raw.Status, SupersededBy: raw.SupersededBy, Owner: raw.Owner,
		Apps: raw.Apps, Cells: raw.Cells, Fields: raw.Fields, Assertions: raw.Assertions, Refs: raw.Refs, Design: raw.Design, Motion: raw.Motion,
		Amendments: raw.Amendments, Body: doc.body, BodyLine: doc.bodyLine, File: file, Lines: yamlschema.Lines(doc.root),
	}, nil
}

// rulingRaw is a ruling's front matter as written. Fields takes every key
// that is not a field of its own: the profile fields.
type rulingRaw struct {
	ID, Noun, Status, Owner string
	SupersededBy            string `yaml:"supersededBy"`
	Apps                    appList
	Cells                   map[string]Cell
	Assertions              []Assertion
	Refs                    []string
	Design                  []string
	Motion                  []string
	Amendments              []Amendment
	Fields                  map[string]any `yaml:",inline"`
}

// unknownKeys reports every top-level key that is neither a fixed ruling key
// nor one of profileFields. "assertion" in the profile is the config's name
// for the assertions list, not a field.
func unknownKeys(file string, root *yaml.Node, profileFields []string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for i := 0; i+1 < len(root.Content); i += 2 {
		k := root.Content[i]
		if slices.Contains(rulingFixed, k.Value) || (k.Value != "assertion" && slices.Contains(profileFields, k.Value)) {
			continue
		}
		ds = append(ds, yamlschema.Problem(schemaInvalid, file, k.Line, k.Value,
			k.Value+": unknown key "+k.Value+" (a ruling's own fields are the fixed ones and rulings.required)"))
	}
	return ds
}
