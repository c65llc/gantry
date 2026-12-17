// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ReducedMode is the mode key of a token's reduced-motion value in the
// token contract: the motion axis at reduced.
const ReducedMode = "motion:reduced"

// Transition is a transition token's value: its duration and delay in
// milliseconds and its timing function's cubic-bezier control points.
type Transition struct {
	Duration, Delay float64
	Curve           [4]float64
}

// Token is one transition token of the contract: its base value, and its
// reduced-motion value when the token has one.
type Token struct {
	Name    string
	Base    Transition
	Reduced *Transition
}

// For is the value a trace taken with reduced motion on (or off) is held
// to: the reduced value when there is one, else the base.
func (t Token) For(reduced bool) Transition {
	if reduced && t.Reduced != nil {
		return *t.Reduced
	}
	return t.Base
}

// Contract is the transition tokens of an Airframe token contract
// (tokens.json, version 1), by name, and the file they were read from.
// Problems says why the contract of each other project that should have
// been read beside it could not be: its animations are held to tokens
// that may not be theirs, so a gate reports each.
type Contract struct {
	File     string
	Tokens   map[string]Token
	Problems []string
}

// Names is the contract's token names, sorted.
func (c Contract) Names() []string {
	names := make([]string, 0, len(c.Tokens))
	for n := range c.Tokens {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// ParseContract reads the transition tokens of a version 1 token contract.
// Tokens of other types are skipped; a transition token whose value (or
// reduced value) is not a duration, delay and cubic-bezier is an error,
// as is a file that is not version 1.
func ParseContract(file string, data []byte) (Contract, error) {
	var doc struct {
		Version int `json:"version"`
		Tokens  map[string]struct {
			Type  string                     `json:"type"`
			Value json.RawMessage            `json:"value"`
			Modes map[string]json.RawMessage `json:"modes"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), &doc); err != nil {
		return Contract{}, fmt.Errorf("%s is not a token contract: %v", file, err)
	}
	if doc.Version != 1 {
		return Contract{}, fmt.Errorf("%s is token contract version %d, and Gantry reads version 1", file, doc.Version)
	}
	c := Contract{File: file, Tokens: map[string]Token{}}
	for name, t := range doc.Tokens {
		if t.Type != "transition" {
			continue
		}
		base, err := transitionValue(t.Value)
		if err != nil {
			return Contract{}, fmt.Errorf("%s: token %s: %v", file, name, err)
		}
		tok := Token{Name: name, Base: base}
		if raw, ok := t.Modes[ReducedMode]; ok {
			reduced, err := transitionValue(raw)
			if err != nil {
				return Contract{}, fmt.Errorf("%s: token %s (%s): %v", file, name, ReducedMode, err)
			}
			tok.Reduced = &reduced
		}
		c.Tokens[name] = tok
	}
	return c, nil
}

// transitionValue reads a resolved DTCG transition value.
func transitionValue(raw json.RawMessage) (Transition, error) {
	var v struct {
		Duration       *dimension  `json:"duration"`
		Delay          *dimension  `json:"delay"`
		TimingFunction *[4]float64 `json:"timingFunction"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return Transition{}, fmt.Errorf("not a transition value: %v", err)
	}
	if v.Duration == nil || v.Delay == nil || v.TimingFunction == nil {
		return Transition{}, errors.New("a transition value needs duration, delay and timingFunction")
	}
	dur, err := v.Duration.millis()
	if err != nil {
		return Transition{}, err
	}
	del, err := v.Delay.millis()
	if err != nil {
		return Transition{}, err
	}
	return Transition{Duration: dur, Delay: del, Curve: *v.TimingFunction}, nil
}

// dimension is a DTCG duration: a value and a unit, ms or s.
type dimension struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

func (d dimension) millis() (float64, error) {
	switch d.Unit {
	case "ms":
		return d.Value, nil
	case "s":
		return d.Value * 1000, nil
	}
	return 0, fmt.Errorf("duration unit %q is not ms or s", d.Unit)
}

// LocateContract is the token contract of the Airframe project in folder
// root, as a path in fsys: the first platform in airframe.yaml, in file
// order, whose emit list holds json gives its out (a mapping's json entry,
// or a scalar out when json is its only format), or
// <content>/generated/json/tokens.json. Starboard finds it the same way.
func LocateContract(fsys fs.FS, root string) (string, error) {
	cfg := path.Join(root, "airframe.yaml")
	data, err := fs.ReadFile(fsys, cfg)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", cfg, err)
	}
	var af struct {
		Content   string
		Platforms yaml.Node
	}
	if err := yaml.Unmarshal(data, &af); err != nil {
		return "", fmt.Errorf("%s is not valid YAML: %v", cfg, err)
	}
	content := af.Content
	if content == "" {
		content = "design-system"
	}
	p := &af.Platforms
	for i := 0; p.Kind == yaml.MappingNode && i+1 < len(p.Content); i += 2 {
		var plat struct {
			Emit yaml.Node
			Out  yaml.Node
		}
		if err := p.Content[i+1].Decode(&plat); err != nil {
			continue
		}
		emit := emitList(&plat.Emit)
		if !slices.Contains(emit, "json") {
			continue
		}
		switch out := plat.Out; out.Kind {
		case yaml.MappingNode:
			var m map[string]string
			if err := out.Decode(&m); err == nil && m["json"] != "" {
				return within(root, m["json"])
			}
		case yaml.ScalarNode:
			if len(emit) == 1 && out.Value != "" {
				return within(root, out.Value)
			}
		}
		return within(root, path.Join(content, "generated", "json", "tokens.json"))
	}
	return "", fmt.Errorf("%s: no platform emits json, so there is no token contract; add json to a platform's emit list and run airframe build", cfg)
}

// emitList is a platform's emit: a scalar or a list of formats.
func emitList(n *yaml.Node) []string {
	switch n.Kind {
	case yaml.ScalarNode:
		return []string{n.Value}
	case yaml.SequenceNode:
		var out []string
		for _, e := range n.Content {
			out = append(out, e.Value)
		}
		return out
	}
	return nil
}

// within joins name under root, refusing a path that leaves the project.
func within(root, name string) (string, error) {
	joined := path.Join(root, name)
	if path.IsAbs(name) || !fs.ValidPath(joined) || strings.HasPrefix(joined, "../") {
		return "", fmt.Errorf("the token contract %s is not inside the project", name)
	}
	return joined, nil
}
