// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"iter"
	"slices"
	"strings"
)

// closeEnough is how alike two names must be, from 0 to 1, for one to be
// offered for the other: three of four words shared, or one letter in four
// different, is; two of the three words is not.
const closeEnough = 0.72

// closest is the name most like the name want, or "" when none is close
// enough. Of two as close, it is the first in the alphabet.
func closest(want string, names iter.Seq[string]) string {
	best, score := "", closeEnough
	for _, name := range slices.Sorted(names) {
		if s := alike(want, name); s > score {
			best, score = name, s
		}
	}
	return best
}

// alike is how alike two names are: by the words they share, as a rename
// keeps most of them, or by their letters, as a slip does.
func alike(a, b string) float64 {
	return max(sharedWords(a, b), 1-float64(edits(a, b))/float64(max(len(a), len(b), 1)))
}

// sharedWords is the share of a's and b's words that the other has too.
func sharedWords(a, b string) float64 {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '.' || r == '_' })
	}
	left, right := split(a), split(b)
	total, shared := len(left)+len(right), 0
	for _, word := range left {
		if at := slices.Index(right, word); at >= 0 {
			shared++
			right = slices.Delete(right, at, at+1)
		}
	}
	return 2 * float64(shared) / float64(max(total, 1))
}

// edits is how many letters to add, remove or change to turn a into b.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			change := diagonal
			if a[i] != b[j] {
				change++
			}
			diagonal = row[j+1]
			row[j+1] = min(change, row[j+1]+1, row[j]+1)
		}
	}
	return row[len(b)]
}
