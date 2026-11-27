// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package diag

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDocsURL(t *testing.T) {
	assert.Equal(t, "https://gantry.c65llc.com/rules/ruling-cell-blank/", DocsURL("ruling-cell-blank"))
}

func TestSortStable(t *testing.T) {
	ds := []Diagnostic{
		{Rule: "b", File: "b.md", Line: 3, Path: "p", Message: "m"},
		{Rule: "a", File: "c.md", Line: 1},
		{Rule: "b", File: "b.md", Line: 3, Path: "a", Message: "z"},
		{Rule: "a", File: "b.md", Line: 3, Path: "z"},
		{Rule: "b", File: "b.md", Line: 3, Path: "a", Message: "y"},
		{Rule: "z", File: "b.md", Line: 2},
	}
	Sort(ds)
	want := []Diagnostic{
		{Rule: "z", File: "b.md", Line: 2},
		{Rule: "b", File: "b.md", Line: 3, Path: "a", Message: "y"},
		{Rule: "b", File: "b.md", Line: 3, Path: "a", Message: "z"},
		{Rule: "b", File: "b.md", Line: 3, Path: "p", Message: "m"},
		{Rule: "a", File: "b.md", Line: 3, Path: "z"},
		{Rule: "a", File: "c.md", Line: 1},
	}
	assert.Equal(t, want, ds)
	again := append([]Diagnostic(nil), ds...)
	Sort(again)
	assert.Equal(t, ds, again)
}

func TestRungOrder(t *testing.T) {
	assert.Equal(t, []Rung{RungSchema, RungRefs, RungAssertions, RungOwes, RungHistory, RungGates, RungEvidence}, RungOrder)
	assert.Equal(t, Rung("schema"), RungSchema)
	assert.Equal(t, Rung("evidence"), RungEvidence)
}
