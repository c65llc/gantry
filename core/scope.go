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
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

// The files outside the content directory that the project reads when
// they exist: the sibling tools' configurations and the attributes file
// the evidence rules check.
const (
	gitAttributes = ".gitattributes"
	starboardFile = "starboard.yaml"
	airframeFile  = "airframe.yaml"
	evidenceBlobs = "evidence/blobs"
	// evidenceManifest is under the content directory.
	evidenceManifest = "evidence/manifest.yaml"
	projectRoot      = "."
)

// ScopeResult is which files of a folder a project uses, so a host reads
// only those. Content is the content directory. Read is every file the
// host must read in full, sorted: gantry.yaml, the lint baseline and
// .gitattributes, every file under the content directory but its evidence
// blobs, every file a test or citation glob matches but a blob, starboard.yaml and its screens
// registry, and airframe.yaml with the token and component files under its
// content directory and its airframe.lock.json, each when present, for each
// Airframe project gantry.yaml names (airframeScope), and, when gantry.yaml
// extends a base, every file of its vendored copy (.gantry/base/<name>/)
// and gantry.lock.json. Heads is the blob path of
// every evidence manifest frame whose blob is in the listing, sorted: a
// host reads only the first evidence.HeadSize bytes of each, which is all
// core reads, to tell a Git LFS pointer from the real file.
type ScopeResult struct {
	Content string   `json:"content"`
	Read    []string `json:"read"`
	Heads   []string `json:"heads"`
	Ignore  []string `json:"ignore,omitempty"`
}

// Scope says which of f's files the project uses. f is a folder as a host
// lists it: gantry.yaml, starboard.yaml, airframe.yaml and the evidence
// manifest (<content>/evidence/manifest.yaml) with their contents, every other file
// present with or without its contents. An evidence blob is never read,
// even when a test glob matches it; the manifest's are in Heads, and with
// no manifest contents (or one that does not parse) Heads is empty. When
// gantry.yaml does not parse, Content is the default, docs/design, and
// neither content nor test files are read, as the CLI then reads none.
// When it names an invalid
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
	res := ScopeResult{Content: config.DefaultContent, Read: []string{}, Heads: []string{}}
	read := map[string]bool{config.FileName: true}
	for _, name := range []string{baseline.File, gitAttributes, starboardFile} {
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

	cfg, _ := config.Load([]byte(f[config.FileName]))
	airframeRoots := []string{config.AirframeRoot}
	if cfg != nil {
		airframeRoots = cfg.AirframeRoots()
	}
	for _, root := range airframeRoots {
		airframeScope(f, root, read)
	}
	if _, root := f[airframeFile]; cfg != nil && len(cfg.Airframe) == 0 && !root {
		// sibling-unlisted looks for an Airframe project gantry.yaml
		// does not name; a host linting only these files must see it too.
		for name := range f {
			if lint.NestedAirframeConfig(name) {
				read[name] = true
			}
		}
	}
	if cfg != nil && cfg.Extends != nil {
		// The base's vendored copy and its lock: core reads the base from
		// there (project.Vendored).
		for name := range f {
			if under(name, project.VendorPath(cfg.Extends.Name)) || name == project.LockFile {
				read[name] = true
			}
		}
	}

	if cfg != nil {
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
		citations := lint.CitationGlobs(cfg)
		var inventory *lint.DefaultCitationInventory
		if len(citations) > 0 && len(cfg.Citations) == 0 {
			inventory = lint.NewDefaultCitationInventory(func(name string) (string, error) { return f[name], nil })
		}
		for name := range f {
			blob := valid && under(name, blobs)
			citation := lint.IsCitationSource(content, name) && matchesAny(citations, name)
			if citation && inventory != nil {
				citation, _ = inventory.Includes(name, false)
				if path.Base(name) == ".gitignore" && lint.IsCitationSource(content, name) {
					if included, _ := inventory.Includes(path.Dir(name), true); included {
						res.Ignore = append(res.Ignore, name)
						read[name] = true
					}
				}
			}
			if !blob && (valid && under(name, content) || matchesAny(globs, name) || citation) {
				read[name] = true
			}
		}
		if valid {
			res.Heads = heads(f, content)
		}
	}
	slices.Sort(res.Ignore)
	res.Read = append(res.Read, slices.Sorted(maps.Keys(read))...)
	return res, nil
}

// airframeScope adds to read the files of the Airframe project in folder
// root that f has: its airframe.yaml, the token and component files under
// the content directory it names, and its lock. A host lists only the
// root's airframe.yaml with its contents; for another folder's, whose
// contents f may not have, every token and component file under the folder
// is read, a superset of its content directory's.
func airframeScope(f Files, root string, read map[string]bool) {
	cfgName := path.Join(root, airframeFile)
	data, ok := f[cfgName]
	if !ok {
		return
	}
	read[cfgName] = true
	source := func(name string) bool {
		// Any content directory under root: its token files, and its components/.
		if !under(name, root) || strings.Contains("/"+name, "/node_modules/") || strings.Contains("/"+name, "/.git/") {
			return false
		}
		return (strings.HasSuffix(name, ".tokens.json") ||
			path.Base(path.Dir(name)) == "components" && strings.HasSuffix(name, ".yaml") && path.Base(name) != ".yaml")
	}
	if data != "" || root == config.AirframeRoot {
		dir, why := project.AirframeContent([]byte(data))
		if why != "" {
			return
		}
		content := path.Join(root, dir)
		source = func(name string) bool { return project.IsAirframeSource(content, name) }
	}
	for name := range f {
		if source(name) {
			read[name] = true
		}
	}
	if lock := path.Join(root, project.AirframeLock); hasFile(f, lock) {
		read[lock] = true
	}
}

// hasFile reports whether f lists name.
func hasFile(f Files, name string) bool {
	_, ok := f[name]
	return ok
}

// heads is the blob path of every frame of the manifest under content
// whose blob is in f, sorted, each once: two labels of one image share a
// blob.
func heads(f Files, content string) []string {
	out := []string{}
	name := path.Join(content, evidenceManifest)
	m, _ := records.ParseManifest(name, []byte(f[name]))
	if m == nil {
		return out
	}
	for _, fr := range m.Frames {
		blob := evidence.BlobPath(content, fr)
		if _, ok := f[blob]; ok {
			out = append(out, blob)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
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
