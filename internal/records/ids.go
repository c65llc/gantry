// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package records

import (
	"cmp"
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

// CompareDefectIDs orders two defect IDs: those that parse by number, then
// suffix (D-2, D-2b, D-10), then text (D-0002 before D-2); every ID that does
// not parse after all that do, by text. It is a total order, so sorting by it
// is stable across any mix of IDs.
func CompareDefectIDs(a, b string, f config.IDFormat) int {
	an, as, aok := ParseDefectID(a, f)
	bn, bs, bok := ParseDefectID(b, f)
	switch {
	case aok && bok:
		return cmp.Or(cmp.Compare(an, bn), cmp.Compare(as, bs), cmp.Compare(a, b))
	case aok:
		return -1
	case bok:
		return 1
	}
	return cmp.Compare(a, b)
}

// NextDefectNumber is one past the highest number any of names carries (a
// suffixed D-249b counts as 249), or 1 when none parses. names should hold
// the loaded IDs and the stems of the defect files, so that a file that did
// not load still holds its number.
func NextDefectNumber(names []string, f config.IDFormat) int {
	most := 0
	for _, name := range names {
		if n, _, ok := ParseDefectID(name, f); ok {
			most = max(most, n)
		}
	}
	return most + 1
}
