// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package storybook

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// regexEnd consumes the literal as one token, including escaped characters,
// character classes and flags. Its caller has already distinguished division.
func regexEnd(source string, start int) (int, error) {
	inClass := false
	for cursor := start + 1; cursor < len(source); {
		r, size := utf8.DecodeRuneInString(source[cursor:])
		cursor += size
		switch r {
		case '\r', '\n', '\u2028', '\u2029':
			return 0, fmt.Errorf("unterminated regular-expression literal")
		case '\\':
			if cursor < len(source) {
				escaped, size := utf8.DecodeRuneInString(source[cursor:])
				if escaped == '\r' || escaped == '\n' || escaped == '\u2028' || escaped == '\u2029' {
					return 0, fmt.Errorf("unterminated regular-expression literal")
				}
				cursor += size
			}
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				for cursor < len(source) && ((source[cursor] >= 'a' && source[cursor] <= 'z') || (source[cursor] >= 'A' && source[cursor] <= 'Z')) {
					cursor++
				}
				return cursor, nil
			}
		}
	}
	return 0, fmt.Errorf("unterminated regular-expression literal")
}

// isJSXStart identifies markup in an expression position, keeping ordinary
// comparisons and the unambiguous TypeScript generic-arrow comma form as code.
func isJSXStart(source string, start int) bool {
	if start+1 >= len(source) {
		return false
	}
	if source[start+1] == '>' {
		return true
	}
	r, _ := utf8.DecodeRuneInString(source[start+1:])
	if !unicode.IsLetter(r) && r != '_' && r != '$' {
		return false
	}
	_, end := jsxName(source, start+1)
	end = skipJSXSpace(source, end)
	return end < len(source) && source[end] != ','
}

func jsxName(source string, start int) (string, int) {
	cursor := start
	for cursor < len(source) {
		r, size := utf8.DecodeRuneInString(source[cursor:])
		if !identifierRune(r) && r != '.' && r != ':' && r != '-' {
			break
		}
		cursor += size
	}
	return source[start:cursor], cursor
}

func skipJSXSpace(source string, cursor int) int {
	for cursor < len(source) {
		r, size := utf8.DecodeRuneInString(source[cursor:])
		if !unicode.IsSpace(r) {
			break
		}
		cursor += size
	}
	return cursor
}

// jsxEnd keeps all render-body markup opaque. Nested elements and JavaScript
// attribute/child expressions are checked without evaluating their contents.
func jsxEnd(source string, start, depth int) (int, error) {
	if depth > maxNesting {
		return 0, fmt.Errorf("CSF JSX nesting exceeds %d", maxNesting)
	}
	name, cursor := jsxName(source, start+1)
	cursor, selfClosing, err := jsxAttributes(source, cursor, depth)
	if err != nil || selfClosing {
		return cursor, err
	}
	for cursor < len(source) {
		var err error
		switch {
		case strings.HasPrefix(source[cursor:], "</"):
			closing, end := jsxName(source, cursor+2)
			end = skipJSXSpace(source, end)
			if closing != name || end >= len(source) || source[end] != '>' {
				return 0, fmt.Errorf("mismatched JSX closing element")
			}
			return end + 1, nil
		case source[cursor] == '<':
			if !isJSXStart(source, cursor) {
				return 0, fmt.Errorf("invalid nested JSX element")
			}
			cursor, err = jsxEnd(source, cursor, depth+1)
		case source[cursor] == '{':
			_, cursor, err = lexCode(source, cursor+1, depth+1, true)
		default:
			cursor++
		}
		if err != nil {
			return 0, err
		}
	}
	return 0, fmt.Errorf("unterminated JSX element")
}

func jsxAttributes(source string, cursor, depth int) (int, bool, error) {
	for cursor < len(source) {
		switch {
		case strings.HasPrefix(source[cursor:], "/>"):
			return cursor + 2, true, nil
		case source[cursor] == '>':
			return cursor + 1, false, nil
		case source[cursor] == '\'' || source[cursor] == '"':
			end := strings.IndexByte(source[cursor+1:], source[cursor])
			if end < 0 {
				return 0, false, fmt.Errorf("unterminated JSX attribute")
			}
			cursor += end + 2
		case source[cursor] == '{':
			_, end, err := lexCode(source, cursor+1, depth+1, true)
			if err != nil {
				return 0, false, err
			}
			cursor = end
		case source[cursor] == '<':
			return 0, false, fmt.Errorf("unsupported JSX attribute syntax")
		default:
			cursor++
		}
	}
	return 0, false, fmt.Errorf("unterminated JSX opening element")
}
