// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package records parses Gantry's five record types (rulings, defects,
// primers, passes and the evidence manifest) into typed values, reporting
// every problem as a diag.Diagnostic with a line number. Each parser checks
// the file against its JSON Schema first, so what it returns is well-formed.
// Whether it is also right (a status the config allows, a platform that
// exists, a test that resolves) is the lint rules' business.
package records

import (
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/frontmatter"
	"github.com/c65llc/gantry/internal/yamlschema"
)

// schemaInvalid is the rule that reports a record that does not match its
// schema.
const schemaInvalid = "schema-invalid"

// document is a record read as far as its schema: the YAML tree, the body
// after the front matter, and the diagnostics the schema raised.
type document struct {
	root *yaml.Node
	body []byte
	// bodyLine is the file line the body starts on.
	bodyLine int
	ds       []diag.Diagnostic
}

// ok reports whether the record may be decoded into its struct.
func (d *document) ok() bool { return len(d.ds) == 0 }

// loadMarkdown splits a Markdown record, rejects aliases, and validates the
// front matter against s.
func loadMarkdown(file string, src []byte, s *jsonschema.Schema) *document {
	root, body, bodyLine, err := frontmatter.Split(src)
	if err != nil {
		var fe *frontmatter.Error
		errors.As(err, &fe) // Split only returns *Error
		return &document{ds: []diag.Diagnostic{yamlschema.Problem(fe.Rule, file, fe.Line, "", fe.Msg)}}
	}
	d := &document{root: root, body: body, bodyLine: bodyLine}
	if d.ds = aliases(file, root); len(d.ds) > 0 {
		return d
	}
	d.ds = validate(file, s, root)
	return d
}

// aliases returns one diagnostic when root holds anchors, aliases or merge
// keys: the first, with a count of the others.
func aliases(file string, root *yaml.Node) []diag.Diagnostic {
	ds := yamlschema.RejectAliases(file, root, nil)
	if len(ds) > 1 {
		ds[0].Message += fmt.Sprintf(" (and %d more)", len(ds)-1)
		ds = ds[:1]
	}
	return ds
}

// validate checks root against s. A duplicate key is reported as a schema
// violation too.
func validate(file string, s *jsonschema.Schema, root *yaml.Node) []diag.Diagnostic {
	generic, err := yamlschema.Generic(root)
	if err != nil {
		return []diag.Diagnostic{yamlschema.Problem(schemaInvalid, file, yamlschema.Line(err), "", yamlschema.Message(err))}
	}
	return yamlschema.Validate(yamlschema.Options{File: file, Rule: schemaInvalid}, s, root, generic)
}

// decode decodes a document that passed its schema into a new T. A
// document with diagnostics gives none and returns them, sorted. A decode
// failure after the schema passed is a bug, but is reported rather than lost.
func decode[T any](file string, doc *document) (*T, []diag.Diagnostic) {
	if !doc.ok() {
		diag.Sort(doc.ds)
		return nil, doc.ds
	}
	v := new(T)
	if err := doc.root.Decode(v); err != nil {
		return nil, []diag.Diagnostic{yamlschema.Problem(schemaInvalid, file, doc.root.Line, "", yamlschema.Message(err))}
	}
	return v, nil
}
