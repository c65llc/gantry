// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package config parses gantry.yaml into a Config, filling in defaults and
// reporting every problem as a diag.Diagnostic with a line number. The file is
// validated against the JSON Schema first, so an unknown key is an error.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/schema"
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
	// Rules holds the severities lint.rules sets, by rule ID. Load checks the
	// shape of each entry, not that the rule exists.
	Rules map[string]diag.Severity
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
	Evidence struct{ Store struct{ Backend string } }
	Lint     struct{ Rules map[string]string }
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
	root, ds := decode(data)
	if root == nil {
		diag.Sort(ds)
		return nil, ds
	}
	var generic any
	if err := root.Decode(&generic); err != nil { // a duplicate key
		return nil, []diag.Diagnostic{problem("config-invalid", yamlLine(err), "", yamlMessage(err))}
	}
	ds = append(validate(root, generic), reservedCore(root)...)
	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	var r raw
	if err := root.Decode(&r); err != nil { // the schema passed, so only a bug lands here
		return nil, []diag.Diagnostic{problem("config-invalid", root.Line, "", yamlMessage(err))}
	}
	return build(root, &r), nil
}

// decode reads data as exactly one YAML document and returns its root node. A
// nil root comes with the diagnostics that explain it.
func decode(data []byte) (*yaml.Node, []diag.Diagnostic) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, []diag.Diagnostic{problem("yaml-syntax", yamlLine(err), "", yamlMessage(err))}
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case err == nil:
		return nil, []diag.Diagnostic{problem("yaml-syntax", next.Line, "",
			fmt.Sprintf("%s must hold one YAML document; a second starts on line %d", FileName, next.Line))}
	case !errors.Is(err, io.EOF):
		return nil, []diag.Diagnostic{problem("yaml-syntax", yamlLine(err), "", yamlMessage(err))}
	}
	if ds := rejectAliases(&doc, nil); len(ds) > 0 {
		return nil, ds
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0], nil
	}
	return &yaml.Node{}, nil
}

// rejectAliases appends a diagnostic for every anchor, alias and merge key
// under n. They are never expanded, so an alias bomb costs nothing.
func rejectAliases(n *yaml.Node, ds []diag.Diagnostic) []diag.Diagnostic {
	switch {
	case n.Kind == yaml.AliasNode:
		ds = append(ds, problem("yaml-alias-not-allowed", n.Line, "", "aliases are not allowed (*"+n.Value+")"))
		return ds
	case n.Anchor != "":
		ds = append(ds, problem("yaml-alias-not-allowed", n.Line, "", "anchors are not allowed (&"+n.Anchor+")"))
	case n.Tag == "!!merge":
		ds = append(ds, problem("yaml-alias-not-allowed", n.Line, "", "merge keys are not allowed"))
	}
	for _, c := range n.Content {
		ds = rejectAliases(c, ds)
	}
	return ds
}

// problem is an error diagnostic for gantry.yaml.
func problem(rule string, line int, path, msg string) diag.Diagnostic {
	return diag.Diagnostic{
		Rule: rule, Severity: diag.Error, File: FileName, Path: path, Line: line,
		Message: msg, Docs: diag.DocsURL(rule),
	}
}

// idRE is the shape of a platform, class, gate or rule name.
var idRE = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

var (
	lineRE   = regexp.MustCompile(`line (\d+)`)
	prefixRE = regexp.MustCompile(`^yaml: (unmarshal errors:\n\s*)?(line \d+: )?`)
)

