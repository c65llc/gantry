// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"go.yaml.in/yaml/v3"
)

// ErrInvalidRulingChange identifies a refused current-answer or cell update.
var ErrInvalidRulingChange = errors.New("invalid ruling change")

// CellUpdate changes only named values; a nil app answer removes that override.
type CellUpdate struct {
	Default *string
	Apps    map[string]*string
}

func checkCellUpdates(p *project.Project, ruling *records.Ruling, updates map[string]*CellUpdate) error {
	for _, platform := range slices.Sorted(maps.Keys(updates)) {
		update := updates[platform]
		if _, ok := p.Config.Platforms[platform]; !ok {
			return fmt.Errorf("%w: cells.%s names an unknown platform. Choose a platform declared in gantry.yaml and retry", ErrInvalidRulingChange, platform)
		}
		if update == nil {
			return fmt.Errorf("%w: cells.%s must contain named default/apps changes. Enter those fields and retry", ErrInvalidRulingChange, platform)
		}
		current := ruling.Cells[platform]
		answer := current.Default
		if update.Default != nil {
			answer = *update.Default
		}
		if strings.TrimSpace(answer) == "" {
			return fmt.Errorf("%w: cells.%s.default is blank. Enter the platform answer and retry", ErrInvalidRulingChange, platform)
		}
		for _, app := range slices.Sorted(maps.Keys(update.Apps)) {
			text := update.Apps[app]
			_, existing := current.Apps[app]
			if !slices.Contains(p.Config.Apps, app) && (text != nil || !existing) {
				return fmt.Errorf("%w: cells.%s.apps.%s names an unknown app. Choose an app declared in gantry.yaml and retry", ErrInvalidRulingChange, platform, app)
			}
			if text != nil && strings.TrimSpace(*text) == "" {
				return fmt.Errorf("%w: cells.%s.apps.%s is blank. Enter an answer or reset the override and retry", ErrInvalidRulingChange, platform, app)
			}
		}
	}
	return nil
}

// Loaded ruling mappings are schema-checked and alias-free; validation requires
// a default before a missing platform cell can receive app overrides.
func applyCellUpdates(root *yaml.Node, updates map[string]*CellUpdate) {
	if len(updates) == 0 {
		return
	}
	cells := value(root, "cells")
	if cells == nil {
		cells = mapping()
		add(root, "cells", cells)
	}
	for _, platform := range slices.Sorted(maps.Keys(updates)) {
		update := updates[platform]
		cell := value(cells, platform)
		if cell == nil {
			cell = str(*update.Default)
			add(cells, platform, cell)
		}
		if cell.Kind == yaml.ScalarNode {
			// Resetting an already inherited app must preserve the scalar cell.
			if !hasAppAssignments(update.Apps) {
				if update.Default != nil {
					set(cells, platform, str(*update.Default))
				}
				continue
			}
			replacement := mapping("default", str(cell.Value))
			set(cells, platform, replacement)
			cell = value(cells, platform)
		}
		if update.Default != nil {
			set(cell, "default", str(*update.Default))
		}
		if len(update.Apps) == 0 {
			continue
		}
		apps := value(cell, "apps")
		if apps == nil {
			apps = mapping()
			add(cell, "apps", apps)
		}
		for _, app := range slices.Sorted(maps.Keys(update.Apps)) {
			if text := update.Apps[app]; text == nil {
				removeMappingValue(apps, app)
			} else {
				set(apps, app, str(*text))
			}
		}
		if len(apps.Content) == 0 {
			removeMappingValue(cell, "apps")
		}
	}
}

func hasAppAssignments(apps map[string]*string) bool {
	for _, answer := range apps {
		if answer != nil {
			return true
		}
	}
	return false
}

func removeMappingValue(mapping *yaml.Node, key string) {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			mapping.Content = append(mapping.Content[:index], mapping.Content[index+2:]...)
			return
		}
	}
}
