// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/c65llc/gantry/internal/config"
)

var dFormat = config.IDFormat{Prefix: "D-", Width: 4}

func TestParseDefectID(t *testing.T) {
	tests := []struct {
		id     string
		num    int
		suffix string
		ok     bool
	}{
		{"D-10", 10, "", true},
		{"D-0042", 42, "", true},
		{"D-249b", 249, "b", true},
		{"D-249z", 249, "z", true},
		{"D-249a", 0, "", false},
		{"D-249B", 0, "", false},
		{"D-249bc", 0, "", false},
		{"D-", 0, "", false},
		{"D-b", 0, "", false},
		{"X-10", 0, "", false},
		{"D-1x2", 0, "", false},
		{"d-10", 0, "", false},
		{"", 0, "", false},
		{"D-99999999999999999999", 0, "", false},
	}
	for _, tt := range tests {
		num, suffix, ok := ParseDefectID(tt.id, dFormat)
		assert.Equal(t, tt.ok, ok, tt.id)
		assert.Equal(t, tt.num, num, tt.id)
		assert.Equal(t, tt.suffix, suffix, tt.id)
	}
}

func TestParseDefectIDOtherPrefix(t *testing.T) {
	num, _, ok := ParseDefectID("BUG7", config.IDFormat{Prefix: "BUG", Width: 2})
	assert.True(t, ok)
	assert.Equal(t, 7, num)
}

func TestFormatDefectID(t *testing.T) {
	assert.Equal(t, "D-300", FormatDefectID(300, config.IDFormat{Prefix: "D-", Width: 3}))
	assert.Equal(t, "D-0007", FormatDefectID(7, dFormat))
	assert.Equal(t, "D-12345", FormatDefectID(12345, dFormat))
}
