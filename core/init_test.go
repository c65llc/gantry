// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"testing"

	"github.com/c65llc/gantry/internal/diag"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitShouldReturnAProjectThatLintsFormatsAndGeneratesClean(t *testing.T) {
	for _, name := range append([]string{""}, InitProfiles...) {
		files, err := Init(name)
		require.NoError(t, err, name)
		assert.Contains(t, files, "gantry.yaml")
		assert.Contains(t, files, "docs/design/rulings/.gitkeep")
		assert.Contains(t, files, "docs/design/generated/ledger.md")
		assert.Contains(t, files[".gitattributes"], "* text=auto eol=lf\n")

		result, err := Lint(files, LintOptions{Strict: true})
		require.NoError(t, err)
		for _, d := range result.Diagnostics {
			assert.Equal(t, diag.Info, d.Severity, "%s: %s", name, d.Message)
		}
		formatted, err := Format(files)
		require.NoError(t, err)
		assert.Empty(t, formatted, name)
		generated, err := Generate(files)
		require.NoError(t, err)
		assert.Empty(t, generated.Write, name)
		assert.Empty(t, generated.Remove, name)
	}
}

func TestInitShouldDefaultToTheMinimalProfile(t *testing.T) {
	empty, err := Init("")
	require.NoError(t, err)
	minimal, err := Init("minimal")
	require.NoError(t, err)
	assert.Equal(t, minimal, empty)
}

func TestInitShouldRefuseAnUnknownProfile(t *testing.T) {
	files, err := Init("nope")
	require.ErrorIs(t, err, ErrInitProfile)
	assert.ErrorContains(t, err, "choose one of reference, minimal")
	assert.Nil(t, files)
}

func TestInitShouldReturnAFreshMapEachCall(t *testing.T) {
	a, err := Init("minimal")
	require.NoError(t, err)
	a["gantry.yaml"] = "changed"
	b, err := Init("minimal")
	require.NoError(t, err)
	assert.NotEqual(t, "changed", b["gantry.yaml"])
}
