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
var Kinds = []string{"config"}

const configURL = "https://gantry.c65llc.com/schema/v1/config.json"

//go:embed config.schema.json
var configSchema []byte

// Config is the compiled schema for gantry.yaml. It panics if the embedded
// schema does not compile, which the package's tests rule out.
var Config = sync.OnceValue(func() *jsonschema.Schema {
	return must(compile(configURL, configSchema))
})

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
	if kind == "config" {
		return bytes.Clone(configSchema), nil
	}
	return nil, fmt.Errorf("unknown schema %q; choose one of %s", kind, strings.Join(Kinds, ", "))
}
