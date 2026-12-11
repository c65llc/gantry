// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/hostexec"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
)

// The CLI reads a base at its pin with git, and checks the vendored copy
// against it; the WebAssembly core keeps project.Vendored.
func init() { project.DefaultBase = hostexec.ExtendsSource{} }

// extendsCommand is the extends group's entry in Commands.
var extendsCommand = Command{
	Name:    "extends",
	Summary: "Manage the pinned base gantry.yaml extends, whose rulings the project follows.",
	Subcommands: []Command{
		{Name: "status", Summary: "Print the pin, the cache, and whether the vendored copy holds the pin."},
		{Name: "fetch", Summary: "Fetch the pinned commit of the base into the cache, so lint works offline."},
		{Name: "vendor", Summary: "Copy the base at the pin into " + project.VendorDir + "/<name>/ and write " + project.LockFile + ", for the apps, which have no git."},
		{Name: "update", Summary: "Move the pin to another commit, report the base rulings that change, and refresh the vendored copy.", Flags: []Flag{
			{Name: "to", Arg: "REF", Summary: "the commit, branch or tag to pin (default: the repository's HEAD)"},
			{Name: "dry-run", Summary: "report the change and write nothing"},
		}},
	},
}

// extendsProject opens the project root and reads its extends block. A
// gantry.yaml that does not load exits 1; no extends block, or a base read
// from a working tree when the pin is needed (pinOnly), exits 2.
func (inv *invocation) extendsProject(pinOnly bool) (*osfs.Dir, *config.Extends, int) {
	if !inv.noArgs() {
		return nil, nil, ExitUsage
	}
	if local := hostexec.ExtendsDir(); local != "" && pinOnly {
		return nil, nil, inv.fail(fmt.Errorf("%s=%s reads the base from a working tree, so the pin is not in use; unset it to %s the pin", hostexec.ExtendsDirEnv, local, strings.TrimPrefix(inv.cmd.Name, "extends ")))
	}
	root, err := osfs.FindRoot(inv.dir)
	if err != nil {
		return nil, nil, inv.fail(err)
	}
	dir, err := osfs.Open(root)
	if err != nil {
		return nil, nil, inv.fail(err)
	}
	data, err := fs.ReadFile(dir, config.FileName)
	if err != nil {
		_ = dir.Close()
		return nil, nil, inv.fail(err)
	}
	cfg, ds := config.Load(data)
	if cfg == nil {
		_ = dir.Close()
		diag.WriteText(inv.stderr, ds, nil)
		return nil, nil, ExitFindings
	}
	if cfg.Extends == nil {
		_ = dir.Close()
		return nil, nil, inv.fail(errors.New("gantry.yaml has no extends block"))
	}
	return dir, cfg.Extends, ExitOK
}

