// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package config parses gantry.yaml into a Config, filling in defaults and
// reporting every problem as a diag.Diagnostic with a line number. The file is
// validated against the JSON Schema first, so an unknown key is an error.
package config

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/refs"
	"github.com/c65llc/gantry/internal/schema"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// FileName is the project file's name; diagnostics from Load carry it.
const FileName = "gantry.yaml"

// The defaults Load applies to omitted keys.
const (
	DefaultContent    = "docs/design"
	DefaultTimeout    = 300 * time.Second
	DefaultDefectPfx  = "D-"
	DefaultDefectWide = 4
	DefaultPassWide   = 3
	DefaultBackend    = "lfs"
	// GitBackend stores evidence blobs as regular git objects, for a
	// repository whose host cannot serve Git LFS files.
	GitBackend = "git"
)

// Defaults for the lists a project usually leaves alone.
var (
	DefaultOwners     = []string{"os", "system", "split"}
	DefaultRequired   = []string{"noun", "owner", "cells", "assertion"}
	DefaultSeverities = []string{"blocking", "polish", "future"}
)

// Platform is one platform's display name and the globs of its test files.
type Platform struct {
	Label string
	Tests []string
}

// ClassOwes is what closing a defect of a class must carry: at least one of
// AnyOf or every one of AllOf (exactly one of the two is set), and, when
// AssertionKinds is set, an assertion of one of those kinds.
type ClassOwes struct{ AnyOf, AllOf, AssertionKinds []string }

// IDFormat is how new IDs are written: Prefix, then the number zero-padded
// to Width digits.
type IDFormat struct {
	Prefix string
	Width  int
}

// Gate is a project-owned check: a command that prints a JSON report, and the
// check IDs it reports.
type Gate struct {
	Run     string
	Checks  []string
	Timeout time.Duration
}

// Config is a parsed gantry.yaml with defaults applied.
type Config struct {
	Version              int
	Content              string
	Platforms            map[string]Platform
	PlatformOrder        []string // platform keys in the order they are written
	Core                 *Platform
	Appearances, Apps    []string
	DefectID             IDFormat
	PassWidth            int
	Owners               []string
	RequiredRulingFields []string
	Severities           []string
	Classes              map[string]ClassOwes
	ClassOrder           []string // class keys in the order they are written
	Gates                map[string]Gate
	EvidenceBackend      string
	// Uncaptured maps each platform whose captures are not automated yet to
	// why: shipped-unseen does not ask it for a fresh frame.
	Uncaptured map[string]string
	// Rules holds the severities lint.rules sets, by rule ID. Load checks the
	// shape of each entry, not that the rule exists.
	Rules map[string]diag.Severity
	// Citations is the set of repo-relative globs lint scans for record addresses.
	Citations []string
	// RetiredPaths maps migration stub paths to their replacements.
	RetiredPaths map[string]string
	// Airframe is the folders whose airframe.yaml @token and @component
	// references resolve against, cleaned, as written; nil when gantry.yaml
	// names none (AirframeRoots is then the root alone).
	Airframe []string
	// FigmaFiles lists the known design file keys; an empty list makes no claim.
	FigmaFiles []string
	// FigmaCommentTag selects root comments; empty uses #gantry.
	FigmaCommentTag string
	// PenpotBaseURL is the validated instance origin; an empty value uses
	// the default hosted instance. PenpotFiles contains known file UUIDs.
	PenpotBaseURL string
	PenpotFiles   []string
	// Extends names the pinned base project whose rulings this one
	// follows; nil when gantry.yaml has no extends block.
	Extends *Extends
	// Base says gantry.yaml sets base: true: the project is a base that
	// other projects extend, and its assertions resolve in their tests, not
	// its own. Load refuses it with tests, core, gates or extends.
	Base bool
}

// VendorDir is the folder of a project that holds the vendored copies of
// its base, which gantry extends vendor writes: base suite's files are
// under .gantry/base/suite/.
const VendorDir = ".gantry/base"

