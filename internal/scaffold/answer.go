// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// ErrNotReady is a proposed ruling marked as ruled while it still lacks
// something a ruled ruling needs; its message lists what is missing.
var ErrNotReady = errors.New("the ruling is not ready to be marked as ruled")

// ErrSettled is an answer written over a ruling that is no longer proposed:
// a settled answer changes by amendment.
var ErrSettled = errors.New("the ruling is not proposed")

// Answer is what AnswerRuling writes: omitted fields are kept.
type Answer struct {
	// Owner names who owns the ruling; "" keeps the current owner.
	Owner string
	// Body replaces the current Markdown answer; nil keeps it.
	Body *string
	// Cells updates named platform rules, as AmendContent does.
	Cells map[string]*CellUpdate
	// Fields sets the project's own ruling fields (rulings.required in
	// gantry.yaml) by name. A value is text, a number, or a YAML list or
	// mapping written on one line, such as [rest, pressed]; "" clears it.
	Fields map[string]string
	// Assertions are added to the ones the ruling has.
	Assertions []records.Assertion
	// Ruled settles the ruling: its status becomes ruled, and an amendment
	// dated Date (YYYY-MM-DD) records when, and By whom if given.
	Ruled    bool
	By, Date string
}

// AnswerRuling writes the answer of the proposed ruling rulingID, keeping it
// proposed or, with a.Ruled, settling it. It returns ErrSettled for a ruling
// that is not proposed, ErrBaseRuling for a base's, ErrInvalidRulingChange
// for an unknown platform, app or field, a blank cell or a field value that
// does not parse, and ErrNotReady, listing what is missing, when a.Ruled
// leaves the ruling without an answer, a rule for each platform, a field the
// project requires, or an assertion.
func AnswerRuling(p *project.Project, rulingID string, a Answer) (file string, data []byte, err error) {
	r, ok := p.Rulings[rulingID]
	if !ok {
		return "", nil, fmt.Errorf("no ruling %s", rulingID)
	}
	if err := ReadOnly(r); err != nil {
		return "", nil, err
	}
	if r.Status != "proposed" {
		return "", nil, fmt.Errorf("%w: %s is %s, so its answer changes by amendment", ErrSettled, r.ID, r.Status)
	}
	if err := checkCellUpdates(p, r, a.Cells); err != nil {
		return "", nil, err
	}
	fields, err := fieldNodes(p, a.Fields)
	if err != nil {
		return "", nil, err
	}
	if a.Ruled {
		if missing := missingAnswer(p, r, a); len(missing) > 0 {
			return "", nil, fmt.Errorf("%w: it needs %s", ErrNotReady, strings.Join(missing, ", "))
		}
	}
	data, err = editWithBody(p, r.File, a.Body, func(root *yaml.Node) error {
		if a.Owner != "" {
			set(root, "owner", str(a.Owner))
		}
		applyCellUpdates(root, a.Cells)
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			if fields[name] == nil {
				remove(root, name)
				continue
			}
			set(root, name, fields[name])
		}
		if err := appendAssertions(root, a.Assertions); err != nil || !a.Ruled {
			return err
		}
		set(root, "status", str("ruled"))
		node := mapping("date", str(a.Date))
		addIf(node, "by", a.By)
		add(node, "summary", str("Ruled."))
		add(node, "change", str("answer"))
		add(node, "replaces", str("none"))
		return appendAmendment(root, node)
	})
	return r.File, data, err
}

// missingAnswer lists what ruling r, with a applied, lacks to be ruled.
func missingAnswer(p *project.Project, r *records.Ruling, a Answer) []string {
	var missing []string
	body := string(r.Body)
	if a.Body != nil {
		body = *a.Body
	}
	if strings.TrimSpace(body) == "" {
		missing = append(missing, "an answer")
	}
	for _, platform := range p.Config.PlatformOrder {
		rule := r.Cells[platform].Default
		if update := a.Cells[platform]; update != nil && update.Default != nil {
			rule = *update.Default
		}
		if strings.TrimSpace(rule) == "" {
			missing = append(missing, "a rule for "+platform)
		}
	}
	if slices.Contains(p.Config.RequiredRulingFields, "owner") && strings.TrimSpace(a.Owner) == "" && strings.TrimSpace(r.Owner) == "" {
		missing = append(missing, "an owner")
	}
	for _, name := range answerFields(p) {
		text, ok := a.Fields[name]
		if !ok {
			text = currentField(r, name)
		}
		if strings.TrimSpace(text) == "" {
			missing = append(missing, "a value for "+name)
		}
	}
	if len(r.Assertions)+len(a.Assertions) == 0 {
		missing = append(missing, "an assertion: the test, gate check or function that holds it")
	}
	return missing
}

