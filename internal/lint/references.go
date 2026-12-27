// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/project"
)

// Reference is what a reference the records make leads to.
type Reference struct {
	// Broken is why it leads nowhere, as ref-unresolved says it; "" when it resolves.
	Broken string
	// Nearest is the reference with the most similar name, for a broken one; "" when none is close.
	Nearest string
	// Title is what a sibling calls the record, and Facts what it says of it.
	Title string
	Facts []project.Fact
}

// References maps each reference p's records make, as written, to what it
// leads to: every one that does not resolve, and every one to a sibling's
// record. A reference to a sibling that Gantry could not check is left out.
func References(p *project.Project) map[string]Reference {
	out := map[string]Reference{}
	lookup := newSketchLookup(p)
	for _, c := range citations(p) {
		text := c.text()
		if _, seen := out[text]; seen || c.Kind == "figma" || c.invalid != "" || unchecked(p, c) || c.Kind == "sketch" && !nativeSketchReferences {
			continue
		}
		c.design = false // whether the screen has a comp is the design entry's problem, not the reference's
		if why := missing(p, c, lookup); why != "" {
			out[text] = Reference{Broken: why, Nearest: nearest(p, c)}
			continue
		}
		if sibling(c) == siblingNone {
			continue
		}
		out[text] = found(p, c)
	}
	return out
}

// found is what the sibling that owns c's record says of it.
func found(p *project.Project, c cite) Reference {
	s := &p.Siblings
	switch c.Kind {
	case "token":
		return Reference{Facts: s.TokenFacts(c.ID)}
	case "component":
		of := s.ComponentFacts[c.ID]
		r := Reference{Title: of.Noun}
		if of.Description != "" {
			r.Facts = append(r.Facts, project.Fact{Label: "Description", Value: of.Description})
		}
		return r
	}
	r := Reference{Title: s.Titles[c.Kind+":"+c.ID]}
	if c.Fragment != "" {
		r.Facts = append(r.Facts, project.Fact{Label: "Region", Value: c.Fragment})
	}
	if c.State != "" {
		r.Facts = append(r.Facts, project.Fact{Label: "State", Value: c.State})
	}
	if c.Kind == "screen" {
		r.Facts = append(r.Facts, project.Fact{Label: "Status", Value: statusText(s.Statuses[c.ID])})
	}
	return r
}

// statusText is a screen's status in words: one, or one for each platform.
func statusText(s project.Status) string {
	if len(s.Per) == 0 {
		return cmp.Or(s.All, project.Shipped)
	}
	var each []string
	for _, platform := range slices.Sorted(maps.Keys(s.Per)) {
		each = append(each, platform+" "+s.Per[platform])
	}
	return strings.Join(each, ", ")
}

// nearest is the reference c most likely meant: c with its ID, or the part
// after the # or ~ when only that is wrong, changed to the closest name there is.
func nearest(p *project.Project, c cite) string {
	s := &p.Siblings
	regions, known := s.Screens[c.ID]
	if c.Kind == "widget" {
		regions, known = s.Widgets[c.ID]
	}
	if known {
		if c.State != "" && !slices.Contains(s.States[c.ID], c.State) {
			c.State = closest(c.State, slices.Values(s.States[c.ID]))
			if c.State == "" {
				return ""
			}
			return c.text()
		}
		if c.Fragment = closest(c.Fragment, maps.Keys(regions)); c.Fragment == "" {
			return ""
		}
		return c.text()
	}
	switch c.Kind {
	case "ruling":
		c.ID = closest(c.ID, maps.Keys(p.Rulings))
	case "token":
		c.ID = closest(strings.ReplaceAll(c.ID, ".", "-"), maps.Keys(s.Tokens))
	case "component":
		c.ID = closest(c.ID, maps.Keys(s.Components))
	case "screen":
		c.ID = closest(c.ID, maps.Keys(s.Screens))
		c.State, c.Fragment = "", ""
	case "widget":
		c.ID = closest(c.ID, maps.Keys(s.Widgets))
		c.Fragment = ""
	default:
		return "" // a defect, pass or frame ID is a number: one near it is another record
	}
	if c.ID == "" {
		return ""
	}
	return c.text()
}
