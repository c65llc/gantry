// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package schema holds the JSON Schemas (draft 2020-12) for Gantry's files,
// for editors and agents, and compiles them for the loaders. They accept what
// the loaders accept wherever JSON Schema can say so; rules it cannot express
// are left to the loaders and lint.
package schema

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Kinds are the schemas Print knows, sorted.
var Kinds = []string{"config", "defect", "manifest", "pass", "primer", "ruling"}

// kinds holds each schema's URL and document. The URL is the schema's $id.
var kinds = map[string]struct {
	url  string
	data []byte
}{
	"config":   {"https://gantry.c65llc.com/schema/v1/config.json", configSchema},
	"defect":   {"https://gantry.c65llc.com/schema/v1/defect.json", defectSchema},
	"manifest": {"https://gantry.c65llc.com/schema/v1/manifest.json", manifestSchema},
	"pass":     {"https://gantry.c65llc.com/schema/v1/pass.json", passSchema},
	"primer":   {"https://gantry.c65llc.com/schema/v1/primer.json", primerSchema},
	"ruling":   {"https://gantry.c65llc.com/schema/v1/ruling.json", rulingSchema},
}

//go:embed config.schema.json
var configSchema []byte

//go:embed defect.schema.json
var defectSchema []byte

//go:embed manifest.schema.json
var manifestSchema []byte

//go:embed pass.schema.json
var passSchema []byte

//go:embed primer.schema.json
var primerSchema []byte

//go:embed ruling.schema.json
var rulingSchema []byte

// The compiled schemas. Each panics if its embedded schema does not compile,
// which the package's tests rule out.
var (
	// Config is the schema for gantry.yaml.
	Config = compiled("config")
	// Ruling is the schema for a ruling's front matter.
	Ruling = compiled("ruling")
	// Defect is the schema for a defect's front matter.
	Defect = compiled("defect")
	// Primer is the schema for a primer's front matter.
	Primer = compiled("primer")
	// Pass is the schema for a pass's front matter.
	Pass = compiled("pass")
	// Manifest is the schema for evidence/manifest.yaml.
	Manifest = compiled("manifest")
)

// compiled returns a function that compiles the named schema once.
func compiled(kind string) func() *jsonschema.Schema {
	return sync.OnceValue(func() *jsonschema.Schema {
		k := kinds[kind]
		return must(compile(k.url, k.data))
	})
}

// compile compiles one schema document under url.
func compile(url string, data []byte) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("schema %s is not JSON: %w", url, err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("adding schema %s: %w", url, err)
	}
	return c.Compile(url)
}

// must returns v, or panics with err: the embedded schemas are fixed at build
// time, so a failure to compile one is a bug, not a runtime condition.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Print returns a copy of the named schema's JSON, ending in a newline.
func Print(kind string) ([]byte, error) {
	if k, ok := kinds[kind]; ok {
		return bytes.Clone(k.data), nil
	}
	return nil, fmt.Errorf("unknown schema %q; choose one of %s", kind, strings.Join(Kinds, ", "))
}
