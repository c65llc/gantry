// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package storybook resolves the static CSF forms checked against the committed
// Storybook indexes. It never runs the source or loads a Storybook project.
package storybook

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type token struct {
	text            string
	lineBreakBefore bool
	close           int
}

const maxSourceBytes = 2 << 20
const maxNesting = 128

// lineTerminators are the characters that end a JavaScript line, and so a
// line comment.
const lineTerminators = "\n\r\u2028\u2029"

// lineEnd is where the line holding cursor ends: at its terminator, or at the
// end of the source.
func lineEnd(source string, cursor int) int {
	if end := strings.IndexAny(source[cursor:], lineTerminators); end >= 0 {
		return cursor + end
	}
	return len(source)
}

// syntax is what an angle bracket can mean in a source file. TypeScript's plain
// .ts has no JSX, so there one in an expression opens a type assertion or a
// generic arrow; every other supported extension can hold markup. JavaScript has
// no types, so there one after an operand is always a comparison.
type syntax struct {
	markup, types bool
}

// lex scans the CSF source named file.
func lex(file, source string) ([]token, error) {
	if len(source) > maxSourceBytes || !utf8.ValidString(source) {
		return nil, fmt.Errorf("CSF must be valid UTF-8 and at most 2 MiB")
	}
	extension := path.Ext(file)
	language := syntax{markup: extension != ".ts", types: extension == ".ts" || extension == ".tsx"}
	tokens, _, err := lexCode(source, 0, 0, language, false)
	return tokens, err
}

