// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package symbols indexes the test declarations in a project's test files, so
// that lint can prove a ruling's named test still exists. It is a regular
// expression scan, not a parser: a declaration is found by its shape, and its
// scope (the class, describe block or module around it) is the nearest
// preceding scope written at a lower indentation. That approximation is what
// the spec permits (§7); it can miss a test that is built at run time and
// can be fooled by a declaration inside a comment or string.
package symbols

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/c65llc/gantry/internal/config"
)

// Index maps a platform to the set of test symbols found in its test globs.
// A platform whose globs match no file has an empty, non-nil set.
type Index map[string]map[string]bool

// maxFileBytes is the largest file Build reads; a bigger one is not a test
// file worth scanning and is skipped.
const maxFileBytes = 2 << 20

// scope is a class, struct, describe block or module: where it starts, how
// far its line is indented, and its name.
type scope struct {
	off, indent int
	name        string
}

// lang is how one source language declares scopes and tests.
type lang struct {
	scopes []*regexp.Regexp // each has the scope's name in its first non-empty group
	tests  []*regexp.Regexp // each has the test's name in its first non-empty group
	sep    string           // joins a scope to a test name
	chain  bool             // every enclosing scope counts, not just the nearest
}

var (
	swift = lang{
		scopes: []*regexp.Regexp{regexp.MustCompile(`\b(?:class|struct)\s+(\w+)`)},
		tests: []*regexp.Regexp{
			regexp.MustCompile(`\bfunc\s+(test\w*)\s*\(`),
			regexp.MustCompile(`@Test\b[\s\S]*?\bfunc\s+(\w+)`),
		},
		sep: ".",
	}
	kotlin = lang{
		scopes: []*regexp.Regexp{regexp.MustCompile(`\bclass\s+(\w+)`)},
		tests:  []*regexp.Regexp{regexp.MustCompile("@Test\\b[\\s\\S]*?\\bfun\\s+(?:`([^`]+)`|(\\w+))\\s*\\(")},
		sep:    ".",
	}
	typescript = lang{
		scopes: []*regexp.Regexp{regexp.MustCompile("\\bdescribe\\(\\s*(?:'([^'\\n]+)'|\"([^\"\\n]+)\"|`([^`\\n]+)`)")},
		tests:  []*regexp.Regexp{regexp.MustCompile("(?:^|[^.\\w])(?:it|test)\\(\\s*(?:'([^'\\n]+)'|\"([^\"\\n]+)\"|`([^`\\n]+)`)")},
		sep:    " › ",
	}
	csharp = lang{
		scopes: []*regexp.Regexp{regexp.MustCompile(`\bclass\s+(\w+)`)},
		tests:  []*regexp.Regexp{regexp.MustCompile(`\[(?:TestMethod|Fact|Theory|Test)\][\s\S]*?\s(\w+)\s*\(`)},
		sep:    ".",
	}
	rust = lang{
		scopes: []*regexp.Regexp{regexp.MustCompile(`\bmod\s+(\w+)`)},
		tests:  []*regexp.Regexp{regexp.MustCompile(`#\[test\][\s\S]*?\bfn\s+(\w+)`)},
		sep:    "::",
		chain:  true,
	}
	// notScopes are keywords that follow class or struct without naming one,
	// as in Swift's `class func`.
	notScopes = map[string]bool{"func": true, "var": true, "let": true}
)

// langs is the language of each source extension.
var langs = map[string]*lang{
	".swift": &swift, ".kt": &kotlin,
	".ts": &typescript, ".tsx": &typescript, ".mts": &typescript, ".cts": &typescript,
	".js": &typescript, ".jsx": &typescript, ".mjs": &typescript, ".cjs": &typescript,
	".cs": &csharp, ".rs": &rust,
}

// Build indexes, for each platform, the test files its globs match. Each
// file is read once however many platforms match it. A file over 2 MiB, one
// that is not valid UTF-8, one that cannot be read, or one with an extension
// no language claims is skipped, as is a file in a vendored copy of a base
// (config.VendorDir): the base's files are not the project's tests. A
// malformed glob is an error.
func Build(fsys fs.FS, platforms map[string][]string) (Index, error) {
	idx := Index{}
	cache := map[string][]string{}
	for _, platform := range slices.Sorted(maps.Keys(platforms)) {
		set := map[string]bool{}
		idx[platform] = set
		for _, glob := range platforms[platform] {
			files, err := doublestar.Glob(fsys, glob, doublestar.WithFilesOnly())
			if err != nil {
				return nil, fmt.Errorf("test glob %q of %s: %w", glob, platform, err)
			}
			for _, f := range files {
				if strings.HasPrefix(f, config.VendorDir+"/") {
					continue
				}
				syms, seen := cache[f]
				if !seen {
					syms = scanFile(fsys, f)
					cache[f] = syms
				}
				for _, s := range syms {
					set[s] = true
				}
			}
		}
	}
	return idx, nil
}

// scanFile returns the symbols declared in file f, or nil when f is skipped.
func scanFile(fsys fs.FS, f string) []string {
	l := langs[path.Ext(f)]
	if l == nil {
		return nil
	}
	if info, err := fs.Stat(fsys, f); err != nil || info.Size() > maxFileBytes {
		return nil
	}
	src, err := fs.ReadFile(fsys, f)
	if err != nil || !scannable(src) {
		return nil
	}
	return l.scan(string(src))
}

