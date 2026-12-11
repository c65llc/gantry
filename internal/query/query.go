// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package query reads a loaded project as a set of records: it finds one by
// its reference, lists the records that match a small expression, and says
// which records cite one. It reads only the loaded project.
package query

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// The record kinds. A frame is an entry of the evidence manifest; a primer
// is identified by its platform.
const (
	Ruling = "ruling"
	Defect = "defect"
	Pass   = "pass"
	Frame  = "frame"
	Primer = "primer"
)

// kinds maps the plural a query names to a record kind.
var kinds = map[string]string{"rulings": Ruling, "defects": Defect, "passes": Pass, "frames": Frame}

// Record is one record of the project. Front is its front matter as plain
// values (dates are strings); for a frame it is the manifest entry. Source
// is the text that holds it, and Body the Markdown after the front matter
// (empty for a frame).
// Base names the base project a base ruling was read from, "" otherwise.
type Record struct {
	Kind, ID, File string
	Front          map[string]any
	Source, Body   []byte
	Base           string
}

// Shown is a record as `gantry show --json` prints it: its kind, ID, file,
// front matter and body.
type Shown struct {
	Kind  string         `json:"kind"`
	ID    string         `json:"id"`
	File  string         `json:"file"`
	Front map[string]any `json:"front"`
	Body  string         `json:"body"`
	// Base is the base a base ruling was read from; absent for the
	// project's own records.
	Base string `json:"base,omitempty"`
}

// Shown is r as `gantry show --json` prints it.
func (r Record) Shown() Shown {
	return Shown{Kind: r.Kind, ID: r.ID, File: r.File, Front: r.Front, Body: string(r.Body), Base: r.Base}
}

// All is every record of the project, by kind and then ID.
func All(p *project.Project) []Record {
	var out []Record
	file := func(kind, id, name string, body []byte) {
		out = append(out, Record{Kind: kind, ID: id, File: name, Front: front(p.Source(name)), Source: p.Source(name), Body: body})
	}
	for id, r := range p.Rulings {
		file(Ruling, id, r.File, r.Body)
		out[len(out)-1].Base = r.Base
	}
	for id, d := range p.Defects {
		file(Defect, id, d.File, d.Body)
	}
	for id, ps := range p.Passes {
		file(Pass, id, ps.File, ps.Body)
	}
	for id, pr := range p.Primers {
		file(Primer, id, pr.File, pr.Body)
	}
	out = append(out, frames(p)...)
	slices.SortFunc(out, func(a, b Record) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), byID(p, a, b))
	})
	return out
}

// byID orders two records of one kind by ID. Defects go in
// records.CompareDefectIDs order, as generate orders them; every other kind
// goes by text.
func byID(p *project.Project, a, b Record) int {
	if a.Kind == Defect && b.Kind == Defect {
		return records.CompareDefectIDs(a.ID, b.ID, p.Config.DefectID)
	}
	return cmp.Compare(a.ID, b.ID)
}

// front is the front matter of the Markdown record src, or nil.
func front(src []byte) map[string]any {
	node, _, _, _ := frontmatter.Split(src) // a loaded record's front matter splits
	return generic(node)
}

// generic is node as a map of plain values.
func generic(node *yaml.Node) map[string]any {
	v, _ := yamlschema.Generic(node) // a loaded record has no duplicate key
	m, _ := v.(map[string]any)
	return m
}

// frames are the entries of the evidence manifest.
func frames(p *project.Project) []Record {
	name := path.Join(p.Config.Content, "evidence", "manifest.yaml")
	var doc yaml.Node
	if _ = yaml.Unmarshal(p.Sources[name], &doc); len(doc.Content) == 0 {
		return nil // no manifest (a loaded one parses)
	}
	root := doc.Content[0]
	var out []Record
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "frames" {
			for _, item := range root.Content[i+1].Content {
				m := generic(item)
				id, _ := m["id"].(string)
				block := *item
				block.Style &^= yaml.FlowStyle
				out = append(out, Record{Kind: Frame, ID: id, File: name, Front: m, Source: encode(&block)})
			}
		}
	}
	return out
}

