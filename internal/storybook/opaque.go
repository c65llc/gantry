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
	first := skipJSXSpace(source, start+1)
	if first >= len(source) {
		return false
	}
	if source[first] == '>' {
		return true
	}
	r, _ := utf8.DecodeRuneInString(source[first:])
	if !unicode.IsLetter(r) && r != '_' && r != '$' {
		return false
	}
	name, end := jsxName(source, first)
	if name == "const" && genericArrow(source, start) {
		return false // <const T,>(value: T) => value
	}
	end = skipJSXSpace(source, end)
	if end >= len(source) || source[end] == ',' || source[end] == '=' {
		return false
	}
	if source[end] == '>' && genericArrow(source, start) {
		return false
	}
	if strings.HasPrefix(source[end:], "extends") {
		after := end + len("extends")
		if after < len(source) && !identifierRune(rune(source[after])) && genericArrow(source, start) {
			return false
		}
	}
	return true
}

// A JSX opening element can resemble TypeScript generic parameters. Only
// classify the ambiguous spelling as a generic arrow when a complete parameter
// list is followed by the function parameters and arrow.
func genericArrow(source string, start int) bool {
	end := lookaheadPair(source, start, '<', '>')
	if end < 0 {
		return false
	}
	end = skipJSXSpace(source, end)
	if end >= len(source) || source[end] != '(' {
		return false
	}
	end = lookaheadPair(source, end, '(', ')')
	if end < 0 {
		return false
	}
	end = skipJSXSpace(source, end)
	if strings.HasPrefix(source[end:], "=>") {
		return true
	}
	return end < len(source) && source[end] == ':' && arrowAfterType(source, end+1)
}

// arrowAfterType reports whether a return-type annotation, which starts at
// cursor, is followed by the arrow. A type can hold semicolons and arrows of
// its own within brackets; outside them, a semicolon ends the statement. A JSX
// closing tag anywhere means this was markup.
func arrowAfterType(source string, cursor int) bool {
	closers := map[byte]byte{'{': '}', '(': ')', '[': ']', '<': '>'}
	for cursor < len(source) {
		end := opaqueEnd(source, cursor)
		if closing, opens := closers[source[cursor]]; opens {
			end = lookaheadPair(source, cursor, source[cursor], closing)
			if end < 0 {
				return false
			}
		}
		switch {
		case strings.Contains(source[cursor:end], "</"):
			return false
		case end > cursor:
			cursor = end
		case strings.HasPrefix(source[cursor:], "=>"):
			return true
		case strings.IndexByte(";})]", source[cursor]) >= 0:
			return false
		default:
			cursor++
		}
	}
	return false
}

// opaqueEnd is the offset after the quotation or comment at cursor, or cursor
// itself when neither starts there. An unterminated one ends the source.
func opaqueEnd(source string, cursor int) int {
	switch source[cursor] {
	case '\'', '"', '`':
		for end := cursor + 1; end < len(source); end++ {
			switch source[end] {
			case '\\':
				end++
			case source[cursor]:
				return end + 1
			}
		}
		return len(source)
	default:
		return commentEnd(source, cursor)
	}
}

// commentEnd is opaqueEnd for comments alone.
func commentEnd(source string, cursor int) int {
	switch {
	case strings.HasPrefix(source[cursor:], "/*"):
		end := strings.Index(source[cursor+2:], "*/")
		if end < 0 {
			return len(source)
		}
		return cursor + end + 4
	case strings.HasPrefix(source[cursor:], "//"):
		return lineEnd(source, cursor)
	}
	return cursor
}