// lexCode scans ordinary code or a brace-delimited embedded expression. The
// same lexical context is used in templates and JSX, so body punctuation never
// escapes into the top-level CSF metadata scanner.
func lexCode(source string, cursor, depth int, language syntax, embedded bool) ([]token, int, error) {
	if depth > maxNesting {
		return nil, 0, fmt.Errorf("CSF delimiter nesting exceeds %d", maxNesting)
	}
	var out []token
	var open []openDelimiter
	var angles []openAngle
	var annotations []returnAnnotation
	var classes []classHead
	var cases []caseLabel
	labelEnd := -1
	previousEnd := cursor
	lastClosedParen := -1
	allowExpression := true
	for cursor < len(source) {
		start := cursor
		r, size := utf8.DecodeRuneInString(source[cursor:])
		cursor += size
		var err error
		switch {
		case isSpace(r):
			continue
		case strings.HasPrefix(source[start:], "//"):
			cursor = lineEnd(source, cursor)
			continue
		case strings.HasPrefix(source[start:], "/*"):
			end := strings.Index(source[start+2:], "*/")
			if end < 0 {
				return nil, 0, fmt.Errorf("unterminated block comment")
			}
			cursor = start + 2 + end + 2
			continue
		case r == '\'' || r == '"' || r == '`':
			cursor, err = quotedEndAt(source, start, depth+len(open), language)
		case r == '/' && allowExpression:
			cursor, err = regexEnd(source, start)
		case r == '<' && language.markup && allowExpression && isJSXStart(source, start):
			cursor, err = jsxEnd(source, start, depth+len(open)+1, language)
		case identifierRune(r):
			for cursor < len(source) {
				next, width := utf8.DecodeRuneInString(source[cursor:])
				if !identifierRune(next) {
					break
				}
				cursor += width
			}
		default:
			for _, punctuation := range []string{"...", "=>", "++", "--", "<<"} {
				if strings.HasPrefix(source[start:], punctuation) {
					cursor = start + len(punctuation)
					break
				}
			}
		}
		if err != nil {
			return nil, 0, err
		}
		text := source[start:cursor]
		if embedded && text == "}" && len(open) == 0 {
			return out, cursor, nil
		}
		index := len(out)
		out = append(out, token{text: text, lineBreakBefore: strings.ContainsAny(source[previousEnd:start], lineTerminators), close: -1})
		previousEnd = cursor
		previousAllowsExpression := allowExpression
		allowExpression = (expressionFollows(text) || completesStatement(out)) && (!identifierRune(r) || !isOperand(out, index))
		angles = compared(angles, out, len(open))
		if last := len(classes) - 1; last >= 0 && classes[last].index == index-1 && strings.Contains(":(=?", text) {
			classes = classes[:last] // a member named class
		} else if last >= 0 && classes[last].index == index-1 && out[index-1].text == "interface" && !identifierRune(r) {
			classes = classes[:last] // a variable named interface
		}
		switch text {
		case "class", "interface":
			if !isProperty(out, index) {
				classes = append(classes, classHead{nesting: nesting{len(open)}, index: index})
			}
		case "<":
			last := len(classes) - 1
			angles = append(angles, openAngle{
				nesting:    nesting{len(open)},
				arguments:  language.types && !previousAllowsExpression,
				parameters: last >= 0 && classes[last].depth == len(open),
			})
		case ">":
			// Closing the type arguments of an expression's type, as in
			// count as Readonly<number>, leaves an operand that can be divided.
			if top := len(angles) - 1; top >= 0 && angles[top].depth == len(open) {
				allowExpression = !angles[top].arguments
				angles = angles[:top]
			}
		case "case":
			if inStatements(open, embedded) && !isProperty(out, index) {
				cases = append(cases, caseLabel{nesting: nesting{len(open)}})
			}
		case "?":
			// Neither ?. nor ?? opens a conditional expression.
			conditional := index > 0 && out[index-1].text != "?" && (cursor == len(source) || strings.IndexByte(".?", source[cursor]) < 0)
			if last := len(cases) - 1; conditional && last >= 0 && cases[last].depth == len(open) {
				cases[last].conditionals++
			}
		case ":":
			if last := len(cases) - 1; last >= 0 && cases[last].depth == len(open) {
				cases[last].conditionals--
				if cases[last].conditionals < 0 {
					labelEnd = index
					cases = cases[:last]
				}
			} else if inStatements(open, embedded) && endsLabel(out[:index], labelEnd) {
				labelEnd = index
			}
			if index > 0 && out[index-1].text == ")" {
				if last := len(annotations) - 1; last >= 0 && annotations[last].depth == len(open) {
					annotations = annotations[:last]
				}
				annotations = append(annotations, returnAnnotation{nesting: nesting{len(open)}, parameters: lastClosedParen})
			}
		case "!":
			// TypeScript's postfix non-null assertion preserves the preceding
			// expression; prefix negation still expects its operand.
			allowExpression = previousAllowsExpression || out[index].lineBreakBefore
		case "{", "(", "[":
			delimiter := openDelimiter{index: index}
			if text == "{" {
				delimiter.scope, delimiter.statement = braceContext(out[:index], open, lastClosedParen, previousAllowsExpression, out[index].lineBreakBefore, embedded)
				last := len(annotations) - 1
				// void is an operator in an expression and a whole type here.
				if !delimiter.scope && last >= 0 && annotations[last].depth == len(open) && (!previousAllowsExpression || out[index-1].text == "void") {
					delimiter.scope = true
					delimiter.statement, _ = functionBefore(out[:index], annotations[last].parameters)
					annotations = annotations[:last]
				}
				if !delimiter.scope && inStatements(open, embedded) && opensBlock(out[index-1].text) {
					delimiter.scope, delimiter.statement = true, true
				}
				if index > 0 && labelEnd == index-1 {
					delimiter.scope, delimiter.statement = true, true
				}
				if last := len(classes) - 1; last >= 0 && classes[last].depth == len(open) && !previousAllowsExpression && out[index-1].text != "extends" {
					delimiter.scope, delimiter.statement = false, startsStatement(out, classes[last].index)
					classes = classes[:last]
				}
			}
			open = append(open, delimiter)
			if depth+len(open) > maxNesting {
				return nil, 0, fmt.Errorf("CSF delimiter nesting exceeds %d", maxNesting)
			}
		case "}", ")", "]":
			if len(open) == 0 {
				return nil, 0, fmt.Errorf("unexpected closing delimiter %s", text)
			}
			delimiter := open[len(open)-1]
			top := delimiter.index
			if strings.Index("{([", out[top].text) != strings.Index("})]", text) {
				return nil, 0, fmt.Errorf("mismatched delimiter %s", text)
			}
			out[top].close = index
			open = open[:len(open)-1]
			angles = within(angles, len(open))
			annotations = within(annotations, len(open))
			classes = within(classes, len(open))
			cases = within(cases, len(open))
			switch text {
			case ")":
				lastClosedParen = top
				allowExpression = controlHeader(out[:top])
			case "}":
				allowExpression = delimiter.statement
			}
		}
	}
	if embedded {
		return nil, 0, fmt.Errorf("unterminated embedded expression")
	}
	if len(open) > 0 {
		return nil, 0, fmt.Errorf("unclosed CSF delimiter")
	}
	return out, cursor, nil
}

