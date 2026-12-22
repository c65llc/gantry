// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Fact is one thing a sibling says of a record it holds, as a reader is
// shown it: what it is, and its value.
type Fact struct{ Label, Value string }

// ComponentFact is what an Airframe component file says of its component.
type ComponentFact struct{ Noun, Description string }

// maxFact is the longest token value shown, in characters.
const maxFact = 120

// maxAliases is how many aliases in a row are followed; a longer chain is a
// loop, or as good as one.
const maxAliases = 32

// tokenValue is a token's $value on one line, and its value in each mode
// that has one, by the mode's name ("dark").
type tokenValue struct {
	base  string
	modes map[string]string
}

// modeValues is the values Airframe's extension on a token gives for one
// mode each ("appearance:dark"). A value for two modes at once is left out.
func modeValues(extensions any) map[string]string {
	all, _ := extensions.(map[string]any)
	airframe, _ := all["com.c65llc.airframe"].(map[string]any)
	modes, _ := airframe["modes"].(map[string]any)
	values := map[string]string{}
	for key, v := range modes {
		if mode, ok := singleMode(key); ok {
			values[mode] = showValue(v)
		}
	}
	return values
}

// singleMode is the mode the key "appearance:dark" names, "dark"; ok is false
// for a key that names none, or two at once.
func singleMode(key string) (mode string, ok bool) {
	_, mode, ok = strings.Cut(key, ":")
	return mode, ok && mode != "" && !strings.Contains(mode, ":")
}

// fileMode is the mode key the root of the token file data gives all its
// values for ("motion:reduced"), or "" when it gives none.
func fileMode(data []byte) string {
	var root struct {
		Extensions struct {
			Airframe struct {
				Mode string `json:"mode"`
			} `json:"com.c65llc.airframe"`
		} `json:"$extensions"`
	}
	// The file is read already; one whose extension has another shape gives no mode.
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), &root); err != nil {
		return ""
	}
	return root.Extensions.Airframe.Mode
}

// themeOf is the theme the token file name sets values for, its stem under
// themes/ ("dark"), or "" for a file that sets the values themselves.
func themeOf(name string) string {
	if path.Base(path.Dir(name)) != "themes" {
		return ""
	}
	return strings.TrimSuffix(path.Base(name), ".tokens.json")
}

// setTokenValues records the values the token file name sets, those for a
// mode as a theme of that name would set them. mode is the file's own
// (fileMode), which says more than where the file is; a file for two modes at
// once sets no value. A value set twice keeps the first, in the walk's order.
func (s *Siblings) setTokenValues(name, mode string, values map[string]tokenValue) {
	theme := themeOf(name)
	if mode != "" {
		single, ok := singleMode(mode)
		if !ok {
			return
		}
		theme = single
	}
	for token, v := range values {
		s.setTokenValue(theme, token, v.base)
		for mode, value := range v.modes {
			s.setTokenValue(mode, token, value)
		}
	}
}

func (s *Siblings) setTokenValue(theme, token, value string) {
	if s.tokenValues == nil {
		s.tokenValues = map[string]map[string]string{}
	}
	if s.tokenValues[theme] == nil {
		s.tokenValues[theme] = map[string]string{}
	}
	if _, ok := s.tokenValues[theme][token]; !ok {
		s.tokenValues[theme][token] = value
	}
}

// TokenFacts is the value of the Airframe token name, through its aliases,
// then its value in each theme that gives it another one. It is empty for a
// token whose value the project does not hold, as a base's.
func (s *Siblings) TokenFacts(name string) []Fact {
	var facts []Fact
	base := s.tokenValue("", name)
	if base != "" {
		facts = append(facts, Fact{"Value", base})
	}
	for _, theme := range slices.Sorted(maps.Keys(s.tokenValues)) {
		if theme == "" {
			continue
		}
		if v := s.tokenValue(theme, name); v != "" && v != base {
			facts = append(facts, Fact{"Value in " + theme, v})
		}
	}
	return facts
}

// tokenValue is name's value in theme, else outside any theme, following
// aliases; "" when it, or a token it is an alias of, has none.
func (s *Siblings) tokenValue(theme, name string) string {
	for range maxAliases {
		v, ok := s.tokenValues[theme][name]
		if !ok {
			v = s.tokenValues[""][name]
		}
		alias, ok := aliasOf(v)
		if !ok {
			return v
		}
		name = alias
	}
	return ""
}

// aliasOf is the token the DTCG value v ("{sand.50}") stands for, as Airframe names it.
func aliasOf(v string) (string, bool) {
	inner, ok := strings.CutPrefix(v, "{")
	if !ok || !strings.HasSuffix(inner, "}") || strings.ContainsAny(inner[:len(inner)-1], "{}\" ") {
		return "", false
	}
	return strings.ReplaceAll(strings.TrimSuffix(inner, "}"), ".", "-"), true
}

// showValue is a token's $value on one line: a dimension or duration as CSS
// writes it ("44px"), a colour as its space and components, a scalar as it
// is, and anything else as JSON, cut at maxFact.
func showValue(v any) string {
	text := ""
	switch v := v.(type) {
	case string:
		text = v
	case map[string]any:
		if unit, ok := v["unit"].(string); ok && len(v) == 2 && v["value"] != nil {
			return fmt.Sprint(v["value"]) + unit
		}
		space, _ := v["colorSpace"].(string)
		if parts, ok := v["components"].([]any); ok && space != "" {
			text = space + "("
			// A derived colour is computed from another token's, as in CSS.
			if from, ok := v["from"].(string); ok {
				source, isAlias := aliasOf(from)
				if !isAlias {
					source = from
				}
				text += "from " + source + " "
			}
			for i, part := range parts {
				if i > 0 {
					text += " "
				}
				text += fmt.Sprint(part)
			}
			if alpha, ok := v["alpha"]; ok && fmt.Sprint(alpha) != "1" {
				text += " / " + fmt.Sprint(alpha)
			}
			text += ")"
		}
	}
	if text == "" {
		b, _ := json.Marshal(v) // what a JSON decoder made always encodes
		text = string(b)
	}
	if r := []rune(text); len(r) > maxFact {
		text = string(r[:maxFact]) + "…"
	}
	return text
}
