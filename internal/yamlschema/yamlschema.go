// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package yamlschema is the strict YAML machinery every Gantry file shares:
// decoding one document with anchors, aliases and merge keys rejected,
// validating it against a JSON Schema with each violation placed at its line
// and dotted path, and walking the node tree to find those lines. Gantry's
// config and its records load through it, so they report problems the same
// way.
package yamlschema

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/c65llc/gantry/internal/diag"
)

// Problem is an error diagnostic for file.
func Problem(rule, file string, line int, path, msg string) diag.Diagnostic {
	return diag.Diagnostic{
		Rule: rule, Severity: diag.Error, File: file, Path: path, Line: line,
		Message: msg, Docs: diag.DocsURL(rule),
	}
}

// Decode reads data as exactly one YAML document and returns its root node. A
// nil root comes with the diagnostics that explain it: yaml-syntax for broken
// YAML or a second document, yaml-alias-not-allowed for an anchor, alias or
// merge key. An empty document yields a root of the zero Kind.
func Decode(file string, data []byte) (*yaml.Node, []diag.Diagnostic) {
	doc, ds := DecodeDocument(file, data)
	if doc == nil {
		return nil, ds
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0], nil
	}
	return &yaml.Node{}, nil
}

// DecodeDocument is Decode, but returns the document node itself, which holds
// the comments before and after the root. It has no Content when the document
// is empty.
func DecodeDocument(file string, data []byte) (*yaml.Node, []diag.Diagnostic) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, []diag.Diagnostic{Problem("yaml-syntax", file, Line(err), "", Message(err))}
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case err == nil:
		return nil, []diag.Diagnostic{Problem("yaml-syntax", file, next.Line, "",
			fmt.Sprintf("%s must hold one YAML document; a second starts on line %d", file, next.Line))}
	case !errors.Is(err, io.EOF):
		return nil, []diag.Diagnostic{Problem("yaml-syntax", file, Line(err), "", Message(err))}
	}
	if ds := RejectAliases(file, &doc, nil); len(ds) > 0 {
		return nil, ds
	}
	return &doc, nil
}

// RejectAliases appends a yaml-alias-not-allowed diagnostic for every anchor,
// alias and merge key under n. They are never expanded, so an alias bomb
// costs nothing.
func RejectAliases(file string, n *yaml.Node, ds []diag.Diagnostic) []diag.Diagnostic {
	switch {
	case n.Kind == yaml.AliasNode:
		return append(ds, Problem("yaml-alias-not-allowed", file, n.Line, "", "aliases are not allowed (*"+n.Value+")"))
	case n.Anchor != "":
		ds = append(ds, Problem("yaml-alias-not-allowed", file, n.Line, "", "anchors are not allowed (&"+n.Anchor+")"))
	case n.Tag == "!!merge":
		ds = append(ds, Problem("yaml-alias-not-allowed", file, n.Line, "", "merge keys are not allowed"))
	}
	for _, c := range n.Content {
		ds = RejectAliases(file, c, ds)
	}
	return ds
}

// Generic decodes root into plain Go values for schema validation. Dates stay
// strings (JSON Schema has no timestamp). A duplicate key is an error. The
// tree is left as it was.
func Generic(root *yaml.Node) (any, error) {
	var generic any
	err := dates(root).Decode(&generic)
	return generic, err
}

// dates returns a copy of n in which timestamp scalars are plain strings.
func dates(n *yaml.Node) *yaml.Node {
	c := *n
	if c.Kind == yaml.ScalarNode && c.Tag == "!!timestamp" {
		c.Tag = "!!str"
	}
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, k := range n.Content {
		c.Content[i] = dates(k)
	}
	return &c
}

var (
	lineRE   = regexp.MustCompile(`line (\d+)`)
	prefixRE = regexp.MustCompile(`^yaml: (unmarshal errors:\n\s*)?(line \d+: )?`)
	// idRE is the shape of a platform, class, gate or rule name.
	idRE = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
)