// A statement block can be followed by a regex expression statement. A
// function body has a statement scope internally, even when its containing
// function expression must allow arithmetic division after its closing brace.
type openDelimiter struct {
	index            int
	scope, statement bool
}

// nesting is how many delimiters were open where a construct started.
type nesting struct {
	depth int
}

func (start nesting) startDepth() int { return start.depth }

// within drops the constructs that started inside a delimiter now closed.
func within[Construct interface{ startDepth() int }](constructs []Construct, depth int) []Construct {
	for len(constructs) > 0 && constructs[len(constructs)-1].startDepth() > depth {
		constructs = constructs[:len(constructs)-1]
	}
	return constructs
}

// An openAngle is a < which may yet open type arguments. After an operand it
// can; in expression position it opens a type assertion, whose operand follows.
type openAngle struct {
	nesting
	arguments, conditional bool
	parameters             bool // of a class or interface, which can have defaults
}

// compared drops the angle brackets at this depth that the newest token shows
// to be comparisons: no type holds an assignment, a semicolon, &&, || or ??,
// and only a conditional type, which has an extends, holds a question mark.
func compared(angles []openAngle, tokens []token, depth int) []openAngle {
	top := len(angles) - 1
	if top < 0 || angles[top].depth != depth {
		return angles
	}
	text := tokens[len(tokens)-1].text
	switch text {
	case "extends":
		angles[top].conditional = true
		return angles
	case "?":
		if angles[top].conditional {
			return angles
		}
	case "&", "|":
		if tokens[len(tokens)-2].text != text {
			return angles
		}
	case "=":
		if angles[top].parameters {
			return angles
		}
	case ";":
	default:
		return angles
	}
	for top >= 0 && angles[top].depth == depth {
		top--
	}
	return angles[:top+1]
}

// A returnAnnotation is a colon after a parameter list. The first brace to
// follow a complete type there opens the function's body.
type returnAnnotation struct {
	nesting
	parameters int
}

// A classHead is a class or interface keyword whose body has not opened yet. Its type
// parameters can hold braces of their own, each in an expression position or
// after extends.
type classHead struct {
	nesting
	index int
}

// A caseLabel is a case keyword whose colon has not come yet, past the colons
// of the conditional expressions its value holds.
type caseLabel struct {
	nesting
	conditionals int
}

// inStatements reports whether the innermost open delimiter holds statements.
func inStatements(open []openDelimiter, embedded bool) bool {
	if len(open) == 0 {
		return !embedded
	}
	return open[len(open)-1].scope
}

// endsLabel reports whether a colon after these tokens, among statements, ends
// a default label or a named one. A name can follow another label, at labelEnd.
func endsLabel(tokens []token, labelEnd int) bool {
	last := len(tokens) - 1
	if last < 0 {
		return false
	}
	if tokens[last].text == "default" {
		return true
	}
	name, _ := utf8.DecodeRuneInString(tokens[last].text)
	return identifierRune(name) && (last == 0 || last-1 == labelEnd || strings.Contains(";{}", tokens[last-1].text) ||
		tokens[last].lineBreakBefore && !expressionFollows(tokens[last-1].text))
}

// opensBlock reports whether a brace among statements, after this token, opens
// a block or a declaration's body rather than an object, a pattern or a type.
func opensBlock(previous string) bool {
	switch previous {
	case "default", "const", "let", "var", "using", "as", "satisfies", "extends", "is", "keyof":
		return false
	}
	return !expressionFollows(previous)
}

func braceContext(tokens []token, open []openDelimiter, lastClosedParen int, previousAllowsExpression, lineBreak, embedded bool) (scope, statement bool) {
	if len(tokens) == 0 {
		return !embedded, !embedded
	}
	previous := tokens[len(tokens)-1].text
	switch previous {
	case "=>":
		return true, true // an arrow function with a body cannot be divided
	case ")":
		declaration, function := functionBefore(tokens, lastClosedParen)
		// On a new line, after a call, a brace opens a block of its own.
		separate := !function && lineBreak && inStatements(open, embedded)
		return true, previousAllowsExpression || declaration || separate
	case "else", "do", "try", "finally", "catch", "static":
		return true, true
	case "{", ";":
		statements := inStatements(open, embedded)
		return statements, statements
	}
	return false, false
}