// Extends is the extends block: a base project pinned to one commit. Path
// is the folder of the base's gantry.yaml in its repository, a clean slash
// path such as app-design, or "" for the repository's root.
type Extends struct {
	Name, Repo, Commit, Path string
	Overrides                []Override // in file order
	Exempt                   []Exempt   // in file order
	Line                     int        // line of the extends key
}

// Override replaces the base ruling Ruling with the project's own ruling of
// the same id, for Reason.
type Override struct {
	Ruling, Reason string
	Line           int // line of the list item
}

// Exempt says the project does not follow the base ruling Ruling, for
// Reason: on the Platforms listed, or on every platform when none is.
type Exempt struct {
	Ruling, Reason string
	Platforms      []string
	Line           int // line of the list item
}

// Label names the base in a message: base "suite", with its folder in its
// repository when it has one (base "suite" (path app-design)).
func (e *Extends) Label() string {
	if e.Path == "" {
		return fmt.Sprintf("base %q", e.Name)
	}
	return fmt.Sprintf("base %q (path %s)", e.Name, e.Path)
}

// AirframeRoot is the default Airframe project folder: the project root.
const AirframeRoot = "."

// AirframeRoots is the folders whose airframe.yaml @token and @component
// references resolve against: Airframe as written, or the root alone.
func (c *Config) AirframeRoots() []string {
	if len(c.Airframe) == 0 {
		return []string{AirframeRoot}
	}
	return c.Airframe
}

// raw is gantry.yaml as written, decoded once the schema has passed it.
type raw struct {
	Version   int
	Content   string
	Platforms map[string]rawPlatform
	Core      *rawPlatform
	Apps      []string
	IDs       struct {
		Defect struct {
			Prefix string
			Width  int
		}
		Pass struct{ Width int }
	}
	Appearances []string
	Airframe    []string
	Figma       struct {
		Files      []string
		CommentTag string `yaml:"commentTag"`
	}
	Penpot struct {
		BaseURL string `yaml:"baseUrl"`
		Files   []string
	}
	Base    bool
	Extends *struct {
		Name, Repo, Commit, Path string
		Overrides                []struct{ Ruling, Reason string }
		Exempt                   []struct {
			Ruling, Reason string
			Platforms      []string
		}
	}
	Rulings struct{ Owners, Required []string }
	Defects struct {
		Severities []string
		Classes    map[string]struct {
			Owes struct {
				AnyOf          []string `yaml:"anyOf"`
				AllOf          []string `yaml:"allOf"`
				AssertionKinds []string `yaml:"assertionKinds"`
			}
		}
	}
	Gates map[string]struct {
		Run     string
		Checks  []string
		Timeout string
	}
	Evidence struct {
		Store      struct{ Backend string }
		Uncaptured map[string]string
	}
	Lint struct {
		Rules        map[string]string
		Citations    []string
		RetiredPaths map[string]string `yaml:"retiredPaths"`
	}
}

type rawPlatform struct {
	Label string
	Tests []string
}

// Load reads gantry.yaml. The Config is nil, and the diagnostics say why,
// when the YAML cannot be read or holds more than one document (yaml-syntax),
// when it uses anchors, aliases or merge keys (yaml-alias-not-allowed), or
// when it does not match the schema (config-invalid). The diagnostics are
// sorted.
func Load(data []byte) (*Config, []diag.Diagnostic) {
	root, ds := yamlschema.Decode(FileName, data)
	if root == nil {
		diag.Sort(ds)
		return nil, ds
	}
	generic, err := yamlschema.Generic(root)
	if err != nil { // a duplicate key
		return nil, []diag.Diagnostic{problem("config-invalid", yamlschema.Line(err), "", yamlschema.Message(err))}
	}
	ds = append(validate(root, generic), reservedCore(root)...)
	ds = append(ds, airframeRoots(root)...)
	ds = append(ds, penpotShape(root)...)
	ds = append(ds, extendsShape(root)...)
	for i := range ds {
		// The extends block reports under one rule, with the problems
		// found loading the base.
		if p := ds[i].Path; p == "extends" || strings.HasPrefix(p, "extends.") {
			ds[i].Rule = ExtendsInvalid
		}
	}
	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	var r raw
	if err := root.Decode(&r); err != nil { // the schema passed, so only a bug lands here
		return nil, []diag.Diagnostic{problem("config-invalid", root.Line, "", yamlschema.Message(err))}
	}
	if ds := baseClash(root, &r); len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	return build(root, &r), nil
}

