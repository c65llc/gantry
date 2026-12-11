// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/records"
)

// The rules a base reports under, besides config.ExtendsInvalid.
const (
	ExtendsUnavailable     = "extends-unavailable"
	ExtendsUnsupported     = "extends-unsupported"
	ExtendsLocal           = "extends-local"
	ExtendsVendorStale     = "extends-vendor-stale"
	ExtendsOverrideMissing = "extends-override-missing"
)

// BasePrefix is the folder a base ruling's File is under: base suite's
// rulings are extends/suite/<content>/rulings/<id>.md, paths no project
// file has, so a finding on one names the base.
const BasePrefix = "extends/"

// VendorDir is config.VendorDir: the folder of the vendored copies of a
// base, .gantry/base/<name>/.
const VendorDir = config.VendorDir

// LockFile is the lock gantry extends vendor writes at the project root
// beside the vendored copy. It records the pin and the digest of the
// base's files, which the copy is checked against.
const LockFile = "gantry.lock.json"

// VendorPath is the folder of the vendored copy of base name.
func VendorPath(name string) string { return VendorDir + "/" + name }

// InVendor reports whether name, a slash path from the project root, is
// in VendorDir. The project's own discovery (test and citation globs, the
// links it checks) skips those files: they are the base's.
func InVendor(name string) bool {
	return strings.HasPrefix(path.Clean(name)+"/", VendorDir+"/")
}

// BaseInfo describes the base a project extends, as its BaseSource found
// it and the loader read it. Local is the directory read in place of the
// pinned commit, "" when the pin was read. Vendored is the project's
// folder the base was read from instead (VendorPath), "" otherwise.
// Files is every file the loader read, keyed by slash path from the
// base's folder, and Digest their BaseDigest. Exempt holds the
// extends.exempt entries by ruling ID.
type BaseInfo struct {
	Name, Repo, Commit, Path string
	Local, Vendored, Digest  string
	Files                    map[string][]byte
	Config                   *config.Config
	Exempt                   map[string]config.Exempt
	reread                   bool // served again by Reread
}

// BaseSource turns a project's extends block into the base's files. app is
// the project's own file system. A source that reads the pin serves the
// base's repository from its root, and the loader descends into e.Path; a
// source that reads the vendored copy (BaseInfo.Vendored set) serves the
// base's folder itself. A source that cannot supply the base returns a nil
// FS and at least one error on gantry.yaml's extends line. An FS that is
// an io.Closer is closed once read.
type BaseSource interface {
	Base(app fs.FS, e *config.Extends) (fs.FS, BaseInfo, []diag.Diagnostic)
}

// DefaultBase is the BaseSource Load uses. It reads the vendored copy, as
// a build of Gantry with no git must; the gantry CLI replaces it with the
// git source, which reads the pin and checks the copy against it. core,
// which the web, desktop and VS Code apps run as WebAssembly, is handed
// files with no folder or git behind them, and reads the vendored copy
// whatever DefaultBase is.
var DefaultBase BaseSource = Vendored{}

// Vendored is the BaseSource that reads the project's vendored copy
// (VendorPath), which the loader checks against LockFile. With no copy,
// the base is extends-unsupported, saying how to make one.
type Vendored struct{}

// Base serves app's vendored copy of the base e names.
func (Vendored) Base(app fs.FS, e *config.Extends) (fs.FS, BaseInfo, []diag.Diagnostic) {
	dir := VendorPath(e.Name)
	fi, err := fs.Stat(app, path.Join(dir, config.FileName))
	if err != nil || fi.IsDir() {
		return nil, BaseInfo{}, []diag.Diagnostic{OnExtends(e, ExtendsUnsupported, diag.Error,
			fmt.Sprintf("%s has no vendored copy in %s/, and this build of Gantry has no git to read the pin; run gantry extends vendor and commit %s/ and %s",
				e.Label(), dir, dir, LockFile))}
	}
	sub, _ := fs.Sub(app, dir) // dir is a valid path
	return sub, BaseInfo{Vendored: dir}, nil
}

// Reread is the BaseSource that serves p's base again as p's load read it,
// for loading p's own files again in memory after a change to them, where
// there is no git and no vendored copy to read. The vendored copy is not
// checked again: p's load did that. A p whose base did not load reads none.
func Reread(p *Project) BaseSource {
	if p.Extends == nil {
		return nil
	}
	return reread{p.Extends}
}

type reread struct{ b *BaseInfo }

// Base serves the files the earlier load read.
func (r reread) Base(fs.FS, *config.Extends) (fs.FS, BaseInfo, []diag.Diagnostic) {
	return MemFS(maps.Clone(r.b.Files)), BaseInfo{Local: r.b.Local, Vendored: r.b.Vendored, reread: true}, nil
}