// functionBefore reports whether the parameters opening at parameterOpen are
// those of a function keyword, and whether that function is a declaration.
func functionBefore(tokens []token, parameterOpen int) (declaration, function bool) {
	before := parameterOpen - 1
	if before >= 0 && tokens[before].text == ">" {
		before = beforeTypeParameters(tokens, before)
	}
	if before < 0 {
		return false, false
	}
	if tokens[before].text != "function" {
		before-- // optional name
	}
	if before >= 0 && tokens[before].text == "*" {
		before-- // generator marker
	}
	if before < 0 || tokens[before].text != "function" {
		return false, false
	}
	if before > 0 && tokens[before-1].text == "async" {
		before--
	}
	return startsStatement(tokens, before), true
}

// startsStatement reports whether the function or class keyword at index opens
// a declaration rather than an expression.
func startsStatement(tokens []token, index int) bool {
	if index == 0 {
		return true
	}
	previous := tokens[index-1].text
	switch previous {
	case "export", "default", "declare", "abstract", ";", "{", "}":
		return true
	}
	// A line break after a complete expression ends the statement before it.
	return tokens[index].lineBreakBefore && previous != "extends" && !expressionFollows(previous)
}

// beforeTypeParameters is the index before the type parameters that end at
// closing, or -1 when nothing opens them.
func beforeTypeParameters(tokens []token, closing int) int {
	depth := 0
	for index := closing; index >= 0; index-- {
		switch tokens[index].text {
		case ">":
			depth++
		case "<":
			depth--
			if depth == 0 {
				return index - 1
			}
		}
	}
	return -1
}

func expressionFollows(text string) bool {
	switch text {
	case "{", "(", "[", ",", ";", ":", "=", "=>", "?", "!", "~", "+", "-", "*", "/", "%", "&", "|", "^", "<", ">", "<<", "...",
		"return", "throw", "case", "yield", "await", "typeof", "void", "delete", "new", "in", "of", "instanceof", "else", "do":
		return true
	default:
		return false
	}
}

// completesStatement reports whether the newest token ends a statement that
// needs no semicolon, so that a slash on the next line opens a regex: debugger,
// a break or continue with its label, a variable without a value, or an import.
func completesStatement(tokens []token) bool {
	last := len(tokens) - 1
	switch tokens[last].text {
	case "debugger", "break", "continue":
		return true
	}
	if last == 0 || tokens[last].lineBreakBefore || isProperty(tokens, last-1) {
		return false
	}
	name, _ := utf8.DecodeRuneInString(tokens[last].text)
	switch tokens[last-1].text {
	case "break", "continue", "let", "var":
		return identifierRune(name)
	case "from", "import":
		return name == '"' || name == '\''
	}
	return false
}

// isProperty reports whether a word names a member, as in args.in or
// loading?.catch. A reserved word there is not the keyword.
func isProperty(tokens []token, index int) bool {
	return index > 0 && tokens[index-1].text == "."
}

// isOperand reports whether a word that can be an operator is a name here: a
// member, or an of where a value is due, as in split(of).
func isOperand(tokens []token, index int) bool {
	return isProperty(tokens, index) || tokens[index].text == "of" && index > 0 && expressionFollows(tokens[index-1].text)
}

// controlHeader reports whether the parenthesis after these tokens holds the
// condition of a control statement, whose body follows it.
func controlHeader(tokens []token) bool {
	keyword := len(tokens) - 1
	if keyword > 0 && tokens[keyword].text == "await" {
		keyword-- // for await (const item of items)
	}
	return keyword >= 0 && controlCondition(tokens[keyword].text) && !isProperty(tokens, keyword)
}

func controlCondition(text string) bool {
	switch text {
	case "if", "while", "for", "with", "switch", "catch":
		return true
	default:
		return false
	}
}

// isSpace reports whether JavaScript reads r as white space, which unlike in Go
// includes a byte order mark.
func isSpace(r rune) bool {
	return unicode.IsSpace(r) || r == '\uFEFF'
}

func identifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'
}

