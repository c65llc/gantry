// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrimerSections(t *testing.T) {
	assert.Empty(t, PrimerSections("### No marker."))
	text := "<!-- gantry:section old -->\n### New name\n\n" +
		"~~~md\n<!-- gantry:section fenced -->\n### Example\n~~~\n\n" +
		"<!-- gantry:section orphan -->\nNo heading.\n" +
		"<!-- gantry:section later -->\r\n### Another\r\n" +
		"`<!-- gantry:section inline -->`\n### Example\n" +
		"<!-- gantry:section too-late -->"
	got := PrimerSections(text)
	require.Len(t, got, 2)
	assert.Equal(t, "old", got[0].ID)
	assert.Equal(t, "<!-- gantry:section old -->", text[got[0].Start:got[0].End])
	assert.Equal(t, "later", got[1].ID)
	assert.Equal(t, 10, got[1].Line)
}
