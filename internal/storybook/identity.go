// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package storybook

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func autoTitle(file, root string) (string, error) {
	if !fs.ValidPath(file) || !fs.ValidPath(root) {
		return "", fmt.Errorf("file and plain glob root must be relative paths")
	}
	relative := file
	if root != "." {
		var ok bool
		relative, ok = strings.CutPrefix(file, root+"/")
		if !ok {
			return "", fmt.Errorf("story file is outside the plain glob root")
		}
	}
	ext := path.Ext(relative)
	switch ext {
	case ".js", ".jsx", ".mjs", ".ts", ".tsx":
	default:
		return "", fmt.Errorf("unsupported CSF source extension %s", ext)
	}
	title, ok := strings.CutSuffix(strings.TrimSuffix(relative, ext), ".stories")
	if !ok || title == "" {
		return "", fmt.Errorf("automatic title needs a named .stories file")
	}
	parts := strings.Split(title, "/")
	if len(parts) > 1 {
		previous, last := parts[len(parts)-2], parts[len(parts)-1]
		switch {
		case strings.EqualFold(previous, last):
			parts = append(parts[:len(parts)-2], last)
		case strings.EqualFold(last, "index"):
			parts = parts[:len(parts)-1]
		}
	}
	return strings.Join(parts, "/"), nil
}

var (
	acronymBoundary = regexp.MustCompile(`([^\n])([A-Z])([a-z])`)
	caseBoundary    = regexp.MustCompile(`([a-z])([A-Z])`)
	digitBoundary   = regexp.MustCompile(`(?i)([a-z])([0-9])`)
	letterBoundary  = regexp.MustCompile(`(?i)([0-9])([a-z])`)
)

func storyName(export string) string {
	name := strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(export)
	name = acronymBoundary.ReplaceAllString(name, "$1 $2$3")
	name = caseBoundary.ReplaceAllString(name, "$1 $2")
	name = digitBoundary.ReplaceAllString(name, "$1 $2")
	return letterBoundary.ReplaceAllString(name, "$1 $2")
}

var punctuation = regexp.MustCompile(`[ ’–—―′¿'` + "`" + `~!@#$%^&*()_|+\-=?;:'",.<>\{\}\[\]\\\/]+`)

func sanitize(name string) string {
	// Storybook uses JavaScript toLowerCase, including Unicode expansions
	// and context-sensitive sigma. Locale-neutral full casing matches it.
	lower := cases.Lower(language.Und).String(name)
	return strings.Trim(punctuation.ReplaceAllString(lower, "-"), "-")
}