// Run lists the records an expression selects, as their front-matter objects
// sorted by ID. The expression is a kind (rulings, defects, passes or
// frames) followed by any number of field=value terms, all of which must
// hold. A field the kind does not have is an error that lists the ones it
// has; a defect's platform, app, ruling and frame stand for its lists. A scalar field matches when its text is the value; a list field
// when any element is.
func Run(p *project.Project, expr string) ([]any, error) {
	words := strings.Fields(expr)
	if len(words) == 0 {
		return nil, errors.New("expected a query: <rulings|defects|passes|frames> (<field>=<value>)*")
	}
	kind, ok := kinds[words[0]]
	if !ok {
		return nil, fmt.Errorf("unknown kind %s; query rulings, defects, passes or frames", words[0])
	}
	type term struct{ field, value string }
	var terms []term
	valid := fields(p, kind)
	for _, w := range words[1:] {
		field, value, ok := strings.Cut(w, "=")
		if !ok || field == "" {
			return nil, fmt.Errorf("term %q is not field=value", w)
		}
		if list, ok := aliases[kind][field]; ok {
			field = list
		}
		if !slices.Contains(valid, field) {
			return nil, &FieldError{Field: field, Kind: words[0], Valid: valid, Schema: schemaFields(kind)}
		}
		terms = append(terms, term{field, value})
	}
	out := []any{}
	for _, r := range All(p) {
		if r.Kind == kind && !slices.ContainsFunc(terms, func(t term) bool { return !matches(r.Front[t.field], t.value) }) {
			out = append(out, r.Front)
		}
	}
	return out, nil
}

// aliases maps, by kind, a singular field name to the list field it stands
// for: a defect's platform=ios is platforms=ios.
var aliases = map[string]map[string]string{
	Defect: {"platform": "platforms", "app": "apps", "ruling": "rulings", "frame": "frames"},
}

// FieldError is a query term naming a field its kind does not have. Field
// is the field as the term names it (after aliasing) and Kind the plural
// the query names. Valid is every field the kind has, sorted; Schema is
// those of them the record schema defines, without the profile fields
// gantry.yaml's rulings.required adds, which are free text.
type FieldError struct {
	Field, Kind   string
	Valid, Schema []string
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("unknown field %s for %s; its fields are %s", e.Field, e.Kind, strings.Join(e.Valid, ", "))
}

