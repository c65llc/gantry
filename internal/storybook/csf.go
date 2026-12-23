// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package storybook

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Story is a named CSF export resolved to its stable Storybook identity.
// HasPlay is true only when its own or inherited meta play function is static.
type Story struct {
	ID, Title, Export string
	HasPlay           bool
}

type span struct{ start, end int }
type binding struct {
	name     string
	value    span
	exported bool
}
type module struct {
	tokens      []token
	defaultMeta span
	bindings    []binding
	mutations   map[string]bool
}

var bindingName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
var opaqueIdentifier = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

var statementStarts = []string{"export", "import", "const", "let", "var", "type", "interface", "class", "if", "switch", "for", "while", "do", "try", "with"}

// ParseCSF resolves a story file relative to its plain configured glob root.
// It accepts the verified CSF object and typed preview factory forms. Dynamic
// metadata, re-exports and unrecognized story expressions return a located
// error instead of contributing guessed assertion IDs.
func ParseCSF(file, root string, source []byte) ([]Story, error) {
	fallbackTitle, err := autoTitle(file, root)
	if err != nil {
		return nil, fmt.Errorf("%s: %w; configure the plain story glob root", file, err)
	}
	tokens, err := lex(file, string(source))
	if err != nil {
		return nil, fmt.Errorf("%s: %w; simplify the CSF source", file, err)
	}
	stories, err := resolve(fallbackTitle, tokens)
	if err != nil {
		return nil, fmt.Errorf("%s: %w; use static CSF metadata and exports", file, err)
	}
	return stories, nil
}

func readModule(tokens []token) (module, error) {
	result := module{tokens: tokens, mutations: map[string]bool{}}
	for i := 0; i < len(tokens); {
		exported := tokens[i].text == "export"
		if exported {
			i++
			if i >= len(tokens) {
				return result, fmt.Errorf("incomplete export")
			}
			switch tokens[i].text {
			case "default":
				start := i + 1
				end := expressionEnd(tokens, start)
				if result.defaultMeta.end != 0 {
					return result, fmt.Errorf("repeated default meta export")
				}
				result.defaultMeta = span{start, end}
				if end-start != 1 || !bindingName.MatchString(tokens[start].text) {
					markMutations(tokens, start, end, false, result.mutations)
				}
				i = end
				continue
			case "type", "interface":
				i = declarationEnd(tokens, i)
				continue
			case "const":
			default:
				return result, fmt.Errorf("unsupported named export %s", tokens[i].text)
			}
		}
		switch tokens[i].text {
		case "import", "type", "interface":
			// These words also start expressions, such as import(…), which
			// run code and are inspected below like any other.
			if isDeclaration(tokens, i) {
				i = declarationEnd(tokens, i)
				continue
			}
		case "if", "switch", "for", "while", "do", "try", "with", "class", "{":
			// A statement body can mutate previously declared meta or
			// stories. Static resolution cannot prove such side effects.
			return result, fmt.Errorf("unsupported executable module statement %s", tokens[i].text)
		}
		if tokens[i].text == "const" {
			if i+1 >= len(tokens) {
				return result, fmt.Errorf("incomplete const declaration")
			}
			name := tokens[i+1].text
			if !bindingName.MatchString(name) {
				return result, fmt.Errorf("unsupported const binding %s", name)
			}
			valueStart := i + 2
			for valueStart < len(tokens) && tokens[valueStart].text != "=" && tokens[valueStart].text != ";" {
				if slices.Contains(statementStarts, tokens[valueStart].text) {
					break
				}
				valueStart = next(tokens, valueStart)
			}
			if valueStart < len(tokens) && tokens[valueStart].text == "=" {
				start := valueStart + 1
				end := expressionEnd(tokens, start)
				result.bindings = append(result.bindings, binding{name, span{start, end}, exported})
				markMutations(tokens, start, end, exported, result.mutations)
				i = end
				continue
			}
			if exported {
				return result, fmt.Errorf("export %s has no static initializer", name)
			}
		}
		end := expressionEnd(tokens, i)
		if end > i {
			markMutations(tokens, i, end, false, result.mutations)
			i = end
			continue
		}
		i = next(tokens, i)
	}
	return result, nil
}