// scannable reports whether src is a file Build reads: at most 2 MiB, and
// valid UTF-8.
func scannable(src []byte) bool {
	return len(src) <= maxFileBytes && utf8.Valid(src)
}

// Decl is one test declaration: the symbol an assertion names it by (its
// name qualified by its scope, when it sits in one) and the 0-based line
// its name is on.
type Decl struct {
	Name string
	// Bare is the test's own name, without its scope: the last segment of
	// Name, as Build indexes it, whatever the name itself contains.
	Bare string
	Line int
}

// Declarations returns the test declarations in text, the contents of the
// file named file, in the order the language's patterns find them. It uses
// the matchers Build does, picked by file's extension, and skips what Build
// skips: a file over 2 MiB, one that is not valid UTF-8, or an extension no
// language claims gives nil. Every name Build indexes for the file is a
// Decl's Name or, for a scoped one, the bare test name that ends it.
func Declarations(file, text string) []Decl {
	l := langs[path.Ext(file)]
	if l == nil || !scannable([]byte(text)) {
		return nil
	}
	var out []Decl
	for _, d := range l.decls(text) {
		name := d.name
		if d.scoped != "" {
			name = d.scoped
		}
		out = append(out, Decl{Name: name, Bare: d.name, Line: strings.Count(text[:d.off], "\n")})
	}
	return out
}

// decl is one test declaration found by scan: its bare name, its name
// qualified by its scope ("" outside any) and the offset of its name.
type decl struct {
	name, scoped string
	off          int
}

// scan returns every test symbol in src: each test's bare name, and, when it
// sits in a scope, its name qualified by the scope.
func (l *lang) scan(src string) []string {
	var out []string
	for _, d := range l.decls(src) {
		out = append(out, d.name)
		if d.scoped != "" {
			out = append(out, d.scoped)
		}
	}
	return out
}

// decls finds every test declaration in src, pattern by pattern.
func (l *lang) decls(src string) []decl {
	var scopes []scope
	for _, re := range l.scopes {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			if name, at := firstGroup(src, m); name != "" && !notScopes[name] {
				scopes = append(scopes, scope{off: at, indent: indentAt(src, at), name: name})
			}
		}
	}
	slices.SortFunc(scopes, func(a, b scope) int { return a.off - b.off })
	var out []decl
	for _, re := range l.tests {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			name, off := firstGroup(src, m)
			d := decl{name: name, off: off}
			if enc := l.enclosing(src, scopes, off); len(enc) > 0 {
				d.scoped = strings.Join(enc, l.sep) + l.sep + name
			}
			out = append(out, d)
		}
	}
	return out
}

// firstGroup is the text and offset of the first non-empty capture group in
// match m.
func firstGroup(src string, m []int) (string, int) {
	for g := 2; g+1 < len(m); g += 2 {
		if m[g] >= 0 && m[g+1] > m[g] {
			return src[m[g]:m[g+1]], m[g]
		}
	}
	return "", 0
}

// enclosing returns the names of the scopes around the declaration at off,
// outermost first: the nearest preceding scope that is on the same line or
// less indented, and, for a language whose scopes chain, those around it.
func (l *lang) enclosing(src string, scopes []scope, off int) []string {
	lineOf := func(o int) int { return strings.LastIndexByte(src[:o], '\n') }
	curOff, curIndent := off, indentAt(src, off)
	var names []string
	for i := len(scopes) - 1; i >= 0; i-- {
		s := scopes[i]
		if s.off >= curOff || (lineOf(s.off) != lineOf(curOff) && s.indent >= curIndent) {
			continue
		}
		names = append([]string{s.name}, names...)
		if !l.chain {
			break
		}
		curOff, curIndent = s.off, s.indent
	}
	return names
}

// indentAt is how many leading spaces or tabs the line containing off has.
func indentAt(src string, off int) int {
	start := strings.LastIndexByte(src[:off], '\n') + 1
	n := 0
	for start+n < len(src) && (src[start+n] == ' ' || src[start+n] == '\t') {
		n++
	}
	return n
}

// interpolation is a template literal's ${…} in a test title.
var interpolation = regexp.MustCompile(`\$\{[^}]*\}`)

// Has reports whether platform's tests declare ref: a symbol equal to it,
// or one built from a template literal, such as the title
// `a row in ${scheme}` of a test written in a loop, whose ${…} parts each
// stand for some text: "a row in dark" names the test as it runs for dark.
// The literal title, ${scheme} and all, still names it too.
func (ix Index) Has(platform, ref string) bool {
	set := ix[platform]
	if set[ref] {
		return true
	}
	for s := range set {
		if strings.Contains(s, "${") && templateMatches(s, ref) {
			return true
		}
	}
	return false
}

// templateMatches reports whether ref is the title template with each
// ${…} replaced by some non-empty text.
func templateMatches(template, ref string) bool {
	parts := interpolation.Split(template, -1)
	if len(parts) < 2 {
		return false
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = regexp.QuoteMeta(p)
	}
	// The parts are quoted, so the pattern always compiles.
	return regexp.MustCompile(`^` + strings.Join(quoted, `.+`) + `$`).MatchString(ref)
}
