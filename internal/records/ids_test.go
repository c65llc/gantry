// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"slices"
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

func TestCompareDefectIDs(t *testing.T) {
	f := config.IDFormat{Prefix: "D-", Width: 4}
	ids := []string{"D-9", "zz", "D-10", "D-5_", "D-2b", "D-2", "D-0002", "D-1"}
	slices.SortFunc(ids, func(a, b string) int { return CompareDefectIDs(a, b, f) })
	assert.Equal(t, []string{"D-1", "D-0002", "D-2", "D-2b", "D-9", "D-10", "D-5_", "zz"}, ids)

	// Transitive across parsed and unparsable IDs: D-9 < D-10 < D-5_, so D-9 < D-5_.
	assert.Negative(t, CompareDefectIDs("D-9", "D-10", f))
	assert.Negative(t, CompareDefectIDs("D-10", "D-5_", f))
	assert.Negative(t, CompareDefectIDs("D-9", "D-5_", f))
	assert.Positive(t, CompareDefectIDs("D-5_", "D-9", f))
	assert.Zero(t, CompareDefectIDs("D-9", "D-9", f))
}

func TestNextDefectNumber(t *testing.T) {
	f := config.IDFormat{Prefix: "D-", Width: 4}
	assert.Equal(t, 1, NextDefectNumber(nil, f))
	assert.Equal(t, 1, NextDefectNumber([]string{"junk", "D-x"}, f))
	assert.Equal(t, 13, NextDefectNumber([]string{"D-0003", "D-0012b", "D-7", "nope"}, f))
}