// isDeclaration reports whether the import, type or interface at index opens
// a declaration, which runs nothing in this module, and not an expression.
func isDeclaration(tokens []token, index int) bool {
	at := index + 1
	if at >= len(tokens) {
		return false
	}
	if tokens[index].text == "import" {
		return tokens[at].text != "(" && tokens[at].text != "."
	}
	if at+1 >= len(tokens) || tokens[at].lineBreakBefore || !bindingName.MatchString(tokens[at].text) ||
		slices.Contains([]string{"in", "instanceof"}, tokens[at].text) {
		return false
	}
	if tokens[index].text == "interface" {
		return slices.Contains([]string{"{", "<", "extends"}, tokens[at+1].text)
	}
	return tokens[at+1].text == "=" || tokens[at+1].text == "<"
}

// typeContinues lists the tokens after which a type carries on to the next
// line, and typeResumes those that carry one on from the line before.
var typeContinues = []string{"=", "|", "&", ",", "<", ".", ":", "?", "=>", "+", "-", "extends", "keyof", "typeof", "infer", "readonly", "unique", "is", "asserts", "new", "abstract"}
var typeResumes = []string{"=", "|", "&", ",", ">", ".", ":", "?", "=>", "extends"}

// declarationEnd is where the import, type or interface at start ends. A
// source without semicolons may follow one with an expression that mutates
// a story, so a declaration never reaches into the next line's statement.
func declarationEnd(tokens []token, start int) int {
	keyword := tokens[start].text
	limit := expressionEnd(tokens, start+1)
	for i := start + 1; i < limit; i = next(tokens, i) {
		if keyword == "interface" && tokens[i].text == "{" {
			return next(tokens, i)
		}
		if _, isModule := literal(tokens[i].text); isModule && keyword == "import" {
			end := i + 1
			if end+1 < len(tokens) && tokens[end].text == "with" && !tokens[end].lineBreakBefore && tokens[end+1].text == "{" {
				end = next(tokens, end+1)
			}
			return end
		}
		if i > start+1 && keyword == "type" && tokens[i].lineBreakBefore &&
			!slices.Contains(typeContinues, tokens[i-1].text) && !slices.Contains(typeResumes, tokens[i].text) {
			return i
		}
	}
	return limit
}

// Inspect initializers as well as standalone expressions. Even a nested
// property expression can execute before Storybook reads the module.
func markMutations(tokens []token, start, end int, allowStoryFactory bool, mutations map[string]bool) {
	for i := start; i < end; i++ {
		name := tokens[i].text
		// JSX and template interpolation are opaque to the module parser.
		// Conservatively refuse any reference to a resolved binding inside
		// them, since their embedded expressions may run arbitrary code.
		if (strings.HasPrefix(name, "`") && strings.Contains(name, "${")) ||
			(strings.HasPrefix(name, "<") && strings.Contains(name, "{")) {
			for _, identifier := range opaqueIdentifier.FindAllString(name, -1) {
				mutations[identifier] = true
			}
		}
		if !bindingName.MatchString(name) || (i > start && tokens[i-1].text == ".") {
			continue
		}
		if i > start && slices.Contains([]string{"delete", "++", "--"}, tokens[i-1].text) {
			mutations[name] = true
		}
		after := i + 1
	operand:
		for after < end {
			switch {
			case tokens[after].text == "." && after+1 < end:
				after += 2
			case tokens[after].text == "[":
				after = next(tokens, after)
			default:
				break operand
			}
		}
		if mutatingOperator(tokens, after, end) {
			mutations[name] = true
			continue
		}
		// Only the root of an exported factory story initializer can call
		// .story without exposing its receiver to unproved runtime code.
		// The story's shape and receiver are also checked by staticObject.
		isFactoryStory := allowStoryFactory && i == start && after == i+3 &&
			after < end && tokens[i+1].text == "." && tokens[i+2].text == "story" && tokens[after].text == "("
		if isFactoryStory || readOnlyComparison(tokens, after, end) {
			continue
		}
		// A literal object key is not a reference. Every other occurrence
		// of a resolved binding may escape through an alias, a method
		// receiver, a nested data structure or an unproved call.
		isKey := i > start && after == i+1 && after < end && tokens[after].text == ":" &&
			slices.Contains([]string{"{", ","}, tokens[i-1].text)
		if !isKey {
			mutations[name] = true
		}
	}
}

func readOnlyComparison(tokens []token, at, end int) bool {
	if at >= end {
		return false
	}
	switch tokens[at].text {
	case "<", ">":
		return true
	case "=", "!":
		return at+1 < end && tokens[at+1].text == "="
	}
	return false
}

