// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"strconv"
	"strings"

	"github.com/c65llc/gantry/internal/config"
)

// ParseDefectID splits a defect ID into its number and letter suffix. An ID is
// the configured prefix, one or more digits and, for a legacy duplicate, one
// suffix letter from b to z (D-249b). Width does not matter: D-10 and D-0010
// both parse as 10, because existing IDs are never re-padded.
func ParseDefectID(id string, f config.IDFormat) (num int, suffix string, ok bool) {
	rest, found := strings.CutPrefix(id, f.Prefix)
	if !found || rest == "" {
		return 0, "", false
	}
	if last := rest[len(rest)-1]; last >= 'b' && last <= 'z' {
		suffix, rest = string(last), rest[:len(rest)-1]
	}
	if rest == "" || strings.Trim(rest, "0123456789") != "" {
		return 0, "", false
	}
	num, err := strconv.Atoi(rest)
	if err != nil {
		return 0, "", false
	}
	return num, suffix, true
}

// FormatDefectID writes a new defect ID: the prefix and the number
// zero-padded to the configured width. A longer number is not truncated.
func FormatDefectID(num int, f config.IDFormat) string {
	n := strconv.Itoa(num)
	if pad := f.Width - len(n); pad > 0 {
		n = strings.Repeat("0", pad) + n
	}
	return f.Prefix + n
}
