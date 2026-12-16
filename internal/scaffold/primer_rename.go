// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/project"
)

type renameFile struct {
	before, after []byte
	existed       bool
}

// PrimerRename holds a checked set of changes for renaming a primer line.
type PrimerRename map[string]renameFile

// Files returns the paths that would change, in order.
func (r PrimerRename) Files() []string {
	return slices.Sorted(maps.Keys(r))
}

// Changes returns each changed file's new content, keyed by path.
func (r PrimerRename) Changes() map[string][]byte {
	out := make(map[string][]byte, len(r))
	for file, change := range r {
		out[file] = change.after
	}
	return out
}

// RenamePrimerLine prepares edits to the primer, structured defect owes,
// canonical citations, and generated pages. It writes nothing.
func RenamePrimerLine(p *project.Project, platform, old, newID string) (PrimerRename, error) {
	if !validPrimerLineID(newID) {
		return nil, fmt.Errorf("primer line id %q must be kebab-case and start with a letter", newID)
	}
	pr := p.Primers[platform]
	if pr == nil {
		return nil, fmt.Errorf("no primer for %s", platform)
	}
	matches := 0
	for _, line := range pr.Lines {
		if line.ID == newID && newID != old {
			return nil, fmt.Errorf("primer line %q already exists on %s", newID, platform)
		}
		if line.ID == old {
			matches++
		}
	}
	if matches != 1 {
		return nil, fmt.Errorf("expected one primer line %q on %s, found %d", old, platform, matches)
	}
	if old == newID {
		return nil, errors.New("the new ID is the same as the current ID")
	}
	patch := PrimerRename{}
	changed, err := edit(p, pr.File, func(root *yaml.Node) error {
		for _, line := range value(root, "lines").Content {
			id := value(line, "id")
			if id.Value == old {
				id.Value = newID
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	patch[pr.File] = renameFile{p.Sources[pr.File], changed, true}
	if err := patch.rewriteOwes(p, platform, old, newID); err != nil {
		return nil, err
	}
	if err := patch.rewriteSources(p, platform, old, newID); err != nil {
		return nil, err
	}
	if err := patch.addGenerated(p); err != nil {
		return nil, err
	}
	return patch, nil
}

func (r PrimerRename) rewriteOwes(p *project.Project, platform, old, newID string) error {
	for _, d := range p.Defects {
		var matches bool
		for _, owe := range d.Owes {
			if owe.Primer != nil && owe.Primer.Platform == platform && owe.Primer.Line == old {
				matches = true
			}
		}
		if !matches {
			continue
		}
		changed, err := edit(p, d.File, func(root *yaml.Node) error {
			for _, owe := range value(root, "owes").Content {
				if kind := value(owe, "kind"); kind == nil || kind.Value != "primer" {
					continue
				}
				ref := value(owe, "ref")
				if value(ref, "platform").Value == platform && value(ref, "line").Value == old {
					value(ref, "line").Value = newID
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		r[d.File] = renameFile{p.Sources[d.File], changed, true}
	}
	return nil
}

func (r PrimerRename) rewriteSources(p *project.Project, platform, old, newID string) error {
	names := append(p.RecordFiles(), slices.Collect(maps.Keys(p.Sources))...)
	for _, glob := range p.Config.Citations {
		files, err := doublestar.Glob(p.FS, glob, doublestar.WithFilesOnly(), doublestar.WithFailOnIOErrors(), doublestar.WithNoFollow())
		if err != nil {
			return fmt.Errorf("citation glob %q: %w", glob, err)
		}
		names = append(names, files...)
	}
	slices.Sort(names)
	generated, _ := generate.Dir(p)
	blobs := path.Join(p.Config.Content, "evidence/blobs")
	for _, file := range slices.Compact(names) {
		if file == "gantry.yaml" || file == ".git" || strings.HasPrefix(file, ".git/") ||
			strings.HasPrefix(file, ".gantry/") || strings.HasPrefix(file, generated+"/") ||
			strings.HasPrefix(file, blobs+"/") {
			continue
		}
		entry, edited := r[file]
		if !edited {
			data, err := fs.ReadFile(p.FS, file)
			if err != nil {
				return err
			}
			entry = renameFile{data, data, true}
		}
		if !utf8.Valid(entry.after) || bytes.IndexByte(entry.after, 0) >= 0 {
			continue
		}
		text := string(entry.after)
		text = rewritePrimerToken(text, "primer:"+platform+":"+old, "primer:"+platform+":"+newID,
			func(i int) bool { return !continuesAddressBefore(text, i) })
		page := path.Join(generated, "platforms", platform+".md")
		text = rewritePrimerToken(text, "#primer-"+platform+"-"+old, "#primer-"+platform+"-"+newID,
			func(i int) bool { return linksToPlatform(text[:i], file, page) })
		if text != string(entry.before) {
			entry.after = []byte(text)
			r[file] = entry
		}
	}
	return nil
}

func rewritePrimerToken(text, old, newID string, at func(int) bool) string {
	var b strings.Builder
	pos, written := 0, 0
	for pos < len(text) {
		next := strings.Index(text[pos:], old)
		if next < 0 {
			break
		}
		start := pos + next
		pos = start + len(old)
		if !at(start) || continuesAddressAfter(text, pos) {
			continue
		}
		b.WriteString(text[written:start])
		b.WriteString(newID)
		written = pos
	}
	if written == 0 {
		return text
	}
	b.WriteString(text[written:])
	return b.String()
}

// linksToPlatform checks the page immediately before a generated fragment.
// Addresses may be Markdown destinations or bare paths in source comments.
func linksToPlatform(prefix, from, page string) bool {
	start := strings.LastIndexAny(prefix, " \t\r\n([<>\"'`=,") + 1
	raw := prefix[start:]
	name, err := url.PathUnescape(raw)
	if err != nil || strings.Contains(name, ":") || strings.HasPrefix(name, "//") {
		return false
	}
	if name == "" {
		return from == page
	}
	if strings.HasPrefix(name, "/") {
		return strings.TrimPrefix(path.Clean(name), "/") == page
	}
	return path.Clean(name) == page || path.Join(path.Dir(from), name) == page
}

func continuesAddressBefore(text string, start int) bool {
	if start > 0 && text[start-1] == '@' {
		start--
	}
	return start > 0 && (primerTokenByte(text[start-1]) || strings.ContainsRune("./:@", rune(text[start-1])))
}

func continuesAddressAfter(text string, end int) bool {
	if end == len(text) {
		return false
	}
	next := text[end]
	return primerTokenByte(next) ||
		(strings.ContainsRune(".:#", rune(next)) && end+1 < len(text) && primerTokenByte(text[end+1]))
}

func primerTokenByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_'
}

func (r PrimerRename) addGenerated(p *project.Project) error {
	files := project.MemFS(maps.Clone(p.Sources))
	for file, change := range r {
		if _, record := files[file]; record {
			files[file] = change.after
		}
	}
	next, ds, err := project.LoadWith(files, project.Reread(p))
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return fmt.Errorf("%s: %s: %s", d.File, d.Rule, d.Message)
		}
	}
	beforePages := generate.All(p)
	for file, data := range generate.All(next) {
		if bytes.Equal(beforePages[file], data) {
			continue
		}
		before, err := fs.ReadFile(p.FS, file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if !bytes.Equal(before, data) {
			r[file] = renameFile{before, data, err == nil}
		}
	}
	return nil
}

// Apply verifies all observed originals and restores completed writes if a
// later file fails. Each WriteFile is atomic on the project's disk host.
func (r PrimerRename) Apply(fsys project.WriteFS) error {
	files := r.Files()
	for _, file := range files {
		change := r[file]
		current, err := fs.ReadFile(fsys, file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if change.existed != (err == nil) || !bytes.Equal(current, change.before) {
			return fmt.Errorf("%s changed after the rename was prepared", file)
		}
	}
	for i, file := range files {
		if err := fsys.WriteFile(file, r[file].after); err != nil {
			return errors.Join(err, r.restore(fsys, files[:i]))
		}
	}
	return nil
}

func (r PrimerRename) restore(fsys project.WriteFS, written []string) error {
	var restoreErrors []error
	for _, file := range slices.Backward(written) {
		old := r[file]
		var err error
		if old.existed {
			err = fsys.WriteFile(file, old.before)
		} else {
			err = fsys.Remove(file)
		}
		if err != nil {
			restoreErrors = append(restoreErrors, fmt.Errorf("restore %s: %w", file, err))
		}
	}
	return errors.Join(restoreErrors...)
}

// PrimerAddress splits the canonical address of a primer line.
func PrimerAddress(s string) (platform, id string, ok bool) {
	text, prefix := strings.CutPrefix(s, "primer:")
	platform, id, separator := strings.Cut(text, ":")
	return platform, id, prefix && separator && validPrimerLineID(platform) && validPrimerLineID(id)
}
