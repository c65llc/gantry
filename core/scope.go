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
// blobs, every file a test glob matches but a blob, starboard.yaml and its screens
// registry, and airframe.yaml, each when present.
type ScopeResult struct {
	Content string   `json:"content"`
	Read    []string `json:"read"`
}

// Scope says which of f's files the project uses. f is a folder as a host
// lists it: gantry.yaml and starboard.yaml with their contents, every
// other file present with or without its contents. An evidence blob is
// never read, even when a test glob matches it. When gantry.yaml does not
// parse, Content is the default, docs/design, and neither content nor test
// files are read, as the CLI then reads none. When it names an invalid
// content directory, Content is the default too and no content file is
// read, as lint reads none, but the test-glob files still are: lint still
// builds the symbol index. A name that is not a project-relative path (a
// colon is legal on POSIX, as in a timestamped capture) is ignored: it is
// never in Read and is no error, since a host lists the whole folder. The
// other functions, given only the scoped files, still refuse one.
func Scope(f Files) (ScopeResult, error) {
	f = maps.Clone(f)
	maps.DeleteFunc(f, func(name string, _ string) bool { return !validName(name) })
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
			blob := valid && under(name, blobs)
			if !blob && (valid && under(name, content) || matchesAny(globs, name)) {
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
