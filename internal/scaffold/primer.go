// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// NewPrimerLine adds a line to a platform's primer, creating the primer
// when there is none. It returns the file and canonical bytes without writing.
func NewPrimerLine(p *project.Project, platform string, line records.PrimerLine) (string, []byte, error) {
	if _, ok := p.Config.Platforms[platform]; !ok {
		return "", nil, fmt.Errorf("unknown platform %q", platform)
	}
	if strings.TrimSpace(line.Wrong) == "" || strings.TrimSpace(line.Right) == "" {
		return "", nil, errors.New("a primer line needs both --wrong and --right")
	}
	if p.Defects[line.Defect] == nil {
		return "", nil, fmt.Errorf("unknown defect %q", line.Defect)
	}
	if line.ID == "" {
		line.ID = primerID(line.Wrong)
	}
	if !validPrimerLineID(line.ID) {
		return "", nil, fmt.Errorf("primer line id %q must be kebab-case and start with a letter (set --id)", line.ID)
	}
	node := mapping("id", str(line.ID), "wrong", str(line.Wrong), "right", str(line.Right))
	addIf(node, "reference", line.Reference)
	addIf(node, "why", line.Why)
	add(node, "defect", str(line.Defect))
	pr := p.Primers[platform]
	if pr == nil {
		file := path.Join(p.Config.Content, "primers", platform+".md")
		if _, exists := p.Sources[file]; exists {
			return "", nil, fmt.Errorf("cannot edit %s because it did not load", file)
		}
		root := mapping("platform", str(platform), "lines", &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{node}})
		data, err := render(p, file, root, nil)
		return file, data, err
	}
	if slices.ContainsFunc(pr.Lines, func(existing records.PrimerLine) bool { return existing.ID == line.ID }) {
		return "", nil, fmt.Errorf("primer line %q already exists on %s (choose a distinct --id)", line.ID, platform)
	}
	data, err := edit(p, pr.File, func(root *yaml.Node) error {
		list := value(root, "lines")
		if list == nil {
			list = &yaml.Node{Kind: yaml.SequenceNode}
			add(root, "lines", list)
		}
		list.Style &^= yaml.FlowStyle
		list.Content = append(list.Content, node)
		return nil
	})
	return pr.File, data, err
}

func primerID(wrong string) string {
	words := records.PrimerWords(wrong)
	for len(words) > 0 && words[0][0] < 'a' {
		words = words[1:]
	}
	return strings.Join(words[:min(len(words), 4)], "-")
}

func validPrimerLineID(id string) bool {
	return kebab.MatchString(id) && id[0] >= 'a' && id[0] <= 'z'
}