// runExtendsStatus prints the base's name, repo, pin, folder, the cache
// and whether it holds the pin, the vendored copy and whether it holds the
// pin, and any working tree read in its place.
func runExtendsStatus(inv *invocation) int {
	dir, e, code := inv.extendsProject(false)
	if dir == nil {
		return code
	}
	defer func() { _ = dir.Close() }()
	var b strings.Builder
	fmt.Fprintf(&b, "name: %s\nrepo: %s\ncommit: %s\n", e.Name, e.Repo, e.Commit)
	if e.Path != "" {
		fmt.Fprintf(&b, "path: %s\n", e.Path)
	}
	if e.Repo == hostexec.ThisRepo {
		b.WriteString("cache: none (repo . is read from this repository)\n")
	} else if loc, err := hostexec.RepoLocation(e.Repo, dir.Root()); err != nil {
		fmt.Fprintf(&b, "cache: none (%v)\n", err)
	} else if cache, err := hostexec.CacheDir(loc); err != nil {
		fmt.Fprintf(&b, "cache: none (%v)\n", err)
	} else {
		fmt.Fprintf(&b, "cache: %s\ncached: %s\n", cache, yesNo(hostexec.Cached(loc, e.Commit)))
	}
	files, err := project.VendoredFiles(dir, e.Name)
	if err != nil {
		return inv.fail(err)
	}
	vendored := "no (gantry extends vendor writes one)"
	if files != nil {
		vendored = fmt.Sprintf("%s/ (%d files, %s)", project.VendorPath(e.Name), len(files), project.BaseDigest(files))
	}
	fmt.Fprintf(&b, "vendored: %s\n", vendored)
	local := "none"
	if l := hostexec.ExtendsDir(); l != "" {
		local = l + " (" + hostexec.ExtendsDirEnv + ": its working tree is read in place of the pin)"
	}
	fmt.Fprintf(&b, "local: %s\n", local)
	_, _ = io.WriteString(inv.stdout, b.String())
	return ExitOK
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// runExtendsFetch makes sure the cache holds the pinned commit. A fetch
// that fails is the extends-unavailable finding lint would report.
func runExtendsFetch(inv *invocation) int {
	dir, e, code := inv.extendsProject(true)
	if dir == nil {
		return code
	}
	defer func() { _ = dir.Close() }()
	if e.Repo == hostexec.ThisRepo {
		_, _ = fmt.Fprintf(inv.stdout, "%s is read from this repository (repo .); there is nothing to fetch\n", e.Name)
		return ExitOK
	}
	loc, err := hostexec.RepoLocation(e.Repo, dir.Root())
	if err == nil && hostexec.Cached(loc, e.Commit) {
		cache, _ := hostexec.CacheDir(loc)
		_, _ = fmt.Fprintf(inv.stdout, "%s %s is already cached in %s\n", e.Name, e.Commit, cache)
		return ExitOK
	}
	var cache string
	if err == nil {
		cache, err = hostexec.Fetch(loc, e.Commit)
	}
	if err != nil {
		diag.WriteText(inv.stderr, []diag.Diagnostic{hostexec.Unavailable(e, err)}, nil)
		return ExitFindings
	}
	_, _ = fmt.Fprintf(inv.stdout, "fetched %s %s into %s\n", e.Name, e.Commit, cache)
	return ExitOK
}

// loadBase loads the project in dir with its base read from git, and
// reports why the base did not load: p is nil, and the code 1, when it
// did not.
func (inv *invocation) loadBase(fsys fs.FS, at string) (*project.Project, int) {
	p, ds, err := project.LoadWith(fsys, hostexec.ExtendsSource{})
	if err != nil {
		return nil, inv.fail(err)
	}
	if p == nil || p.Extends == nil {
		bad := slices.DeleteFunc(slices.Clone(ds), func(d diag.Diagnostic) bool {
			return d.Severity != diag.Error || !strings.HasPrefix(d.Rule, "extends-") && d.Rule != "config-invalid"
		})
		_, _ = fmt.Fprintf(inv.stderr, "gantry %s: the base does not load %s:\n", inv.cmd.Name, at)
		diag.WriteText(inv.stderr, bad, nil)
		return nil, ExitFindings
	}
	return p, ExitOK
}

// runExtendsVendor writes the base, as the loader reads it at the pin,
// into the vendored copy, and the lock that records its digest.
func runExtendsVendor(inv *invocation) int {
	dir, _, code := inv.extendsProject(true)
	if dir == nil {
		return code
	}
	defer func() { _ = dir.Close() }()
	p, code := inv.loadBase(dir, "at the pin")
	if p == nil {
		return code
	}
	return inv.vendor(inv.stdout, dir, p.Extends)
}

// vendor makes dir's vendored copy of base b hold exactly the files the
// loader read from it, writing each that differs and removing any other
// file there, and writes the lock. It refuses a base read from a working
// tree: the copy must be the pin's.
func (inv *invocation) vendor(w io.Writer, dir project.WriteFS, b *project.BaseInfo) int {
	if b.Local != "" {
		return inv.fail(fmt.Errorf("the base was read from the working tree at %s, not from the pinned commit %s, so it cannot be vendored (see gantry explain extends-local)", b.Local, b.Commit))
	}
	vdir := project.VendorPath(b.Name)
	have, err := project.VendoredFiles(dir, b.Name)
	if err != nil {
		return inv.fail(err)
	}
	changed := 0
	var parents []string
	for _, rel := range slices.Sorted(maps.Keys(have)) {
		if _, ok := b.Files[rel]; ok {
			continue
		}
		if err := dir.Remove(vdir + "/" + rel); err != nil {
			return inv.fail(err)
		}
		changed++
		for d := path.Dir(rel); d != "."; d = path.Dir(d) {
			parents = append(parents, vdir+"/"+d)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(b.Files)) {
		if old, ok := have[rel]; ok && bytes.Equal(old, b.Files[rel]) {
			continue
		}
		if err := dir.WriteFile(vdir+"/"+rel, b.Files[rel]); err != nil {
			return inv.fail(err)
		}
		changed++
	}
	// Deepest first, so a folder emptied by the removals goes too.
	slices.SortFunc(parents, func(a, b string) int { return strings.Count(b, "/") - strings.Count(a, "/") })
	for _, d := range slices.Compact(parents) {
		if err := dir.RemoveEmptyDir(d); err != nil {
			return inv.fail(err)
		}
	}
	lock := project.Lock(b)
	if old, err := fs.ReadFile(dir, project.LockFile); err != nil || !bytes.Equal(old, lock) {
		if err := dir.WriteFile(project.LockFile, lock); err != nil {
			return inv.fail(err)
		}
		_, _ = fmt.Fprintln(w, "wrote", project.LockFile)
	}
	if changed == 0 {
		_, _ = fmt.Fprintf(w, "%s/ already holds %s at %s (%d files, %s)\n", vdir, b.Name, b.Commit, len(b.Files), b.Digest)
		return ExitOK
	}
	_, _ = fmt.Fprintf(w, "vendored %s at %s into %s/ (%d files, %s); commit it with %s\n", b.Name, b.Commit, vdir, len(b.Files), b.Digest, project.LockFile)
	return ExitOK
}

// runExtendsUpdate moves the pin to --to (default: the repository's HEAD):
// it loads the project with the base at the new commit, reports the base
// rulings added, removed and changed, and then, unless --dry-run, rewrites
// extends.commit in gantry.yaml, every other byte as it was, and refreshes
// the vendored copy when the project has one. A project that does not load
// at the new pin exits 1 and writes nothing.
func runExtendsUpdate(inv *invocation) int {
	dir, e, code := inv.extendsProject(true)
	if dir == nil {
		return code
	}
	defer func() { _ = dir.Close() }()
	ref := inv.value("to")
	if ref == "" {
		ref = "HEAD"
	}
	loc, err := hostexec.RepoLocation(e.Repo, dir.Root())
	if err != nil {
		return inv.fail(err)
	}
	to, err := hostexec.Resolve(loc, ref, e.Repo == hostexec.ThisRepo)
	if err != nil {
		return inv.fail(err)
	}
	if to == e.Commit {
		_, _ = fmt.Fprintf(inv.stdout, "%s is already at %s (%s); nothing to update\n", e.Name, to, ref)
		return ExitOK
	}
	src, err := fs.ReadFile(dir, config.FileName)
	if err != nil {
		return inv.fail(err)
	}
	repinned, err := repin(src, e.Commit, to)
	if err != nil {
		return inv.fail(err)
	}
	before, code := inv.loadBase(dir, "at the pin "+e.Commit)
	if before == nil {
		return code
	}
	after, code := inv.loadBase(withConfig{dir, repinned}, fmt.Sprintf("at %s (%s); the pin is unchanged", to, ref))
	if after == nil {
		return code
	}
	_, _ = fmt.Fprintf(inv.stdout, "%s: %s → %s (%s)\n", e.Name, e.Commit, to, ref)
	writeRulingChanges(inv.stdout, before.Extends, after.Extends)
	if *inv.bools["dry-run"] {
		_, _ = fmt.Fprintf(inv.stdout, "would set extends.commit to %s in %s (dry run: nothing written)\n", to, config.FileName)
		return ExitOK
	}
	if err := dir.WriteFile(config.FileName, repinned); err != nil {
		return inv.fail(err)
	}
	_, _ = fmt.Fprintf(inv.stdout, "%s: extends.commit %s\n", config.FileName, to)
	if files, err := project.VendoredFiles(dir, e.Name); err != nil {
		return inv.fail(err)
	} else if files != nil {
		if code := inv.vendor(inv.stdout, dir, after.Extends); code != ExitOK {
			return code
		}
	}
	_, _ = fmt.Fprintln(inv.stdout, "run gantry generate and gantry lint next.")
	return ExitOK
}

// writeRulingChanges lists the base rulings the move adds, removes and
// changes, by ID, or says none changed.
func writeRulingChanges(w io.Writer, from, to *project.BaseInfo) {
	rulings := func(b *project.BaseInfo) map[string][]byte {
		dir := path.Join(path.Clean(b.Config.Content), "rulings") + "/"
		out := map[string][]byte{}
		for name, data := range b.Files {
			if id, ok := strings.CutPrefix(name, dir); ok {
				out[strings.TrimSuffix(id, ".md")] = data
			}
		}
		return out
	}
	a, b := rulings(from), rulings(to)
	var added, removed, changed []string
	for id, data := range b {
		old, ok := a[id]
		switch {
		case !ok:
			added = append(added, id)
		case !bytes.Equal(old, data):
			changed = append(changed, id)
		}
	}
	for id := range a {
		if _, ok := b[id]; !ok {
			removed = append(removed, id)
		}
	}
	if len(added)+len(removed)+len(changed) == 0 {
		_, _ = fmt.Fprintln(w, "no base ruling changes")
		return
	}
	for _, l := range []struct {
		what string
		ids  []string
	}{{"added", added}, {"removed", removed}, {"changed", changed}} {
		if len(l.ids) > 0 {
			slices.Sort(l.ids)
			_, _ = fmt.Fprintf(w, "%s: %s\n", l.what, strings.Join(l.ids, ", "))
		}
	}
}

// withConfig is the project's files with gantry.yaml replaced, for loading
// the project at another pin before anything is written.
type withConfig struct {
	*osfs.Dir
	config []byte
}

// Open opens name, gantry.yaml from memory.
func (w withConfig) Open(name string) (fs.File, error) {
	if name == config.FileName {
		return project.MemFS{name: w.config}.Open(name)
	}
	return w.Dir.Open(name)
}

// ReadFile reads name, gantry.yaml from memory.
func (w withConfig) ReadFile(name string) ([]byte, error) {
	if name == config.FileName {
		return w.config, nil
	}
	return fs.ReadFile(w.Dir, name)
}

// repin is gantry.yaml's source src with extends.commit changed from from
// to to and every other byte, comments and quoting included, as it was.
func repin(src []byte, from, to string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil || len(doc.Content) == 0 {
		return nil, fmt.Errorf("parse %s: %v", config.FileName, err)
	}
	var n *yaml.Node
	if ext := mapValue(doc.Content[0], "extends"); ext != nil {
		n = mapValue(ext, "commit")
	}
	if n == nil || n.Kind != yaml.ScalarNode || n.Value != from {
		return nil, fmt.Errorf("%s has no extends.commit %s", config.FileName, from)
	}
	start := 0
	for line := 1; line < n.Line; line++ {
		start += bytes.IndexByte(src[start:], '\n') + 1 // the node is on line n.Line
	}
	end := len(src)
	if i := bytes.IndexByte(src[start:], '\n'); i >= 0 {
		end = start + i
	}
	// The column counts characters, at most the bytes before the value,
	// so searching from it cannot skip the value; a comment after it may
	// name the commit too, and is left alone.
	at := min(start+n.Column-1, end)
	i := bytes.Index(src[at:end], []byte(from))
	if i < 0 {
		return nil, fmt.Errorf("extends.commit's text is not on line %d of %s", n.Line, config.FileName)
	}
	at += i
	return slices.Concat(src[:at], []byte(to), src[at+len(from):]), nil
}

// mapValue is mapping n's value under key, or nil.
func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