// Line pulls the line number out of a yaml error, or 0.
func Line(err error) int {
	m := lineRE.FindStringSubmatch(err.Error())
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// Message is a yaml error without the prefix the diagnostic's own line
// already says.
func Message(err error) string { return prefixRE.ReplaceAllString(err.Error(), "") }

// Options says how Validate reports a violation.
type Options struct {
	File string // the file the diagnostics name
	Rule string // the rule they carry: config-invalid, schema-invalid
	// Union words the violation of a oneOf at path. A nil Union uses a
	// generic message.
	Union func(path string) string
}

// Validate checks the decoded document against s and returns one diagnostic
// per leaf violation, placed at the offending node. generic is Generic(root).
func Validate(o Options, s *jsonschema.Schema, root *yaml.Node, generic any) []diag.Diagnostic {
	err := s.Validate(generic)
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
		path, line := Locate(root, e.InstanceLocation)
		if extra, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
			// Point at each unknown key, not at the mapping that holds it.
			for _, key := range extra.Properties {
				kp, kl := LocateKey(root, e.InstanceLocation, key)
				msg := kp + ": unknown key " + key
				if !idRE.MatchString(key) {
					msg += " (names are lowercase and kebab-case)"
				}
				ds = append(ds, Problem(o.Rule, o.File, kl, kp, msg))
			}
			return
		}
		msg := e.ErrorKind.LocalizedString(p)
		if isOneOf {
			msg = "does not match exactly one of the allowed forms"
			if o.Union != nil {
				msg = o.Union(path)
			}
		}
		if path != "" {
			msg = path + ": " + msg
		}
		ds = append(ds, Problem(o.Rule, o.File, line, path, msg))
	}
	walk(ve)
	return ds
}

// Locate follows an instance location down root and returns its dotted,
// indexed path and the line of the deepest node it reaches.
func Locate(root *yaml.Node, loc []string) (string, int) {
	n, path := root, ""
	for _, tok := range loc {
		next := Child(n, tok)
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

// LocateKey is Locate for a key of the mapping at loc: the key's path, and the
// line the key is written on.
func LocateKey(root *yaml.Node, loc []string, key string) (string, int) {
	path, line := Locate(root, append(loc[:len(loc):len(loc)], key))
	if m := Follow(root, loc); m != nil {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				line = m.Content[i].Line
			}
		}
	}
	return path, line
}

// Follow returns the node at an instance location, or nil.
func Follow(n *yaml.Node, loc []string) *yaml.Node {
	for _, tok := range loc {
		if n = Child(n, tok); n == nil {
			return nil
		}
	}
	return n
}

// Child returns n's child for one path token: a mapping's value for key tok,
// or a sequence's tok-th item.
func Child(n *yaml.Node, tok string) *yaml.Node {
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

// Keys returns the keys of the mapping at the path under n, in file order.
func Keys(n *yaml.Node, path ...string) []string {
	if n = Follow(n, path); n == nil {
		return nil
	}
	var out []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, n.Content[i].Value)
	}
	return out
}

// Lines maps the dotted, indexed path of every mapping key and sequence item
// under root to the line it is written on. The paths read like the ones
// Locate returns.
func Lines(root *yaml.Node) map[string]int {
	out := map[string]int{}
	var walk func(n *yaml.Node, path string)
	walk = func(n *yaml.Node, path string) {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := n.Content[i].Value
				if path != "" {
					k = path + "." + k
				}
				out[k] = n.Content[i].Line
				walk(n.Content[i+1], k)
			}
		case yaml.SequenceNode:
			for i, item := range n.Content {
				k := path + "[" + strconv.Itoa(i) + "]"
				out[k] = item.Line
				walk(item, k)
			}
		}
	}
	walk(root, "")
	return out
}

// Shift adds delta to the line of n and every node under it, for a YAML
// fragment that starts partway down a file.
func Shift(n *yaml.Node, delta int) {
	n.Line += delta
	for _, c := range n.Content {
		Shift(c, delta)
	}
}
