// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
)

// Siblings is what Gantry found of the other tools in the family in the same
// repository. Screens maps each Starboard screen ID to the names of its
// regions; it is nil when there is no starboard.yaml, no screens.yaml, or the
// registry could not be read. Airframe is true when airframe.yaml exists.
type Siblings struct {
	Screens  map[string]map[string]bool
	Airframe bool
}

// starboardContent is where Starboard keeps screens.yaml when its
// starboard.yaml names no content directory.
const starboardContent = "docs/flows"

// loadSiblings detects the siblings. Starboard's registry is decoded
// leniently, reading only the region names: a registry that cannot be read
// is one sibling-unreadable info and no screens, never a failure.
func (p *Project) loadSiblings() ([]diag.Diagnostic, error) {
	exists, err := p.exists("airframe.yaml")
	if err != nil {
		return nil, err
	}
	p.Siblings.Airframe = exists

	cfg, err := fs.ReadFile(p.FS, "starboard.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name, why := StarboardRegistry(cfg)
	if why != "" {
		return unreadable("starboard.yaml", why), nil
	}
	data, err := fs.ReadFile(p.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Sources[name] = data
	screens, err := parseScreens(data)
	if err != nil {
		return unreadable(name, err.Error()), nil
	}
	p.Siblings.Screens = screens
	return nil, nil
}

// StarboardRegistry is the path of the screens.yaml the starboard.yaml cfg
// names, under its content directory (docs/flows when it names none). why
// says what is wrong when cfg cannot be read or names an invalid directory;
// name is then "".
func StarboardRegistry(cfg []byte) (name, why string) {
	var sb struct{ Content string }
	if err := yaml.Unmarshal(cfg, &sb); err != nil {
		return "", err.Error()
	}
	content := starboardContent
	if sb.Content != "" {
		content = path.Clean(sb.Content)
	}
	if strings.Contains(content, `\`) || !fs.ValidPath(content) {
		return "", fmt.Sprintf("content %s must be a relative path inside the project", sb.Content)
	}
	return path.Join(content, "screens.yaml"), ""
}

// exists reports whether name is a file in the project.
func (p *Project) exists(name string) (bool, error) {
	_, err := fs.Stat(p.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// unreadable is the info that a sibling's file could not be read.
func unreadable(file, why string) []diag.Diagnostic {
	d := problem("sibling-unreadable", file, "", "ignoring the Starboard registry: "+why)
	d.Severity = diag.Info
	return []diag.Diagnostic{d}
}

// region is the part of a Starboard layout region Gantry reads.
type region struct {
	Name     string
	Children []region
	Item     *region
}

// parseScreens collects each screen's region names from screens.yaml: the
// default layout and every layouts override, recursively through children and
// list items.
func parseScreens(data []byte) (map[string]map[string]bool, error) {
	var doc struct {
		Screens map[string]struct {
			Layout  []region
			Layouts map[string][]region
		}
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(doc.Screens))
	for id, s := range doc.Screens {
		names := map[string]bool{}
		collect(names, s.Layout)
		for _, l := range s.Layouts {
			collect(names, l)
		}
		out[id] = names
	}
	return out, nil
}

// collect adds the named regions of rs, and of their children and items.
func collect(names map[string]bool, rs []region) {
	for _, r := range rs {
		if r.Name != "" {
			names[r.Name] = true
		}
		collect(names, r.Children)
		if r.Item != nil {
			collect(names, []region{*r.Item})
		}
	}
}