// currentField is what r has for field name, "" for nothing.
func currentField(r *records.Ruling, name string) string {
	switch name {
	case "noun":
		return r.Noun
	case "design":
		return strings.Join(r.Design, ", ")
	}
	if r.Fields[name] == nil {
		return ""
	}
	return fmt.Sprint(r.Fields[name])
}

// answerFields are the ruling fields the project requires that Answer.Fields
// sets: all but the ones Answer has a field of its own for.
func answerFields(p *project.Project) []string {
	fixed := []string{"owner", "cells", "assertion", "assertions"}
	return slices.DeleteFunc(slices.Clone(p.Config.RequiredRulingFields), func(name string) bool { return slices.Contains(fixed, name) })
}

// listFields are the answer fields the ruling schema takes only as a list of
// strings, even of one.
var listFields = []string{"design", "motion", "refs"}

// fieldNodes reads each field's text as the YAML value it is written as, nil
// for a cleared field: its key goes, as an empty value would not fit the
// type the schema gives it.
func fieldNodes(p *project.Project, fields map[string]string) (map[string]*yaml.Node, error) {
	known := answerFields(p)
	nodes := make(map[string]*yaml.Node, len(fields))
	for name, text := range fields {
		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("%w: %s is not a field rulings.required lists in gantry.yaml", ErrInvalidRulingChange, name)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			nodes[name] = nil
			continue
		}
		if name == "noun" {
			nodes[name] = str(text)
			continue
		}
		node, err := fieldNode(text)
		if err != nil {
			return nil, fmt.Errorf("%w: %s is not a complete list or mapping; close its brackets, as in [rest, pressed]", ErrInvalidRulingChange, name)
		}
		if slices.Contains(listFields, name) {
			if node, err = stringList(node, text); err != nil {
				return nil, fmt.Errorf("%w: %s must be a list of names, as in [rest, pressed]", ErrInvalidRulingChange, name)
			}
		}
		nodes[name] = node
	}
	return nodes, nil
}

// stringList is node as the list of strings the schema takes: text alone is
// a list of one, and a number in a list is its text. A mapping, or a list
// that holds one, is refused, as a ruling written with it could not be read
// back.
func stringList(node *yaml.Node, text string) (*yaml.Node, error) {
	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: node.Style}
	if node.Kind == yaml.ScalarNode {
		list.Content = []*yaml.Node{str(text)}
		return list, nil
	}
	if node.Kind != yaml.SequenceNode || len(node.Content) == 0 {
		return nil, errNotStringList
	}
	for _, entry := range node.Content {
		if entry.Kind != yaml.ScalarNode || entry.Tag == "!!null" || strings.TrimSpace(entry.Value) == "" {
			return nil, errNotStringList
		}
		list.Content = append(list.Content, str(entry.Value))
	}
	return list, nil
}

// errNotStringList says a value is no list of strings.
var errNotStringList = errors.New("not a list of strings")

// fieldNode is a field's value: a number, a bracketed list or mapping, or
// else the text as it is, whatever YAML would make of it.
func fieldNode(text string) (*yaml.Node, error) {
	var doc yaml.Node
	err := yaml.Unmarshal([]byte(text), &doc)
	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") {
		if err != nil {
			return nil, err
		}
		return doc.Content[0], nil
	}
	if err == nil && len(doc.Content) == 1 {
		if tag := doc.Content[0].Tag; tag == "!!int" || tag == "!!float" {
			return doc.Content[0], nil
		}
	}
	return str(text), nil
}

// appendAssertions adds to the assertions of the ruling in root.
func appendAssertions(root *yaml.Node, assertions []records.Assertion) error {
	if len(assertions) == 0 {
		return nil
	}
	list := value(root, "assertions")
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		set(root, "assertions", list)
	}
	if list.Kind != yaml.SequenceNode {
		return errors.New("assertions is not a list")
	}
	list.Style &^= yaml.FlowStyle
	for _, assertion := range assertions {
		list.Content = append(list.Content, assertionNode(assertion))
	}
	return nil
}

// appendAmendment adds node to the amendments of the ruling in root.
func appendAmendment(root, node *yaml.Node) error {
	cur := value(root, "amendments")
	switch {
	case cur == nil:
		add(root, "amendments", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{node}})
	case cur.Kind == yaml.SequenceNode:
		cur.Style &^= yaml.FlowStyle
		cur.Content = append(cur.Content, node)
	default:
		return errors.New("amendments is not a list")
	}
	return nil
}