// quotedEndAt keeps interpolations within their enclosing template, including
// nested templates. The lexical depth limit also bounds recursive quoting.
func quotedEndAt(source string, start, depth int, language syntax) (int, error) {
	quote := source[start]
	for cursor := start + 1; cursor < len(source); cursor++ {
		switch source[cursor] {
		case '\\':
			cursor++
			if cursor+1 < len(source) && source[cursor] == '\r' && source[cursor+1] == '\n' {
				cursor++
			}
		case quote:
			return cursor + 1, nil
		case '$':
			if quote == '`' && cursor+1 < len(source) && source[cursor+1] == '{' {
				_, end, err := lexCode(source, cursor+2, depth+1, language, true)
				if err != nil {
					return 0, err
				}
				cursor = end - 1
			}
		case '\r', '\n':
			if quote != '`' {
				return 0, fmt.Errorf("unterminated string literal")
			}
		}
	}
	return 0, fmt.Errorf("unterminated string or template literal")
}

// literal decodes JavaScript string literals, including JavaScript's identity
// escapes. Legacy numeric escapes and lone UTF-16 surrogates are refused so
// no unsupported source silently changes a Storybook identity.
func literal(text string) (string, bool) {
	if len(text) < 2 || (text[0] != '\'' && text[0] != '"') || text[len(text)-1] != text[0] {
		return "", false
	}
	var value strings.Builder
	remainder := text[1 : len(text)-1]
	for len(remainder) != 0 {
		r, size := utf8.DecodeRuneInString(remainder)
		remainder = remainder[size:]
		if r == '\\' {
			var ok bool
			r, remainder, ok = literalEscape(remainder)
			if !ok {
				return "", false
			}
		} else if r == rune(text[0]) || r == '\r' || r == '\n' || (r == utf8.RuneError && size == 1) {
			return "", false
		}
		if r >= 0 {
			value.WriteRune(r)
		}
	}
	return value.String(), true
}

func literalEscape(text string) (rune, string, bool) {
	if text == "" {
		return 0, "", false
	}
	r, size := utf8.DecodeRuneInString(text)
	tail := text[size:]
	switch r {
	case 'b':
		return '\b', tail, true
	case 'f':
		return '\f', tail, true
	case 'n':
		return '\n', tail, true
	case 'r':
		return '\r', tail, true
	case 't':
		return '\t', tail, true
	case 'v':
		return '\v', tail, true
	case '\r':
		tail = strings.TrimPrefix(tail, "\n")
		return -1, tail, true
	case '\n', '\u2028', '\u2029':
		return -1, tail, true
	case '0':
		return 0, tail, tail == "" || tail[0] < '0' || tail[0] > '9'
	case 'x':
		return hexEscape(tail, 2)
	case 'u':
		return unicodeEscape(tail)
	default:
		return r, tail, (r < '1' || r > '9') && (r != utf8.RuneError || size != 1)
	}
}

func hexEscape(text string, digits int) (rune, string, bool) {
	if len(text) < digits || digits < 1 || digits > 6 {
		return 0, "", false
	}
	value, err := strconv.ParseUint(text[:digits], 16, 32)
	if err != nil || value > utf8.MaxRune {
		return 0, "", false
	}
	return rune(value), text[digits:], true
}

func unicodeEscape(text string) (rune, string, bool) {
	var value rune
	var tail string
	var ok bool
	if strings.HasPrefix(text, "{") {
		digits, rest, found := strings.Cut(text[1:], "}")
		if !found {
			return 0, "", false
		}
		value, _, ok = hexEscape(digits, len(digits))
		tail = rest
	} else {
		value, tail, ok = hexEscape(text, 4)
	}
	if !ok {
		return 0, "", false
	}
	if value >= 0xD800 && value <= 0xDBFF {
		rest, found := strings.CutPrefix(tail, "\\u")
		if !found {
			return 0, "", false
		}
		low, tail, ok := hexEscape(rest, 4)
		if !ok || low < 0xDC00 || low > 0xDFFF {
			return 0, "", false
		}
		return utf16.DecodeRune(value, low), tail, true
	}
	if utf16.IsSurrogate(value) {
		return 0, "", false
	}
	return value, tail, true
}

func next(tokens []token, index int) int {
	if tokens[index].close >= 0 {
		return tokens[index].close + 1
	}
	return index + 1
}