// The lexer separates multi-character assignment operators except ++/--.
// Equality and comparison operators do not modify their left operand.
func mutatingOperator(tokens []token, at, end int) bool {
	if at >= end {
		return false
	}
	switch tokens[at].text {
	case "++", "--":
		return true
	case "=":
		return at+1 == end || tokens[at+1].text != "="
	case ">":
		return at+2 < end && tokens[at+1].text == ">" &&
			(tokens[at+2].text == "=" || (tokens[at+2].text == ">" && at+3 < end && tokens[at+3].text == "="))
	case "+", "-", "*", "/", "%", "&", "|", "^", "?", "<<":
		for i := at + 1; i < end && i <= at+2; i++ {
			if tokens[i].text == "=" {
				return true
			}
			if tokens[i].text != tokens[at].text {
				break
			}
		}
	}
	return false
}

func expressionEnd(tokens []token, start int) int {
	i := start
	for i < len(tokens) {
		if tokens[i].text == ";" || (i > start && tokens[i].lineBreakBefore && tokens[i-1].text != "as" && slices.Contains(statementStarts, tokens[i].text)) {
			break
		}
		i = next(tokens, i)
	}
	return i
}

type property struct {
	value  span
	method bool
}

func objectFields(tokens []token, object span) (map[string]property, error) {
	fields := map[string]property{}
	for i := object.start + 1; i < object.end-1; {
		name := tokens[i].text
		if name == "async" && i+2 < object.end-1 && tokens[i+2].text == "(" {
			i++
			name = tokens[i].text
		}
		if (name == "get" || name == "set") && i+2 < object.end-1 &&
			(tokens[i+1].text == "[" || tokens[i+2].text == "(") {
			return nil, fmt.Errorf("unsupported accessor in CSF object")
		}
		if name == "..." {
			return nil, fmt.Errorf("unsupported spread in CSF object")
		}
		if name == "[" {
			return nil, fmt.Errorf("unsupported computed CSF property")
		}
		if key, ok := literal(name); ok {
			name = key
		}
		if _, found := fields[name]; found {
			return nil, fmt.Errorf("repeated CSF property %s", name)
		}
		start := i + 1
		p := property{}
		if start < object.end-1 && tokens[start].text == ":" {
			start++
		} else if start < object.end-1 && tokens[start].text == "(" {
			p.method = true
		} else {
			start = i // static shorthand is not a literal metadata value
		}
		end := start
		for end < object.end-1 && tokens[end].text != "," {
			end = next(tokens, end)
		}
		p.value = span{start, end}
		fields[name] = p
		i = end + 1
	}
	return fields, nil
}

func staticObject(tokens []token, value span, receiver, method string) (span, bool) {
	start := value.start
	if method != "" {
		if value.end-start < 6 || tokens[start].text != receiver || tokens[start+1].text != "." ||
			tokens[start+2].text != method || tokens[start+3].text != "(" || tokens[start+3].close != value.end-1 {
			return span{}, false
		}
		start += 4
		value.end--
	}
	if start >= value.end || tokens[start].text != "{" {
		return span{}, false
	}
	end := tokens[start].close + 1
	if end > value.end || !staticTypeSuffix(tokens, end, value.end) {
		return span{}, false
	}
	return span{start, end}, true
}

// staticTypeSuffix permits an optional narrow TypeScript assertion or
// satisfies clause. Runtime operators after the object make it an expression,
// not the static object whose identity we can prove.
func staticTypeSuffix(tokens []token, start, end int) bool {
	if start == end {
		return true
	}
	if end-start < 2 || (tokens[start].text != "as" && tokens[start].text != "satisfies") {
		return false
	}
	angles := 0
	for i := start + 1; i < end; i++ {
		text := tokens[i].text
		switch text {
		case "<":
			angles++
		case ">":
			angles--
			if angles < 0 {
				return false
			}
		case ",":
			if angles == 0 {
				return false
			}
		case "|", "&":
			if i+1 < end && tokens[i+1].text == text {
				return false
			}
		case ".":
		case "in", "instanceof", "delete", "new", "await", "yield", "void":
			return false
		default:
			if _, ok := literal(text); ok {
				continue
			}
			for _, r := range text {
				if !identifierRune(r) {
					return false
				}
			}
		}
	}
	return angles == 0
}

