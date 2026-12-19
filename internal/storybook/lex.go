// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package storybook resolves the static CSF forms checked against the committed
// Storybook indexes. It never runs the source or loads a Storybook project.
package storybook

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type token struct {
	text            string
	lineBreakBefore bool
	close           int
}

const maxSourceBytes = 2 << 20
const maxNesting = 128

func lex(source string) ([]token, error) {
	if len(source) > maxSourceBytes || !utf8.ValidString(source) {
		return nil, fmt.Errorf("CSF must be valid UTF-8 and at most 2 MiB")
	}
	var out []token
	var open []int
	previousEnd := 0
	for cursor := 0; cursor < len(source); {
		start := cursor
		r, size := utf8.DecodeRuneInString(source[cursor:])
		cursor += size
		switch {
		case unicode.IsSpace(r):
			continue
		case strings.HasPrefix(source[start:], "//"):
			if end := strings.IndexByte(source[cursor:], '\n'); end >= 0 {
				cursor += end
			} else {
				cursor = len(source)
			}
			continue
		case strings.HasPrefix(source[start:], "/*"):
			end := strings.Index(source[start+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unterminated block comment")
			}
			cursor = start + 2 + end + 2
			continue
		case r == '\'' || r == '"' || r == '`':
			var err error
			cursor, err = quotedEnd(source, start)
			if err != nil {
				return nil, err
			}
		case identifierRune(r):
			for cursor < len(source) {
				next, width := utf8.DecodeRuneInString(source[cursor:])
				if !identifierRune(next) {
					break
				}
				cursor += width
			}
		default:
			if strings.HasPrefix(source[start:], "...") {
				cursor = start + 3
			} else if strings.HasPrefix(source[start:], "=>") {
				cursor = start + 2
			}
		}
		text := source[start:cursor]
		index := len(out)
		out = append(out, token{text: text, lineBreakBefore: strings.ContainsAny(source[previousEnd:start], "\r\n"), close: -1})
		previousEnd = cursor
		switch text {
		case "{", "(", "[":
			open = append(open, index)
			if len(open) > maxNesting {
				return nil, fmt.Errorf("CSF delimiter nesting exceeds %d", maxNesting)
			}
		case "}", ")", "]":
			if len(open) == 0 {
				return nil, fmt.Errorf("unexpected closing delimiter %s", text)
			}
			top := open[len(open)-1]
			if strings.Index("{([", out[top].text) != strings.Index("})]", text) {
				return nil, fmt.Errorf("mismatched delimiter %s", text)
			}
			out[top].close = index
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return nil, fmt.Errorf("unclosed CSF delimiter")
	}
	return out, nil
}

func identifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'
}

func quotedEnd(source string, start int) (int, error) {
	quote := source[start]
	for cursor := start + 1; cursor < len(source); cursor++ {
		switch source[cursor] {
		case '\\':
			cursor++
		case quote:
			return cursor + 1, nil
		case '\r', '\n':
			if quote != '`' {
				return 0, fmt.Errorf("unterminated string literal")
			}
		}
	}
	return 0, fmt.Errorf("unterminated string or template literal")
}

func literal(token string) (string, bool) {
	if len(token) < 2 || (token[0] != '\'' && token[0] != '"') {
		return "", false
	}
	var value strings.Builder
	remainder := token[1 : len(token)-1]
	for len(remainder) != 0 {
		r, _, tail, err := strconv.UnquoteChar(remainder, token[0])
		if err != nil {
			return "", false
		}
		value.WriteRune(r)
		remainder = tail
	}
	return value.String(), true
}

func next(tokens []token, index int) int {
	if tokens[index].close >= 0 {
		return tokens[index].close + 1
	}
	return index + 1
}
