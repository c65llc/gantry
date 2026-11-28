// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
)

// The files outside the content directory that the project reads when
// they exist: the sibling tools' configurations and the attributes file
// the evidence rules check.
const (
	gitAttributes = ".gitattributes"
	starboardFile = "starboard.yaml"
	airframeFile  = "airframe.yaml"
	evidenceBlobs = "evidence/blobs"
	projectRoot   = "."
)

// ScopeResult is which files of a folder a project uses, so a host reads
// only those. Content is the content directory. Read is every file the
// host must read in full, sorted: gantry.yaml, the lint baseline and
// .gitattributes, every file under the content directory but its evidence
// blobs, every file a test glob matches, starboard.yaml and its screens
// registry, and airframe.yaml, each when present.
type ScopeResult struct {
	Content string   `json:"content"`
	Read    []string `json:"read"`
}

// Scope says which of f's files the project uses. f is a folder as a host
// lists it: gantry.yaml and starboard.yaml with their contents, every
// other file present with or without its contents. When gantry.yaml does
// not parse, or names an invalid content directory, Content is the
// default, docs/design, and no content file or test file is read, as the
// CLI then reads none.
func Scope(f Files) (ScopeResult, error) {
	if err := checkNames(f); err != nil {
		return ScopeResult{}, err
	}
	if _, ok := f[config.FileName]; !ok {
		return ScopeResult{}, ErrNoProject
	}
	res := ScopeResult{Content: config.DefaultContent, Read: []string{}}
	read := map[string]bool{config.FileName: true}
	for _, name := range []string{baseline.File, gitAttributes, airframeFile, starboardFile} {
		if _, ok := f[name]; ok {
			read[name] = true
		}
	}
	if data, ok := f[starboardFile]; ok {
		if name, why := project.StarboardRegistry([]byte(data)); why == "" {
			if _, ok := f[name]; ok {
				read[name] = true
			}
		}
	}

	if cfg, _ := config.Load([]byte(f[config.FileName])); cfg != nil {
		content := path.Clean(cfg.Content)
		valid := fs.ValidPath(content) && !strings.Contains(content, `\`)
		if valid {
			res.Content = content
		}
		blobs := path.Join(content, evidenceBlobs)
		var globs []string
		for _, gs := range lintrun.TestGlobs(cfg) {
			globs = append(globs, gs...)
		}
		for name := range f {
			if valid && under(name, content) && !under(name, blobs) || matchesAny(globs, name) {
				read[name] = true
			}
		}
	}
	res.Read = append(res.Read, slices.Sorted(maps.Keys(read))...)
	return res, nil
}

// matchesAny reports whether name matches one of globs, as the symbol
// index globs test files. A malformed glob matches nothing: lint reports
// it.
func matchesAny(globs []string, name string) bool {
	return slices.ContainsFunc(globs, func(g string) bool {
		ok, _ := doublestar.Match(g, name)
		return ok
	})
}

// under reports whether name is inside the directory dir; everything is
// inside ".".
func under(name, dir string) bool {
	return dir == projectRoot || strings.HasPrefix(name, dir+"/")
}
