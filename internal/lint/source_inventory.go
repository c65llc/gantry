// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

type ignoreRule struct {
	base     string
	parts    []string
	anchored bool
	negated  bool
	dir      bool
}

// DefaultCitationInventory filters the implicit retired-path scan. readIgnore
// reads a repository .gitignore or returns fs.ErrNotExist for an absent one.
type DefaultCitationInventory struct {
	readIgnore func(string) (string, error)
	rules      map[string][]ignoreRule
}

// NewDefaultCitationInventory shares the default path policy between disk
// walks and hosts that already have a file listing.
func NewDefaultCitationInventory(readIgnore func(string) (string, error)) *DefaultCitationInventory {
	return &DefaultCitationInventory{readIgnore: readIgnore, rules: map[string][]ignoreRule{}}
}

// Includes reports whether name belongs to the default inventory.
func (i *DefaultCitationInventory) Includes(name string, directory bool) (bool, error) {
	if name == "." {
		return true, nil
	}
	var rules []ignoreRule
	parts := strings.Split(name, "/")
	for n, part := range parts {
		isDir := n < len(parts)-1 || directory
		if isDir && defaultExcludedDir(part) {
			return false, nil
		}
		base := strings.Join(parts[:n], "/")
		local, err := i.rulesAt(base)
		if err != nil {
			return false, err
		}
		rules = append(rules, local...)
		child := strings.Join(parts[:n+1], "/")
		ignored := false
		for _, rule := range rules {
			if rule.dir && !isDir {
				continue
			}
			candidate := part
			if rule.anchored {
				candidate = strings.TrimPrefix(child, rule.base)
			}
			if rule.matches(candidate) {
				ignored = !rule.negated
			}
		}
		// Like Git, do not descend into an ignored parent. A negation can
		// bring back a child only after its parent has been included.
		if ignored {
			return false, nil
		}
	}
	return true, nil
}

func defaultExcludedDir(name string) bool {
	switch name {
	case "node_modules", "vendor", "dist", "build", "target", ".build", ".next", ".venv":
		return true
	default:
		return false
	}
}

func (i *DefaultCitationInventory) rulesAt(base string) ([]ignoreRule, error) {
	if r, ok := i.rules[base]; ok {
		return r, nil
	}
	text, err := i.readIgnore(path.Join(base, ".gitignore"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var rules []ignoreRule
	prefix := base
	if prefix != "" {
		prefix += "/"
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = trimIgnoreLine(strings.TrimSuffix(line, "\r"))
		if line == "" || line[0] == '#' {
			continue
		}
		pattern, negated := strings.CutPrefix(line, "!")
		pattern, dir := strings.CutSuffix(pattern, "/")
		if pattern != "" {
			parts := ignorePatternParts(strings.TrimPrefix(pattern, "/"))
			if len(parts) == 0 {
				continue
			}
			if len(parts) > 1 && parts[len(parts)-1] == "**" {
				// A trailing globstar matches descendants. Require one more
				// component so the directory itself stays eligible.
				parts = append(parts, "*")
			}
			rules = append(rules, ignoreRule{
				base: prefix, parts: parts,
				anchored: strings.Contains(pattern, "/"), negated: negated, dir: dir,
			})
		}
	}
	i.rules[base] = rules
	return rules, nil
}

// Match whole path components so even a negated class cannot consume '/'.
func (r ignoreRule) matches(candidate string) bool {
	if len(r.parts) == 1 {
		matched, _ := doublestar.Match(r.parts[0], candidate)
		return matched && !strings.Contains(candidate, "/")
	}
	parts := strings.Split(candidate, "/")
	pattern, name := 0, 0
	starPattern, starName := -1, 0
	for name < len(parts) {
		if pattern < len(r.parts) {
			part := r.parts[pattern]
			if part == "**" {
				// First try zero directories, then extend this wildcard if a
				// later component fails to match.
				pattern++
				starPattern, starName = pattern, name
				continue
			}
			if matched, _ := doublestar.Match(part, parts[name]); matched {
				pattern++
				name++
				continue
			}
		}
		if starPattern < 0 {
			return false
		}
		starName++
		pattern, name = starPattern, starName
	}
	for pattern < len(r.parts) && r.parts[pattern] == "**" {
		pattern++
	}
	return pattern == len(r.parts)
}

// Git's named character classes are ASCII. The range forms leave out '/'
// because a Git ignore character class cannot match a path separator.
var ignoreCharacterClasses = map[string]string{
	"alnum":  "0-9A-Za-z",
	"alpha":  "A-Za-z",
	"blank":  " \t",
	"cntrl":  "\x01-\x1f\x7f",
	"digit":  "0-9",
	"graph":  "\\!-." + "0-~",
	"lower":  "a-z",
	"print":  " -." + "0-~",
	"punct":  "\\!-." + ":-@[-`{-~",
	"space":  " \t-\r",
	"upper":  "A-Z",
	"xdigit": "0-9A-Fa-f",
}

// ignorePatternParts splits a Git pattern at path separators and translates
// its named character classes into ranges understood by doublestar.
func ignorePatternParts(pattern string) []string {
	var parts []string
	var out strings.Builder
	inClass, classStart := false, false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			i++
			c = pattern[i]
			if c != '/' || inClass {
				out.WriteByte('\\')
				out.WriteByte(c)
				classStart = false
				continue
			}
		}
		switch {
		case !inClass && c == '/':
			parts = append(parts, out.String())
			out.Reset()
			continue
		case !inClass && c == '[':
			inClass, classStart = true, true
			out.WriteByte(c)
			if i+1 < len(pattern) && (pattern[i+1] == '!' || pattern[i+1] == '^') {
				i++
				out.WriteByte(pattern[i])
			}
			continue
		case inClass && strings.HasPrefix(pattern[i:], "[:"):
			class, _, closed := strings.Cut(pattern[i+2:], ":]")
			if closed {
				ranges, known := ignoreCharacterClasses[class]
				if !known {
					return nil
				}
				out.WriteString(ranges)
				i += len(class) + 3
				classStart = false
				continue
			}
		case inClass && c == ']' && !classStart:
			inClass = false
		case !inClass && (c == '{' || c == '}'):
			out.WriteByte('\\')
		}
		out.WriteByte(c)
		classStart = false
	}
	if inClass {
		return nil
	}
	return append(parts, out.String())
}

func trimIgnoreLine(line string) string {
	for strings.HasSuffix(line, " ") {
		n := len(line) - 2
		for n >= 0 && line[n] == '\\' {
			n--
		}
		if (len(line)-2-n)%2 == 1 {
			break
		}
		line = line[:len(line)-1]
	}
	return line
}

func defaultCitationFiles(fsys fs.FS, content string) ([]string, error) {
	inventory := NewDefaultCitationInventory(func(name string) (string, error) {
		info, err := fs.Lstat(fsys, name)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", nil
		}
		data, err := fs.ReadFile(fsys, name)
		return string(data), err
	})
	var files []string
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != "." {
			included, err := inventory.Includes(name, entry.IsDir())
			if err != nil {
				return err
			}
			if !included || !IsCitationSource(content, name) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		if entry.Type().IsRegular() {
			files = append(files, name)
		}
		return nil
	})
	return files, err
}
