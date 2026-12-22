// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFigmaTokenReadsCurrentHostEnvironment(t *testing.T) {
	t.Setenv("FIGMA_TOKEN", "")
	require.Empty(t, FigmaToken())
	t.Setenv("FIGMA_TOKEN", "fixture-value")
	require.Equal(t, "fixture-value", FigmaToken())
}