// OnExtends is a finding of rule on gantry.yaml's extends line.
func OnExtends(e *config.Extends, rule string, sev diag.Severity, msg string) diag.Diagnostic {
	return diag.Diagnostic{Rule: rule, Severity: sev, File: config.FileName, Path: "extends", Line: e.Line, Message: msg}
}

// BaseDigest is the digest of a base's files, keyed by their slash paths
// from the base's folder: "sha256:" and the SHA-256 of one line per file,
// in path order, as sha256sum prints it (the hex SHA-256 of the file's
// bytes, two spaces, the path, a newline). CRLF counts as LF, so a
// checkout that converts line endings does not change it.
func BaseDigest(files map[string][]byte) string {
	var list bytes.Buffer
	for _, name := range slices.Sorted(maps.Keys(files)) {
		sum := sha256.Sum256(bytes.ReplaceAll(files[name], []byte("\r\n"), []byte("\n")))
		list.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	}
	sum := sha256.Sum256(list.Bytes())
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Lock is LockFile's content for base b, as gantry extends vendor writes it.
func Lock(b *BaseInfo) []byte {
	var l baseLock
	l.Version = 1
	l.Extends = lockPin{Name: b.Name, Repo: b.Repo, Commit: b.Commit, Path: b.Path, Digest: b.Digest}
	out, _ := json.MarshalIndent(l, "", "  ") // plain strings always marshal
	return append(out, '\n')
}

type baseLock struct {
	Version int     `json:"version"`
	Extends lockPin `json:"extends"`
}

type lockPin struct {
	Name   string `json:"name"`
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Path   string `json:"path,omitempty"`
	Digest string `json:"digest"`
}

// VendoredFiles is every file of app's vendored copy of base name, keyed by
// slash path from that folder: nil, with no error, when there is no copy.
func VendoredFiles(app fs.FS, name string) (map[string][]byte, error) {
	dir := VendorPath(name)
	if fi, err := fs.Stat(app, dir); err != nil || !fi.IsDir() {
		return nil, nil
	}
	out := map[string][]byte{}
	err := fs.WalkDir(app, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(app, p)
		out[strings.TrimPrefix(p, dir+"/")] = b
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	return out, nil
}

// invalid is an extends-invalid error on the extends line.
func invalid(e *config.Extends, format string, a ...any) diag.Diagnostic {
	return OnExtends(e, config.ExtendsInvalid, diag.Error, e.Label()+": "+fmt.Sprintf(format, a...))
}

// LoadWith is Load with the base read through src in place of DefaultBase.
// A nil src reads no base: the project's own records alone, as the history
// rules compare them with a --base ref.
func LoadWith(fsys fs.FS, src BaseSource) (*Project, []diag.Diagnostic, error) {
	return load(fsys, src)
}

// loadBase reads the base gantry.yaml's extends names through src and adds
// its rulings to p's, each marked with the base's name. Every problem with
// the base itself is extends-invalid on the extends line, naming where in
// the base it is: the base is the project's to follow, not to fix. Then
// the project's own rulings, overrides and exemptions are checked against
// the base's, and its vendored copy against the base or the lock.
func (p *Project) loadBase(src BaseSource) ([]diag.Diagnostic, error) {
	e := p.Config.Extends
	fsys, info, ds := src.Base(p.FS, e)
	if c, ok := fsys.(io.Closer); ok {
		defer func() { _ = c.Close() }()
	}
	if slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Error }) {
		return ds, nil
	}
	if fsys == nil {
		return append(ds, invalid(e, "the base could not be read")), nil
	}
	info.Name, info.Repo, info.Commit, info.Path = e.Name, e.Repo, e.Commit, e.Path
	if e.Path != "" && info.Vendored == "" && !info.reread {
		fi, err := fs.Stat(fsys, e.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir():
			return append(ds, invalid(e, "no folder %s in %s", e.Path, where(e, info))), nil
		case err != nil:
			return nil, fmt.Errorf("read base %s: %w", e.Path, err)
		}
		fsys, _ = fs.Sub(fsys, e.Path) // config.Load checked the path
	}
	info.Files = map[string][]byte{}
	read := func(name string) ([]byte, error) {
		b, err := fs.ReadFile(fsys, name)
		if err == nil {
			info.Files[name] = b
		}
		return b, err
	}
	data, err := read(config.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		return append(ds, invalid(e, "no %s in %s", config.FileName, where(e, info))), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read base %s: %w", config.FileName, err)
	}
	prefix := BasePrefix + e.Name + "/"
	bcfg, cds := config.Load(data)
	if bcfg == nil {
		return append(ds, relay(e, prefix, cds)...), nil
	}
	if bcfg.Extends != nil {
		return append(ds, invalid(e, "it extends %q itself, and a base may not extend another project", bcfg.Extends.Name)), nil
	}
	info.Config = bcfg
	content := path.Clean(bcfg.Content)
	if !fs.ValidPath(content) || strings.Contains(content, `\`) {
		return append(ds, invalid(e, "its content %s is not a folder inside the base", bcfg.Content)), nil
	}
	dir := path.Join(content, "rulings")
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read base %s: %w", dir, err)
	}
	var rulings []*records.Ruling
	var bad []diag.Diagnostic
	for _, ent := range entries {
		stem, ok := strings.CutSuffix(ent.Name(), ".md")
		if !ok || stem == "" || ent.IsDir() {
			continue
		}
		name := path.Join(dir, ent.Name())
		b, err := read(name)
		if err != nil {
			return nil, fmt.Errorf("read base %s: %w", name, err)
		}
		r, rds := records.ParseRuling(prefix+name, b, bcfg.RequiredRulingFields)
		bad = append(bad, rds...)
		if r != nil {
			bad = append(bad, mismatch(prefix+name, stem, r.ID)...)
			r.Base = e.Name
			rulings = append(rulings, r)
		}
	}
	if len(bad) > 0 {
		return append(ds, relay(e, "", bad)...), nil
	}
	info.Digest = BaseDigest(info.Files)
	vds, err := vendorChecks(p.FS, e, info)
	if err != nil {
		return nil, err
	}
	ds = append(ds, vds...)
	ds = append(ds, p.mergeBase(e, rulings)...)
	info.Exempt = map[string]config.Exempt{}
	for _, x := range e.Exempt {
		info.Exempt[x.Ruling] = x
	}
	p.Extends = &info
	return ds, nil
}

// mergeBase adds the base's rulings to p's, and checks the extends block's
// overrides and exemptions against them. A project ruling with a base
// ruling's ID replaces it when extends.overrides lists it, and is
// extends-override-missing otherwise (the project's ruling is kept either
// way, so its own findings still point at its file). An override or
// exemption that names no base ruling, an override that no project ruling
// restates, an exemption of a platform gantry.yaml does not configure, and a
// ruling both overridden and exempted are extends-invalid at their entry.
func (p *Project) mergeBase(e *config.Extends, rulings []*records.Ruling) []diag.Diagnostic {
	var ds []diag.Diagnostic
	at := func(key string, line int, format string, a ...any) {
		ds = append(ds, diag.Diagnostic{Rule: config.ExtendsInvalid, Severity: diag.Error, File: config.FileName,
			Path: "extends." + key, Line: line, Message: "extends." + key + ": " + fmt.Sprintf(format, a...)})
	}
	base := map[string]*records.Ruling{}
	for _, r := range rulings {
		base[r.ID] = r
	}
	overridden := map[string]bool{}
	for _, o := range e.Overrides {
		overridden[o.Ruling] = true
		switch {
		case base[o.Ruling] == nil:
			at("overrides", o.Line, "base %q has no ruling %s", e.Name, o.Ruling)
		case p.Rulings[o.Ruling] == nil:
			at("overrides", o.Line, "no ruling of this project restates %s; add rulings/%s.md, or remove the override", o.Ruling, o.Ruling)
		}
	}
	for _, x := range e.Exempt {
		switch {
		case base[x.Ruling] == nil:
			at("exempt", x.Line, "base %q has no ruling %s", e.Name, x.Ruling)
		case overridden[x.Ruling]:
			at("exempt", x.Line, "%s is overridden, so this project's own ruling is followed; exempt it there or drop the override", x.Ruling)
		}
		for _, pf := range x.Platforms {
			if _, ok := p.Config.Platforms[pf]; !ok {
				at("exempt", x.Line, "platform %s is not one gantry.yaml configures", pf)
			}
		}
	}
	for _, r := range rulings {
		own := p.Rulings[r.ID]
		switch {
		case own == nil:
			p.Rulings[r.ID] = r
		case !overridden[r.ID]:
			ds = append(ds, diag.Diagnostic{Rule: ExtendsOverrideMissing, Severity: diag.Error, File: own.File, Path: "id", Line: own.Lines["id"],
				Message: fmt.Sprintf("ruling %s is also base %q's ruling (%s); list it in extends.overrides with the reason, or rename this one", r.ID, e.Name, r.File)})
		}
	}
	return ds
}

// IsBase reports whether r was read from the base: it is read-only, and
// the base's own checks, not this project's, hold its shape.
func IsBase(r *records.Ruling) bool { return r.Base != "" }

// Exempted reports whether the project does not follow base ruling r on
// platform pf ("" asks about the ruling as a whole: exempt on every
// platform).
func (p *Project) Exempted(r *records.Ruling, pf string) bool {
	if !IsBase(r) || p.Extends == nil {
		return false
	}
	x, ok := p.Extends.Exempt[r.ID]
	return ok && (len(x.Platforms) == 0 || pf != "" && slices.Contains(x.Platforms, pf))
}

// relay is extends-invalid for each diagnostic the base's own files gave,
// naming where in the base it is (prefix is put before a file name that
// does not have it).
func relay(e *config.Extends, prefix string, ds []diag.Diagnostic) []diag.Diagnostic {
	out := make([]diag.Diagnostic, 0, len(ds))
	for _, d := range ds {
		at := prefix + d.File
		if d.Line > 0 {
			at = fmt.Sprintf("%s:%d", at, d.Line)
		}
		out = append(out, invalid(e, "%s: %s (%s)", at, d.Message, d.Rule))
	}
	return out
}

// where names the tree the base was read from, for a message.
func where(e *config.Extends, info BaseInfo) string {
	switch {
	case info.Vendored != "":
		return fmt.Sprintf("the vendored copy in %s/", info.Vendored)
	case info.Local != "":
		return "the working tree at " + info.Local
	}
	return fmt.Sprintf("%s at commit %s", e.Repo, e.Commit)
}

// vendorChecks is extends-vendor-stale when app's vendored copy of the base
// does not hold the base at the pin. info is the base as the loader read
// it, its Digest set. Read from the copy, the copy is checked against
// LockFile: the lock must name the same base, repo, commit and path as
// gantry.yaml, and its digest must be the copy's. Read from git at the
// pin, a copy, when the project has one, is checked against the files
// read. A base read from a working tree checks nothing.
func vendorChecks(app fs.FS, e *config.Extends, info BaseInfo) ([]diag.Diagnostic, error) {
	dir := VendorPath(e.Name)
	stale := func(format string, a ...any) []diag.Diagnostic {
		return []diag.Diagnostic{OnExtends(e, ExtendsVendorStale, diag.Error,
			e.Label()+": "+fmt.Sprintf(format, a...)+"; run gantry extends vendor and commit "+dir+"/ and "+LockFile)}
	}
	if info.Local != "" || info.reread {
		return nil, nil
	}
	files, err := VendoredFiles(app, e.Name)
	if err != nil || files == nil {
		return nil, err
	}
	got := BaseDigest(files)
	if info.Vendored == "" {
		if got != info.Digest {
			return stale("the vendored copy in %s/ (%s) is not the base at the pinned commit %s (%s)", dir, got, e.Commit, info.Digest), nil
		}
		return nil, nil
	}
	b, err := fs.ReadFile(app, LockFile)
	if errors.Is(err, fs.ErrNotExist) {
		return stale("the vendored copy in %s/ cannot be checked: there is no %s", dir, LockFile), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", LockFile, err)
	}
	var lock baseLock
	if err := json.Unmarshal(b, &lock); err != nil {
		return stale("the vendored copy in %s/ cannot be checked: %s does not parse: %v", dir, LockFile, err), nil
	}
	l := lock.Extends
	switch {
	case l.Name != e.Name || l.Repo != e.Repo || l.Commit != e.Commit || l.Path != e.Path:
		return stale("%s was written for base %q (%s at commit %s%s), not the pin gantry.yaml names (%s at commit %s%s)",
			LockFile, l.Name, l.Repo, l.Commit, pathNote(l.Path), e.Repo, e.Commit, pathNote(e.Path)), nil
	case l.Digest != got:
		return stale("the vendored copy in %s/ (%s) is not the base %s records (%s): a file there was edited, added or removed", dir, got, LockFile, l.Digest), nil
	}
	return nil, nil
}

// pathNote is ", path <p>" for a base in a folder of its repository.
func pathNote(p string) string {
	if p == "" {
		return ""
	}
	return ", path " + p
}

// SourceFile is where r's file is in the project: its own File, or, for a
// base ruling, the same file in the vendored copy of its base, which is
// there once gantry extends vendor has run. Generated pages link there.
func SourceFile(r *records.Ruling) string {
	if !IsBase(r) {
		return r.File
	}
	return VendorPath(r.Base) + "/" + strings.TrimPrefix(r.File, BasePrefix+r.Base+"/")
}

// Source is the bytes of name as the project read it: one of its own files
// (Sources), or a base file under extends/<name>/. nil when it read none.
func (p *Project) Source(name string) []byte {
	if b, ok := p.Sources[name]; ok {
		return b
	}
	if p.Extends != nil {
		if rel, ok := strings.CutPrefix(name, BasePrefix+p.Extends.Name+"/"); ok {
			return p.Extends.Files[rel]
		}
	}
	return nil
}

// Exempted is the extends.exempt entry for base ruling r, and whether there
// is one. A nil BaseInfo has none.
func (b *BaseInfo) Exempted(r *records.Ruling) (config.Exempt, bool) {
	if b == nil || !IsBase(r) {
		return config.Exempt{}, false
	}
	x, ok := b.Exempt[r.ID]
	return x, ok
}
