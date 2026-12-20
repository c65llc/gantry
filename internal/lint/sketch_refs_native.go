//go:build !js || !wasm

// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/refs"
	"github.com/c65llc/gantry/internal/sketchref"
)

const nativeSketchReferences = true

// Cache the archive inventory and original read error once per lint run,
// even when many records cite the same document.
func newSketchLookup(p *project.Project) sketchLookup {
	type cached struct {
		inventory sketchref.Inventory
		err       error
	}
	cache := map[string]cached{}
	return func(address refs.DesignAddress) string {
		value, ok := cache[address.File]
		if !ok {
			inventory, err := sketchref.ReadFile(p.FS, address.File)
			value = cached{inventory, err}
			cache[address.File] = value
		}
		if value.err != nil {
			return value.err.Error()
		}
		if _, err := value.inventory.Resolve(address.Shape); err != nil {
			return err.Error()
		}
		return ""
	}
}
