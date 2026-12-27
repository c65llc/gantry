// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build js && wasm

package lint

import (
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/refs"
)

const nativeSketchReferences = false

func newSketchLookup(_ *project.Project) sketchLookup {
	return func(_ refs.DesignAddress) string { return "binary Sketch documents require native gantry lint" }
}