func metaObject(m module) (span, string, bool, error) {
	value := m.defaultMeta
	name := ""
	if value.end-value.start == 1 {
		name = m.tokens[value.start].text
		for _, b := range m.bindings {
			if b.name == name {
				value = b.value
				break
			}
		}
	}
	if m.mutations[name] {
		return span{}, "", false, fmt.Errorf("unsupported meta mutation for %s", name)
	}
	if object, ok := staticObject(m.tokens, value, "", ""); ok {
		return object, name, false, nil
	}
	if value.end-value.start >= 6 && name != "" {
		if object, ok := staticObject(m.tokens, value, m.tokens[value.start].text, "meta"); ok {
			return object, name, true, nil
		}
	}
	return span{}, "", false, fmt.Errorf("default export must have static CSF meta")
}

func literalField(tokens []token, fields map[string]property, name string) (string, error) {
	field, exists := fields[name]
	if !exists {
		return "", nil
	}
	if field.value.end-field.value.start == 1 {
		if text, ok := literal(tokens[field.value.start].text); ok && text != "" {
			return text, nil
		}
	}
	return "", fmt.Errorf("%s must be a non-empty static string", name)
}

func stringList(tokens []token, fields map[string]property, name string) ([]string, error) {
	field, exists := fields[name]
	if !exists {
		return nil, nil
	}
	start, end := field.value.start, field.value.end
	bad := fmt.Errorf("%s must be a static string array", name)
	if end-start < 2 || tokens[start].text != "[" || tokens[start].close != end-1 {
		return nil, bad
	}
	out := []string{}
	for i := start + 1; i < end-1; i++ {
		item, ok := literal(tokens[i].text)
		if !ok {
			return nil, bad
		}
		out = append(out, item)
		if i+1 < end-1 {
			i++
			if tokens[i].text != "," {
				return nil, bad
			}
		}
	}
	return out, nil
}

func staticPlay(tokens []token, fields map[string]property, inherited bool) bool {
	field, exists := fields["play"]
	if !exists {
		return inherited
	}
	if field.method {
		return true
	}
	start, end := field.value.start, field.value.end
	if start < end && tokens[start].text == "async" {
		start++
	}
	if start >= end {
		return false
	}
	if tokens[start].text == "function" {
		for i := start + 1; i < end; i = next(tokens, i) {
			if tokens[i].text == "{" {
				return next(tokens, i) == end
			}
		}
		return false
	}
	after := next(tokens, start)
	if after < end && tokens[start].text == "(" && tokens[after].text == ":" {
		// Only an arrow's return type can follow its parameters this way.
		for after < end && tokens[after].text != "=>" {
			after = next(tokens, after)
		}
	}
	return after < end && tokens[after].text == "=>"
}

func resolve(fallbackTitle string, tokens []token) ([]Story, error) {
	m, err := readModule(tokens)
	if err != nil {
		return nil, err
	}
	meta, metaName, factory, err := metaObject(m)
	if err != nil {
		return nil, err
	}
	fields, err := objectFields(tokens, meta)
	if err != nil {
		return nil, err
	}
	title, err := literalField(tokens, fields, "title")
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = fallbackTitle
	}
	id, err := literalField(tokens, fields, "id")
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = title
	}
	include, err := stringList(tokens, fields, "includeStories")
	if err != nil {
		return nil, err
	}
	exclude, err := stringList(tokens, fields, "excludeStories")
	if err != nil {
		return nil, err
	}
	var stories []Story
	seen := map[string]bool{}
	inherited := staticPlay(tokens, fields, false)
	for _, b := range m.bindings {
		if !b.exported || b.name == "__esModule" || (include != nil && !slices.Contains(include, b.name)) || slices.Contains(exclude, b.name) {
			continue
		}
		method := ""
		if factory {
			method = "story"
		}
		object, ok := staticObject(tokens, b.value, metaName, method)
		if m.mutations[b.name] {
			return nil, fmt.Errorf("unsupported story mutation for %s", b.name)
		}
		if !ok {
			return nil, fmt.Errorf("export %s must be a static story object", b.name)
		}
		properties, err := objectFields(tokens, object)
		if err != nil {
			return nil, err
		}
		storyID := sanitize(id) + "--" + sanitize(storyName(b.name))
		if strings.HasPrefix(storyID, "--") || strings.HasSuffix(storyID, "--") {
			return nil, fmt.Errorf("title, id or export %s cannot form a Storybook ID", b.name)
		}
		if seen[storyID] {
			return nil, fmt.Errorf("duplicate story ID %s", storyID)
		}
		seen[storyID] = true
		stories = append(stories, Story{storyID, title, b.name, staticPlay(tokens, properties, inherited)})
	}
	return stories, nil
}
