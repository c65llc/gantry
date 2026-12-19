// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/c65llc/gantry/internal/refs"
)

// Ref is one reference in a text: an @kind:id reference, or a bare defect
// ID, which is Kind "defect". State is what follows a "~" (a Starboard
// screen state), or "". Fragment is what follows a "#", or "".
// Offset and Length are in UTF-16 code units, as an editor (or a
// JavaScript string) counts them: the reference is
// text[Offset:Offset+Length] in those units.
type Ref struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	State    string `json:"state"`
	Fragment string `json:"fragment"`
	Offset   int    `json:"offset"`
	Length   int    `json:"length"`
}

// Refs returns the references in text in the order they appear, as lint
// finds them in a record's prose: @ruling, @defect, @pass, @evidence,
// @screen, @widget, @component, @token and @figma references, and bare defect IDs, the
// defectPrefix followed by digits (and an optional letter b to z). An
// empty defectPrefix finds no bare IDs. markdown says whether text is
// Markdown, a record file: then its code spans and fenced code blocks are
// skipped, as lint skips them. A source file is not Markdown, so pass
// false for one: the references in its comments count, backticks or not.
// It never fails: text with nothing in it gives [].
func Refs(text, defectPrefix string, markdown bool) []Ref {
	out := []Ref{}
	b := []byte(text)
	units := 0 // UTF-16 length of b[:at]
	at := 0
	for _, r := range refs.FindIn(b, defectPrefix, markdown) {
		units += utf16Len(b[at:r.Offset])
		at = r.Offset
		n := len(r.ID) // a bare defect ID
		if typed := "@" + r.Kind + ":"; strings.HasPrefix(text[r.Offset:], typed) {
			n += len(typed)
			if r.State != "" {
				n += len("~" + r.State)
			}
			if r.Fragment != "" {
				n += len("#" + r.Fragment)
			}
		}
		out = append(out, Ref{
			Kind: r.Kind, ID: r.ID, State: r.State, Fragment: r.Fragment,
			Offset: units, Length: utf16Len(b[r.Offset : r.Offset+n]),
		})
	}
	return out
}

// utf16Len is how many UTF-16 code units b's text takes. An invalid byte
// counts as one unit, as the U+FFFD that replaces it does.
func utf16Len(b []byte) int {
	n := 0
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		n += utf16.RuneLen(r)
	}
	return n
}
