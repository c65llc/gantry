// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package refs finds the @kind:id references a record's prose makes to other
// records, and the bare defect IDs it mentions.
package refs

import (
	"bytes"
	"regexp"
	"strings"
)

// Ref is one reference found in a text. Kind is the record kind (ruling,
// defect, pass, evidence, screen, widget, component or token), ID names the record,
// State is what follows a "~" (a Starboard screen state, as in
// @screen:cart.main~empty), Fragment is what follows a "#" and Offset is
// the byte offset in the text where the reference starts.
type Ref struct {
	Kind, ID, State, Fragment string
	Offset                    int
}

// name is an ID or fragment: it starts and ends with a letter, digit or
// underscore, so a sentence's closing "." or "," is not part of it.
const name = `[A-Za-z0-9_](?:[A-Za-z0-9._-]*[A-Za-z0-9_])?`

// state is a Starboard state name: lowercase words joined by hyphens.
const state = `[a-z0-9]+(?:-[a-z0-9]+)*`

// The design branch retains malformed spellings so lint can report them instead
// of silently skipping a design citation. A node ID may contain a slash and colon.
var typed = regexp.MustCompile(`@(ruling|defect|pass|evidence|screen|widget|component|token):(` + name + `)(?:~(` + state + `))?(?:#(` + name + `))?|@(figma|penpot|sketch):([^\s,;()\[\]<>"'@\x60]*)`)

// Find returns the references in text in the order they appear. Code spans
// and fenced code blocks are ignored. A bare defect ID is the defect prefix
// followed by digits and an optional letter b to z (the form legacy
// duplicates take); it counts as a defect reference.
func Find(text []byte, defectPrefix string) []Ref {
	return FindIn(text, defectPrefix, true)
}

// FindIn is Find, masking Markdown's code spans and fenced code blocks only
// when markdown is set. A source file's backticks are not Markdown, and a
// reference in its comments counts wherever it sits. An empty defectPrefix
// finds no bare defect IDs, as a run of digits alone is no ID.
func FindIn(text []byte, defectPrefix string, markdown bool) []Ref {
	masked := text
	if markdown {
		masked = MaskCode(text)
	}
	var out []Ref
	var spans [][2]int // the byte range of each typed ref
	for _, m := range typed.FindAllSubmatchIndex(masked, -1) {
		spans = append(spans, [2]int{m[0], m[1]})
		if m[10] >= 0 {
			id := strings.TrimRight(string(masked[m[12]:m[13]]), ".?!")
			if markdown {
				id = trimDesignEmphasis(masked[:m[0]], id)
			}
			out = append(out, Ref{Kind: string(masked[m[10]:m[11]]), ID: id, Offset: m[0]})
			continue
		}
		r := Ref{Kind: string(masked[m[2]:m[3]]), ID: string(masked[m[4]:m[5]]), Offset: m[0]}
		if m[6] >= 0 {
			r.State = string(masked[m[6]:m[7]])
		}
		if m[8] >= 0 {
			r.Fragment = string(masked[m[8]:m[9]])
		}
		out = append(out, r)
	}
	if defectPrefix == "" {
		return out
	}
	bare := regexp.MustCompile(regexp.QuoteMeta(defectPrefix) + `[0-9]+[b-z]?`)
	for _, m := range bare.FindAllIndex(masked, -1) {
		if isWordByte(masked, m[0]-1) || isWordByte(masked, m[1]) || insideTyped(spans, m[0]) {
			continue
		}
		out = append(out, Ref{Kind: "defect", ID: string(masked[m[0]:m[1]]), Offset: m[0]})
	}
	sortByOffset(out)
	return out
}