// lookaheadPair recognizes the delimiters of a generic parameter or argument
// list without publishing tokens or interpreting types. Quotes and comments
// can contain apparent delimiters that do not close the list, and so can the
// regular expressions in parameter defaults. One left open means this was markup.
func lookaheadPair(source string, start int, opening, closing byte) int {
	depth := 0
	previous := start // the last character outside space and comments
	for cursor := start; cursor < len(source); cursor++ {
		if end := commentEnd(source, cursor); end > cursor {
			cursor = end - 1
			continue
		}
		if end := opaqueEnd(source, cursor); end > cursor {
			cursor = end - 1
			previous = cursor
			continue
		}
		if source[cursor] == '/' && regexFollows(source[start:previous+1]) {
			end, err := regexEnd(source, cursor)
			if err != nil {
				return -1
			}
			cursor = end - 1
			previous = cursor
			continue
		}
		if strings.IndexByte(" \t\r\n", source[cursor]) < 0 {
			previous = cursor
		}
		switch source[cursor] {
		case opening:
			depth++
		case closing:
			if closing == '>' && cursor > start && source[cursor-1] == '=' {
				continue // function arrow inside a type constraint
			}
			depth--
			if depth == 0 {
				return cursor + 1
			}
		}
	}
	return -1
}

// regexFollows reports whether a slash after this code starts a regular
// expression rather than a division or a closing tag.
func regexFollows(code string) bool {
	before := strings.TrimRightFunc(code, identifierRune)
	if word := code[len(before):]; word != "" {
		return expressionFollows(word) && !strings.HasSuffix(before, ".")
	}
	if strings.HasSuffix(code, ">") {
		return strings.HasSuffix(code, "=>")
	}
	return !strings.HasSuffix(code, "<") && expressionFollows(code[len(code)-1:])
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

// skipJSXSpace skips the space and comments between the parts of a tag.
func skipJSXSpace(source string, cursor int) int {
	for cursor < len(source) {
		if end := commentEnd(source, cursor); end > cursor {
			cursor = end
			continue
		}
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
func jsxEnd(source string, start, depth int, language syntax) (int, error) {
	if depth > maxNesting {
		return 0, fmt.Errorf("CSF JSX nesting exceeds %d", maxNesting)
	}
	name, cursor := jsxName(source, skipJSXSpace(source, start+1))
	cursor = skipJSXSpace(source, cursor)
	if name != "" && cursor < len(source) && source[cursor] == '<' {
		cursor = lookaheadPair(source, cursor, '<', '>')
		if cursor < 0 {
			return 0, fmt.Errorf("unterminated JSX component type arguments")
		}
	}
	cursor, selfClosing, err := jsxAttributes(source, cursor, depth, language)
	if err != nil || selfClosing {
		return cursor, err
	}
	for cursor < len(source) {
		var err error
		switch {
		case strings.HasPrefix(source[cursor:], "</"):
			closing, end := jsxName(source, skipJSXSpace(source, cursor+2))
			end = skipJSXSpace(source, end)
			if closing != name || end >= len(source) || source[end] != '>' {
				return 0, fmt.Errorf("mismatched JSX closing element")
			}
			return end + 1, nil
		case source[cursor] == '<':
			if !isJSXStart(source, cursor) {
				return 0, fmt.Errorf("invalid nested JSX element")
			}
			cursor, err = jsxEnd(source, cursor, depth+1, language)
		case source[cursor] == '{':
			_, cursor, err = lexCode(source, cursor+1, depth+1, language, true)
		default:
			cursor++
		}
		if err != nil {
			return 0, err
		}
	}
	return 0, fmt.Errorf("unterminated JSX element")
}

func jsxAttributes(source string, cursor, depth int, language syntax) (int, bool, error) {
	awaitsValue := false
	for cursor < len(source) {
		if end := commentEnd(source, cursor); end > cursor {
			cursor = end
			continue
		}
		isValue := awaitsValue
		awaitsValue = source[cursor] == '=' || (isValue && strings.IndexByte(" \t\r\n", source[cursor]) >= 0)
		switch {
		case isValue && source[cursor] == '<' && isJSXStart(source, cursor):
			// An element can be a value without braces: icon=<Icon />.
			end, err := jsxEnd(source, cursor, depth+1, language)
			if err != nil {
				return 0, false, err
			}
			cursor = end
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
			_, end, err := lexCode(source, cursor+1, depth+1, language, true)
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
