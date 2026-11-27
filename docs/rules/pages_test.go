// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package rulepages

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPage(t *testing.T) {
	page, ok := Page("ruling-cell-blank")
	assert.True(t, ok)
	assert.Contains(t, string(page), "id: ruling-cell-blank\n")

	_, ok = Page("no-such-rule")
	assert.False(t, ok)
}