// trimDesignEmphasis recognizes a closing emphasis run only if it has an
// opening run on the same line. Other malformed suffixes remain diagnosable.
func trimDesignEmphasis(before []byte, id string) string {
	address := strings.TrimRight(id, "*_~")
	closing := id[len(address):]
	if closing == "" {
		return id
	}
	line := before[bytes.LastIndexByte(before, '\n')+1:]
	opening := bytes.LastIndex(line, []byte(closing))
	if opening < 0 || isWordByte(line, opening-1) {
		return id
	}
	after := line[opening+len(closing):]
	if len(after) != 0 && after[0] == ' ' {
		return id
	}
	return strings.TrimRight(address, ".?!")
}

// insideTyped reports whether offset falls inside a typed reference, so
// @defect:D-42 is one reference and not two.
func insideTyped(spans [][2]int, offset int) bool {
	for _, s := range spans {
		if offset >= s[0] && offset < s[1] {
			return true
		}
	}
	return false
}

// isWordByte reports whether text[i] exists and is a letter or digit.
func isWordByte(text []byte, i int) bool {
	if i < 0 || i >= len(text) {
		return false
	}
	c := text[i]
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// sortByOffset is an insertion sort: the two passes each produce an ordered
// list, so the merge is nearly sorted already.
func sortByOffset(rs []Ref) {
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].Offset < rs[j-1].Offset; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
}

// MaskCode returns a copy of text, the same length, in which fenced code
// blocks and inline code spans are blanked, so offsets still point into text.
func MaskCode(text []byte) []byte {
	out := bytes.Clone(text)
	var (
		fenceCh  byte
		fenceLen int
		para     = -1 // start of the current paragraph's prose, or -1
	)
	flush := func(end int) {
		if para >= 0 {
			maskSpans(out, para, end)
			para = -1
		}
	}
	for pos := 0; pos < len(text); {
		end := bytes.IndexByte(text[pos:], '\n')
		next := len(text)
		if end >= 0 {
			end += pos
			next = end + 1
		} else {
			end = len(text)
		}
		line := text[pos:end]
		switch ch, n := FenceOf(line); {
		case fenceCh != 0:
			blank(out, pos, end)
			if ch == fenceCh && n >= fenceLen && len(bytes.TrimLeft(bytes.TrimSpace(line), string(ch))) == 0 {
				fenceCh = 0
			}
		case ch != 0:
			flush(pos)
			blank(out, pos, end)
			fenceCh, fenceLen = ch, n
		case len(bytes.TrimSpace(line)) == 0:
			flush(pos)
		default:
			if para < 0 {
				para = pos
			}
		}
		pos = next
	}
	flush(len(text))
	return out
}

// FenceOf returns the fence character and run length when line opens or
// closes a fenced block: up to three spaces, then three or more backticks or
// tildes. It returns 0 otherwise.
func FenceOf(line []byte) (byte, int) {
	s := bytes.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	n := len(s) - len(bytes.TrimLeft(s, string(s[0])))
	if n < 3 {
		return 0, 0
	}
	return s[0], n
}

// maskSpans blanks the inline code spans in out[start:end]: a run of N
// backticks up to the next run of exactly N. An unmatched run is literal.
func maskSpans(out []byte, start, end int) {
	for i := start; i < end; {
		if out[i] != '`' {
			i++
			continue
		}
		n := runLen(out[:end], i)
		closeAt := -1
		for j := i + n; j < end; {
			if out[j] != '`' {
				j++
				continue
			}
			m := runLen(out[:end], j)
			if m == n {
				closeAt = j
				break
			}
			j += m
		}
		if closeAt < 0 {
			i += n
			continue
		}
		blank(out, i, closeAt+n)
		i = closeAt + n
	}
}

// runLen is the length of the run of backticks that starts at out[i].
func runLen(out []byte, i int) int {
	n := 0
	for i+n < len(out) && out[i+n] == '`' {
		n++
	}
	return n
}

// blank overwrites out[from:to] with spaces, keeping newlines.
func blank(out []byte, from, to int) {
	for i := from; i < to; i++ {
		if out[i] != '\n' {
			out[i] = ' '
		}
	}
}