// fields is every field a record of kind can have, sorted: its schema's
// properties, and for a ruling the profile fields rulings.required adds.
func fields(p *project.Project, kind string) []string {
	out := schemaFields(kind)
	if kind == Ruling {
		out = append(out, slices.DeleteFunc(slices.Clone(p.Config.RequiredRulingFields), func(f string) bool { return f == "assertion" })...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// schemaFields is the properties of kind's record schema, sorted.
func schemaFields(kind string) []string {
	var props map[string]*jsonschema.Schema
	switch kind {
	case Ruling:
		props = schema.Ruling().Properties
	case Defect:
		props = schema.Defect().Properties
	case Pass:
		props = schema.Pass().Properties
	default: // Frame
		props = schema.Manifest().Properties["frames"].Items2020.Properties
	}
	return slices.Sorted(maps.Keys(props))
}

// matches reports whether the front-matter value v is value, or holds it.
func matches(v any, value string) bool {
	switch v := v.(type) {
	case nil, map[string]any:
		return false
	case []any:
		return slices.ContainsFunc(v, func(e any) bool { return matches(e, value) })
	default:
		return fmt.Sprint(v) == value
	}
}

// Find resolves ref to a record: "kind:id" or "@kind:id" (kind is ruling,
// defect, pass, evidence or frame, or primer), or a bare ID, which is looked
// for among rulings, defects, passes, frames and primers in that order.
func Find(p *project.Project, ref string) (Record, bool) {
	ref = strings.TrimPrefix(ref, "@")
	kind, id, typed := strings.Cut(ref, ":")
	if typed {
		if kind == "evidence" {
			kind = Frame
		}
		if !slices.Contains([]string{Ruling, Defect, Pass, Frame, Primer}, kind) {
			return Record{}, false
		}
	}
	for _, r := range All(p) {
		if typed && r.Kind == kind && r.ID == id {
			return r, true
		}
	}
	if typed {
		return Record{}, false
	}
	for _, k := range []string{Ruling, Defect, Pass, Frame, Primer} {
		for _, r := range All(p) {
			if r.Kind == k && r.ID == ref {
				return r, true
			}
		}
	}
	return Record{}, false
}

// CitedBy is every other record that cites target, in its body or in a
// field that names it, by kind and then ID.
func CitedBy(p *project.Project, target Record) []Record {
	return CitedByIndex(p)[target.Kind+":"+target.ID]
}

// CitedByIndex is CitedBy for every record at once, keyed "<kind>:<id>" of
// the cited record: one pass over the project instead of one per record. A
// record never cites itself, is listed once per target however often it
// cites it, and the citers of a target are in All order. A record nobody
// cites has no key.
func CitedByIndex(p *project.Project) map[string][]Record {
	out := map[string][]Record{}
	for _, r := range All(p) {
		self := r.Kind + ":" + r.ID
		seen := map[string]bool{self: true}
		for _, want := range cites(p, r) {
			if !seen[want] {
				seen[want] = true
				out[want] = append(out[want], r)
			}
		}
	}
	return out
}

// cites is the "kind:id" of every record r cites.
func cites(p *project.Project, r Record) []string {
	var out []string
	typed := func(text string) {
		for _, ref := range refs.Find([]byte(text), p.Config.DefectID.Prefix) {
			kind := ref.Kind
			if kind == "evidence" {
				kind = Frame
			}
			out = append(out, kind+":"+ref.ID)
		}
	}
	typed(string(r.Body))
	named := func(kind string, v any) {
		switch v := v.(type) {
		case string:
			out = append(out, kind+":"+v)
		case []any:
			for _, e := range v {
				if s, ok := e.(string); ok {
					out = append(out, kind+":"+s)
				}
			}
		}
	}
	list := func(v any) []map[string]any {
		var items []map[string]any
		l, _ := v.([]any)
		for _, e := range l {
			if m, ok := e.(map[string]any); ok {
				items = append(items, m)
			}
		}
		return items
	}
	f := r.Front
	switch r.Kind {
	case Ruling:
		if l, ok := f["refs"].([]any); ok {
			for _, e := range l {
				s, _ := e.(string)
				typed(s)
			}
		}
		named(Ruling, f["supersededBy"])
		for _, a := range list(f["amendments"]) {
			named(Pass, a["pass"])
			named(Frame, a["evidence"])
			if rep, ok := a["replaces"].(map[string]any); ok {
				named(Ruling, rep["ruling"])
				named(Pass, rep["pass"])
			}
		}
	case Defect:
		named(Ruling, f["rulings"])
		named(Frame, f["frames"])
		named(Defect, f["legacyDuplicateOf"])
		for _, o := range list(f["owes"]) {
			if ref, _ := o["ref"].(string); o["kind"] == "amendment" {
				ruling, _, _ := strings.Cut(ref, "@")
				named(Ruling, ruling)
			}
		}
	case Pass:
		named(Ruling, f["rulings"])
		named(Defect, f["defects"])
	case Primer:
		for _, l := range list(f["lines"]) {
			named(Defect, l["defect"])
		}
	case Frame:
		named(Pass, f["pass"])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// encode is n as YAML.
func encode(n *yaml.Node) []byte {
	out, _ := yaml.Marshal(n)
	return out
}
