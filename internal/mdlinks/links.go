// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package mdlinks locates destinations in Markdown so the generator can
// move links without reformatting the surrounding prose.
package mdlinks

import (
	"bytes"
	"cmp"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/refs"
)

// Destination is a link or image destination, excluding its angle brackets
// (if present). Start and End are byte offsets in the original Markdown.
type Destination struct {
	Start, End int
}

// Find returns the destinations of inline links, images, and reference
// definitions, in source order.
func Find(markdown string) []Destination {
	if !strings.Contains(markdown, "[") {
		return nil
	}
	text := string(maskIndentCode(refs.MaskCode([]byte(markdown))))
	var out []Destination
	brackets := 0
	lineStart := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			if strings.TrimSpace(text[lineStart:i]) == "" {
				brackets = 0
			}
			lineStart = i + 1
		case '\\':
			if i+1 < len(text) && escapable(text[i+1]) {
				i++
			}
		case '[':
			brackets++
		case ']':
			if brackets == 0 {
				continue
			}
			brackets--
			if i+1 == len(text) {
				continue
			}
			if d, end := candidate(text, lineStart, i); end >= 0 {
				if d.End > d.Start {
					out = append(out, d)
				}
				i = end
			}
		}
	}
	return out
}

// maskIndentCode ignores indented code after a block boundary. Keep indented
// list continuations visible, as generated pages use them for per-app links.
func maskIndentCode(text []byte) []byte {
	blank, code := true, false
	listIndent := -1
	for line := range bytes.SplitSeq(text, []byte("\n")) {
		trimmed := bytes.TrimLeft(line, " \t")
		if len(bytes.TrimSpace(trimmed)) == 0 {
			blank = true
			continue
		}
		var indent int
		for _, ch := range line[:len(line)-len(trimmed)] {
			if ch == '\t' {
				indent += 4 - indent%4
			} else {
				indent++
			}
		}
		if listIndent >= 0 && indent < listIndent {
			listIndent = -1
		}
		if indent >= 4+max(listIndent, 0) && (blank || code) {
			for i := range line {
				line[i] = ' '
			}
			code, blank = true, false
			continue
		}
		code, blank = false, false
		if width := listMarkerWidth(trimmed); width > 0 {
			listIndent = indent + width
		}
	}
	return text
}

func listMarkerWidth(line []byte) int {
	if len(line) >= 2 && strings.IndexByte("-+*", line[0]) >= 0 && blockSpace(line[1]) {
		return 2
	}
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && blockSpace(line[i+1]) {
		return i + 2
	}
	return 0
}

func blockSpace(c byte) bool { return c == ' ' || c == '\t' }

func candidate(text string, lineStart, closeLabel int) (Destination, int) {
	next := closeLabel + 1
	switch text[next] {
	case '(':
		dest, after := parseDestination(text, skipSpace(text, next+1))
		if after >= 0 {
			if end := inlineEnd(text, after); end >= 0 {
				return dest, end
			}
		}
	case ':':
		// Reference definitions start a line with a single [label].
		head := strings.TrimSpace(text[lineStart:closeLabel])
		if strings.HasPrefix(head, "[") && !strings.Contains(head[1:], "[") {
			dest, after := parseDestination(text, skipSpace(text, next+1))
			if after >= 0 {
				if end := referenceEnd(text, after); end >= 0 {
					return dest, end
				}
			}
		}
	}
	return Destination{}, -1
}

func parseDestination(s string, start int) (Destination, int) {
	if start == len(s) {
		return Destination{}, -1
	}
	angle := s[start] == '<'
	if angle {
		start++
	}
	depth := 0
	for i := start; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) && escapable(s[i+1]) {
			i++
			continue
		}
		if angle {
			switch c {
			case '>':
				return Destination{start, i}, i + 1
			case '<', '\n', '\r':
				return Destination{}, -1
			}
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return Destination{start, i}, i
			}
			depth--
		case ' ', '\t', '\r', '\n':
			if depth == 0 {
				return Destination{start, i}, i
			}
			return Destination{}, -1
		case '<':
			return Destination{}, -1
		}
	}
	if angle || depth != 0 {
		return Destination{}, -1
	}
	return Destination{start, len(s)}, len(s)
}

func inlineEnd(s string, after int) int {
	i := skipSpace(s, after)
	if i == len(s) {
		return -1
	}
	if s[i] == ')' {
		return i
	}
	if i == after {
		return -1
	}
	closeTitle := titleEnd(s, i)
	if closeTitle >= 0 {
		next := skipSpace(s, closeTitle+1)
		if next < len(s) && s[next] == ')' {
			return next
		}
	}
	return -1
}

func referenceEnd(s string, after int) int {
	end := strings.IndexByte(s[after:], '\n')
	if end < 0 {
		end = len(s)
	} else {
		end += after
	}
	line := s[:end]
	i := skipSpace(line, after)
	if i == end {
		return end - 1
	}
	if i > after {
		if closeTitle := titleEnd(line, i); closeTitle >= 0 && skipSpace(line, closeTitle+1) == end {
			return end - 1
		}
	}
	return -1
}

func titleEnd(s string, start int) int {
	end := s[start]
	switch end {
	case '\'', '"':
	case '(':
		end = ')'
	default:
		return -1
	}
	for i := start + 1; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && escapable(s[i+1]):
			i++
		case s[i] == end:
			return i
		}
	}
	return -1
}

func skipSpace(s string, i int) int {
	for i < len(s) && strings.IndexByte(" \t\n\r", s[i]) >= 0 {
		i++
	}
	return i
}

