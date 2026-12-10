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
	Rulings     struct{ Owners, Required []string }
	Defects     struct {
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
	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	var r raw
	if err := root.Decode(&r); err != nil { // the schema passed, so only a bug lands here
		return nil, []diag.Diagnostic{problem("config-invalid", root.Line, "", yamlschema.Message(err))}
	}
	return build(root, &r), nil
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
	}
	for _, dir := range r.Airframe {
		c.Airframe = append(c.Airframe, path.Clean(dir))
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

// orMap is m, or an empty map when m is nil.
func orMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
