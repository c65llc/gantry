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
	base, pattern string
	negated, dir  bool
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
			if strings.HasPrefix(rule.pattern, "/") || strings.Contains(rule.pattern, "/") {
				candidate = strings.TrimPrefix(child, rule.base)
			}
			pattern := strings.TrimPrefix(rule.pattern, "/")
			if match, _ := doublestar.Match(pattern, candidate); match {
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
			// Braces are literal in .gitignore, unlike doublestar globs.
			pattern = escapeIgnoreBraces(pattern)
			if strings.HasSuffix(pattern, "/**") {
				// Git matches descendants here. Doublestar also matches the
				// parent unless we require a final path component.
				pattern += "/*"
			}
			rules = append(rules, ignoreRule{prefix, pattern, negated, dir})
		}
	}
	i.rules[base] = rules
	return rules, nil
}

func escapeIgnoreBraces(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '{' || c == '}' {
			out.WriteByte('\\')
		}
		out.WriteByte(c)
		if c == '\\' && i+1 < len(pattern) {
			i++
			out.WriteByte(pattern[i])
		}
	}
	return out.String()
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