func escapable(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// localPath separates a relative destination's path from its query and
// fragment, leaving absolute, repo-root and anchor-only destinations alone.
func localPath(raw string) (name, suffix string, relative bool) {
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' && i+1 < len(raw) && escapable(raw[i+1]) {
			i++
			continue
		}
		if c == '?' || c == '#' {
			name, suffix = raw[:i], raw[i:]
			break
		}
	}
	if suffix == "" {
		name = raw
	}
	first, _, _ := strings.Cut(name, "/")
	return name, suffix, name != "" && name[0] != '/' && !strings.Contains(first, ":")
}

// Resolve returns a relative destination's decoded project path. The
// caller checks it against the project root and file system.
func Resolve(raw, from string) (string, bool) {
	name, _, relative := localPath(raw)
	if !relative {
		return "", false
	}
	var unescaped strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] == '\\' && i+1 < len(name) && escapable(name[i+1]) {
			i++
		}
		unescaped.WriteByte(name[i])
	}
	decoded, err := url.PathUnescape(unescaped.String())
	if err != nil {
		decoded = unescaped.String()
	}
	return path.Join(path.Dir(from), decoded), true
}

// Rebase changes the relative destinations in a Markdown fragment being
// moved from one document to another.
func Rebase(text, from, to string) string {
	if path.Dir(from) == path.Dir(to) {
		return text
	}
	var out strings.Builder
	last := 0
	for _, d := range Find(text) {
		raw := text[d.Start:d.End]
		name, suffix, ok := localPath(raw)
		if !ok {
			continue
		}
		rebased := Relative(to, path.Join(path.Dir(from), name))
		if strings.HasSuffix(name, "/") && !strings.HasSuffix(rebased, "/") {
			rebased += "/"
		}
		first, _, _ := strings.Cut(rebased, "/")
		if strings.Contains(first, ":") {
			rebased = "./" + rebased
		}
		out.WriteString(text[last:d.Start])
		out.WriteString(rebased)
		out.WriteString(suffix)
		last = d.End
	}
	out.WriteString(text[last:])
	return out.String()
}

// LinkDesign renders valid design provider citations as Markdown links without rewriting
// code, an existing link label or destination, or text inside an HTML tag.
func LinkDesign(text, penpotBase string) string {
	if refs.IsFigmaURL(text) || refs.IsPenpotURL(text) {
		if a, err := refs.ParseDesignAddress(text, penpotBase); err == nil {
			return DesignLabel(a)
		}
	}
	if !strings.Contains(text, "@figma:") && !strings.Contains(text, "@penpot:") && !strings.Contains(text, "@sketch:") {
		return text
	}
	masked := maskIndentCode(refs.MaskCode([]byte(text)))
	protected := append(Find(text), delimitedRanges(masked)...)
	slices.SortFunc(protected, func(a, b Destination) int { return cmp.Compare(a.Start, b.Start) })
	var out strings.Builder
	last, protectedIndex, protectedEnd := 0, 0, 0
	for _, r := range refs.FindIn(masked, "", true) {
		if r.Kind != "figma" && r.Kind != "penpot" && r.Kind != "sketch" {
			continue
		}
		for protectedIndex < len(protected) && protected[protectedIndex].Start <= r.Offset {
			protectedEnd = max(protectedEnd, protected[protectedIndex].End)
			protectedIndex++
		}
		if r.Offset < protectedEnd {
			continue
		}
		a, err := refs.ParseDesignAddress("@"+r.Kind+":"+r.ID, penpotBase)
		if err != nil {
			continue
		}
		out.WriteString(text[last:r.Offset])
		out.WriteString(DesignLabel(a))
		last = r.Offset + len(r.Kind) + len(r.ID) + 2
	}
	out.WriteString(text[last:])
	return out.String()
}

// DesignLabel renders a remote node as a link, or a local Sketch frame and
// document as inert, readable code spans.
func DesignLabel(a refs.DesignAddress) string {
	if a.Provider == "sketch" {
		return "Sketch frame " + sketchCodeSpan(a.Shape) + " in " + sketchCodeSpan(a.File)
	}
	return "[" + a.Citation + "](" + a.Link + ")"
}

// A frame may contain arbitrary code-span delimiters. Choose a fence longer
// than the longest run so a display name cannot change the generated Markdown.
func sketchCodeSpan(value string) string {
	longest, run := 0, 0
	for _, character := range value {
		if character == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	return fence + " " + value + " " + fence
}

// delimitedRanges conservatively preserves labels (including reference-style
// links) and HTML tags when adding links to copied Markdown prose.
func delimitedRanges(text []byte) []Destination {
	var out []Destination
	var brackets []int
	angle := -1
	for i, b := range text {
		switch b {
		case '[':
			brackets = append(brackets, i)
		case ']':
			if len(brackets) > 0 {
				start := brackets[len(brackets)-1]
				brackets = brackets[:len(brackets)-1]
				out = append(out, Destination{Start: start, End: i + 1})
			}
		case '<':
			angle = i
		case '>':
			if angle >= 0 {
				out = append(out, Destination{Start: angle, End: i + 1})
				angle = -1
			}
		}
	}
	return out
}

// Relative returns the slash path from the file from to the target to.
func Relative(from, to string) string {
	fd, td := strings.Split(path.Dir(from), "/"), strings.Split(to, "/")
	if path.Dir(from) == "." {
		fd = nil
	}
	n := 0
	for n < len(fd) && n < len(td) && fd[n] == td[n] {
		n++
	}
	parts := append(slices.Repeat([]string{".."}, len(fd)-n), td[n:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}