// yamlLine pulls the line number out of a yaml error, or 0.
func yamlLine(err error) int {
	m := lineRE.FindStringSubmatch(err.Error())
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// yamlMessage is a yaml error without the prefix the diagnostic's own line
// already says.
func yamlMessage(err error) string { return prefixRE.ReplaceAllString(err.Error(), "") }

// validate checks the decoded document against the schema and returns one
// config-invalid diagnostic per leaf violation, placed at the offending node.
func validate(root *yaml.Node, generic any) []diag.Diagnostic {
	err := schema.Config().Validate(generic)
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return nil
	}
	p := message.NewPrinter(language.English)
	var ds []diag.Diagnostic
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		_, isOneOf := e.ErrorKind.(*kind.OneOf)
		if len(e.Causes) > 0 && !isOneOf {
			for _, c := range e.Causes {
				walk(c)
			}
			return
		}
		path, line := locate(root, e.InstanceLocation)
		if extra, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
			// Point at each unknown key, not at the mapping that holds it.
			for _, key := range extra.Properties {
				kp, kl := locateKey(root, e.InstanceLocation, key)
				msg := kp + ": unknown key " + key
				if !idRE.MatchString(key) {
					msg += " (names are lowercase and kebab-case)"
				}
				ds = append(ds, problem("config-invalid", kl, kp, msg))
			}
			return
		}
		msg := e.ErrorKind.LocalizedString(p)
		if isOneOf {
			// The schema uses oneOf in one place: a class's owes.
			msg = "owes must set exactly one of anyOf or allOf"
		}
		if path != "" {
			msg = path + ": " + msg
		}
		ds = append(ds, problem("config-invalid", line, path, msg))
	}
	walk(ve)
	return ds
}

// locate follows an instance location down root and returns its dotted,
// indexed path and the line of the deepest node it reaches.
func locate(root *yaml.Node, loc []string) (string, int) {
	n, path := root, ""
	for _, tok := range loc {
		next := child(n, tok)
		if next == nil {
			break
		}
		switch {
		case n.Kind == yaml.SequenceNode:
			path += "[" + tok + "]"
		case path == "":
			path = tok
		default:
			path += "." + tok
		}
		n = next
	}
	return path, n.Line
}

// locateKey is locate for a key of the mapping at loc: the key's path, and the
// line the key is written on.
func locateKey(root *yaml.Node, loc []string, key string) (string, int) {
	path, line := locate(root, append(loc[:len(loc):len(loc)], key))
	if m := follow(root, loc); m != nil {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				line = m.Content[i].Line
			}
		}
	}
	return path, line
}

// follow returns the node at an instance location, or nil.
func follow(n *yaml.Node, loc []string) *yaml.Node {
	for _, tok := range loc {
		if n = child(n, tok); n == nil {
			return nil
		}
	}
	return n
}

// child returns n's child for one path token: a mapping's value for key tok,
// or a sequence's tok-th item.
func child(n *yaml.Node, tok string) *yaml.Node {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == tok {
				return n.Content[i+1]
			}
		}
	case yaml.SequenceNode:
		if i, err := strconv.Atoi(tok); err == nil && i >= 0 && i < len(n.Content) {
			return n.Content[i]
		}
	}
	return nil
}

// keys returns the keys of the mapping at the path under n, in file order.
func keys(n *yaml.Node, path ...string) []string {
	if n = follow(n, path); n == nil {
		return nil
	}
	var out []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, n.Content[i].Value)
	}
	return out
}

// reservedCore reports a platform named core: that name is the pseudo-platform
// for shared-core tests, which is never a ruling cell.
func reservedCore(root *yaml.Node) []diag.Diagnostic {
	pf := child(root, "platforms")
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
		PlatformOrder:        keys(root, "platforms"),
		Appearances:          r.Appearances,
		Apps:                 r.Apps,
		DefectID:             IDFormat{or(r.IDs.Defect.Prefix, DefaultDefectPfx), or(r.IDs.Defect.Width, DefaultDefectWide)},
		PassWidth:            or(r.IDs.Pass.Width, DefaultPassWide),
		Owners:               orList(r.Rulings.Owners, DefaultOwners),
		RequiredRulingFields: orList(r.Rulings.Required, DefaultRequired),
		Severities:           orList(r.Defects.Severities, DefaultSeverities),
		Classes:              map[string]ClassOwes{},
		ClassOrder:           keys(root, "defects", "classes"),
		Gates:                map[string]Gate{},
		EvidenceBackend:      or(r.Evidence.Store.Backend, DefaultBackend),
		Rules:                map[string]diag.Severity{},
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
