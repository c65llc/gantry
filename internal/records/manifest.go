// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// Frame is one piece of captured evidence: its identity (SHA256, which is
// also its LFS object ID), what it shows and where it came from. ID is the
// unique label records cite it by. Kind is frame (a screenshot, and what
// "" means), clip (a recording of a transition) or trace (measured
// animation timings).
type Frame struct {
	ID, SHA256, MIME, Kind, Platform, Device, Appearance, App, Pass, Commit, Note string
	Bytes                                                                         int64
	Width, Height                                                                 int
	Dirty                                                                         bool

	// Source is capture by default, or figma with pinned design provenance.
	Source string           `yaml:"source,omitempty" json:",omitempty"`
	Figma  *FigmaProvenance `yaml:"figma,omitempty" json:",omitempty"`
}

// FigmaProvenance identifies the rendered node and the exact design revision.
type FigmaProvenance struct {
	File    string  `yaml:"file"`
	Node    string  `yaml:"node"`
	Version string  `yaml:"version"`
	Scale   float64 `yaml:"scale,omitempty"`
}

// Manifest is evidence/manifest.yaml.
type Manifest struct {
	Frames []Frame
	File   string `yaml:"-"`
}

// ParseManifest reads evidence/manifest.yaml. The Manifest is nil when there
// are diagnostics.
func ParseManifest(file string, src []byte) (*Manifest, []diag.Diagnostic) {
	root, ds := yamlschema.Decode(file, src)
	if root == nil {
		diag.Sort(ds)
		return nil, ds
	}
	if root.Kind == 0 { // an empty file: report what is missing, not a null
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Line: 1}
	}
	if ds = validate(file, schema.Manifest(), root); len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	m, ds := decode[Manifest](file, &document{root: root})
	if m != nil {
		m.File = file
	}
	return m, ds
}