// ExtendsInvalid is the rule of every problem with the extends block, and
// of a base that cannot be used.
const ExtendsInvalid = "extends-invalid"

// extendsShape reports what the schema cannot say about the extends block:
// a path that is not a clean folder inside the base's repository, a reason
// that is only space, and content inside the vendored copies' folder.
func extendsShape(root *yaml.Node) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if n := yamlschema.Child(root, "content"); n != nil && n.Kind == yaml.ScalarNode {
		if c := path.Clean(n.Value); c == VendorDir || strings.HasPrefix(c, VendorDir+"/") || c == path.Dir(VendorDir) {
			ds = append(ds, problem(ExtendsInvalid, n.Line, "content",
				fmt.Sprintf("content: %s is inside %s/, which holds the vendored copies of a base", n.Value, path.Dir(VendorDir))))
		}
	}
	ext := yamlschema.Child(root, "extends")
	if ext == nil || ext.Kind != yaml.MappingNode {
		return ds
	}
	if n := yamlschema.Child(ext, "path"); n != nil && n.Kind == yaml.ScalarNode && n.Value != "" {
		clean := path.Clean(n.Value)
		switch {
		case clean == ".":
			ds = append(ds, problem(ExtendsInvalid, n.Line, "extends.path",
				fmt.Sprintf("extends.path: %q names the repository's root; leave path out for a base at the root", n.Value)))
		case strings.Contains(n.Value, `\`) || clean != n.Value || !fs.ValidPath(clean):
			ds = append(ds, problem(ExtendsInvalid, n.Line, "extends.path",
				fmt.Sprintf("extends.path: %q must be a clean folder inside the base's repository, relative to its root and written with /, such as app-design", n.Value)))
		}
	}
	for _, list := range []string{"overrides", "exempt"} {
		items := yamlschema.Child(ext, list)
		if items == nil || items.Kind != yaml.SequenceNode {
			continue
		}
		for i, it := range items.Content {
			if n := yamlschema.Child(it, "reason"); n != nil && n.Kind == yaml.ScalarNode && n.Value != "" && strings.TrimSpace(n.Value) == "" {
				at := fmt.Sprintf("extends.%s[%d].reason", list, i)
				ds = append(ds, problem(ExtendsInvalid, n.Line, at, at+": the reason is blank; say why this project departs from the base"))
			}
		}
	}
	return ds
}

// baseClash reports what base: true rules out: a platform's tests, core
// and gates, which an assertion could resolve against, and extends, since
// a base may not extend another project. base: true leaves resolving the
// assertions to the apps that extend the base, so it may not stand beside
// tests of the project's own: it would silence assertion-unresolved there.
func baseClash(root *yaml.Node, r *raw) []diag.Diagnostic {
	if !r.Base {
		return nil
	}
	var locs [][]string
	for _, name := range yamlschema.Keys(root, "platforms") {
		if r.Platforms[name].Tests != nil {
			locs = append(locs, []string{"platforms", name, "tests"})
		}
	}
	for _, key := range []string{"core", "gates", "extends"} {
		if yamlschema.Child(root, key) != nil {
			locs = append(locs, []string{key})
		}
	}
	var ds []diag.Diagnostic
	for _, loc := range locs {
		at, line := yamlschema.LocateKey(root, loc[:len(loc)-1], loc[len(loc)-1])
		rule := "config-invalid"
		if at == "extends" {
			rule = ExtendsInvalid
		}
		ds = append(ds, problem(rule, line, at, at+": base: true marks a base, whose assertions resolve in the apps that extend it, so it has no tests, core, gates or extends of its own; remove "+at+", or base: true if this project is an app"))
	}
	return ds
}

// problem is an error diagnostic for gantry.yaml.
func problem(rule string, line int, path, msg string) diag.Diagnostic {
	return yamlschema.Problem(rule, FileName, line, path, msg)
}

// validate checks the document against the config schema.
func validate(root *yaml.Node, generic any) []diag.Diagnostic {
	return yamlschema.Validate(yamlschema.Options{
		File: FileName, Rule: "config-invalid",
		// The schema uses oneOf in one place: a class's owes.
		Union: func(string) string { return "owes must set exactly one of anyOf or allOf" },
	}, schema.Config(), root, generic)
}

// reservedCore reports a platform named core: that name is the pseudo-platform
// for shared-core tests, which is never a ruling cell.
func reservedCore(root *yaml.Node) []diag.Diagnostic {
	pf := yamlschema.Child(root, "platforms")
	if pf == nil {
		return nil
	}
	for i := 0; i+1 < len(pf.Content); i += 2 {
		if k := pf.Content[i]; k.Value == "core" {
			return []diag.Diagnostic{problem("config-invalid", k.Line, "platforms.core",
				"platforms.core: core is reserved for shared-core tests and cannot be a ruling cell; list it under the top-level core key")}
		}
	}
	return nil
}

// airframeRoots reports an airframe entry that is not a folder inside the
// project, written with /.
func airframeRoots(root *yaml.Node) []diag.Diagnostic {
	list := yamlschema.Child(root, "airframe")
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil
	}
	var ds []diag.Diagnostic
	for i, n := range list.Content {
		if n.Kind != yaml.ScalarNode {
			continue // the schema reports it
		}
		if dir := path.Clean(n.Value); strings.Contains(n.Value, `\`) || !fs.ValidPath(dir) {
			ds = append(ds, problem("config-invalid", n.Line, fmt.Sprintf("airframe[%d]", i),
				fmt.Sprintf("airframe[%d]: %s must be a folder inside the project, relative to its root and written with /", i, n.Value)))
		}
	}
	return ds
}

// penpotShape validates instance semantics beyond the structural schema.
func penpotShape(root *yaml.Node) []diag.Diagnostic {
	penpot := yamlschema.Child(root, "penpot")
	if penpot == nil || penpot.Kind != yaml.MappingNode {
		return nil
	}
	var findings []diag.Diagnostic
	if base := yamlschema.Child(penpot, "baseUrl"); base != nil && base.ShortTag() == "!!str" {
		if _, err := refs.ParsePenpotOrigin(base.Value); err != nil {
			findings = append(findings, problem("config-invalid", base.Line, "penpot.baseUrl", err.Error()))
		}
	}
	if files := yamlschema.Child(penpot, "files"); files != nil && files.Kind == yaml.SequenceNode {
		seen := map[string]bool{}
		for index, file := range files.Content {
			id := strings.ToLower(file.Value)
			if seen[id] {
				findings = append(findings, problem("config-invalid", file.Line, fmt.Sprintf("penpot.files[%d]", index), "Penpot file IDs must be unique ignoring UUID case"))
			}
			seen[id] = true
		}
	}
	return findings
}

// or returns v, or def when v is empty.
func or[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// orList returns v, or a copy of def when v is empty.
func orList(v, def []string) []string {
	if len(v) == 0 {
		return append([]string(nil), def...)
	}
	return v
}

// build turns a schema-valid document into a Config with defaults applied.
func build(root *yaml.Node, r *raw) *Config {
	c := &Config{
		Version:              r.Version,
		Content:              or(r.Content, DefaultContent),
		Platforms:            map[string]Platform{},
		PlatformOrder:        yamlschema.Keys(root, "platforms"),
		Appearances:          r.Appearances,
		Apps:                 r.Apps,
		DefectID:             IDFormat{or(r.IDs.Defect.Prefix, DefaultDefectPfx), or(r.IDs.Defect.Width, DefaultDefectWide)},
		PassWidth:            or(r.IDs.Pass.Width, DefaultPassWide),
		Owners:               orList(r.Rulings.Owners, DefaultOwners),
		RequiredRulingFields: orList(r.Rulings.Required, DefaultRequired),
		Severities:           orList(r.Defects.Severities, DefaultSeverities),
		Classes:              map[string]ClassOwes{},
		ClassOrder:           yamlschema.Keys(root, "defects", "classes"),
		Gates:                map[string]Gate{},
		EvidenceBackend:      or(r.Evidence.Store.Backend, DefaultBackend),
		Uncaptured:           orMap(r.Evidence.Uncaptured),
		Rules:                map[string]diag.Severity{},
		Citations:            r.Lint.Citations,
		RetiredPaths:         r.Lint.RetiredPaths,
		Base:                 r.Base,
		FigmaFiles:           r.Figma.Files,
		FigmaCommentTag:      r.Figma.CommentTag,
	}
	if r.Penpot.BaseURL != "" {
		c.PenpotBaseURL, _ = refs.ParsePenpotOrigin(r.Penpot.BaseURL)
	}
	for _, id := range r.Penpot.Files {
		c.PenpotFiles = append(c.PenpotFiles, strings.ToLower(id))
	}
	for _, dir := range r.Airframe {
		c.Airframe = append(c.Airframe, path.Clean(dir))
	}
	if x := r.Extends; x != nil {
		c.Extends = buildExtends(root, x.Name, x.Repo, x.Commit, x.Path)
		ext := yamlschema.Child(root, "extends")
		items := func(key string, i int) int {
			if l := yamlschema.Child(ext, key); l != nil && i < len(l.Content) {
				return l.Content[i].Line
			}
			return 0
		}
		for i, o := range x.Overrides {
			c.Extends.Overrides = append(c.Extends.Overrides, Override{Ruling: o.Ruling, Reason: o.Reason, Line: items("overrides", i)})
		}
		for i, o := range x.Exempt {
			c.Extends.Exempt = append(c.Extends.Exempt, Exempt{Ruling: o.Ruling, Reason: o.Reason, Platforms: o.Platforms, Line: items("exempt", i)})
		}
	}
	for name, p := range r.Platforms {
		c.Platforms[name] = Platform{Label: or(p.Label, name), Tests: p.Tests}
	}
	if r.Core != nil {
		c.Core = &Platform{Label: r.Core.Label, Tests: r.Core.Tests}
	}
	for name, cl := range r.Defects.Classes {
		o := cl.Owes
		c.Classes[name] = ClassOwes{AnyOf: o.AnyOf, AllOf: o.AllOf, AssertionKinds: o.AssertionKinds}
	}
	for name, g := range r.Gates {
		// The schema's pattern guarantees a positive duration that parses.
		timeout, _ := time.ParseDuration(g.Timeout)
		c.Gates[name] = Gate{Run: g.Run, Checks: g.Checks, Timeout: or(timeout, DefaultTimeout)}
	}
	for id, sev := range r.Lint.Rules {
		c.Rules[id] = diag.Severity(sev)
	}
	return c
}

// buildExtends is the extends block's pin, its line the extends key's.
func buildExtends(root *yaml.Node, name, repo, commit, dir string) *Extends {
	e := &Extends{Name: name, Repo: repo, Commit: commit, Path: dir}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "extends" {
			e.Line = root.Content[i].Line
		}
	}
	return e
}

// orMap is m, or an empty map when m is nil.
func orMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
