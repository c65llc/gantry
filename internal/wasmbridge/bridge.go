// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package wasmbridge is the JSON boundary between core and JavaScript.
// cmd/gantry-wasm exposes each of Names as globalThis.__gantry[name], a
// function from one JSON string to one JSON string, and calls Call; all the
// decoding, dispatch and error handling lives here, where the normal test
// run measures it.
//
// The argument is a JSON object holding the named arguments, such as
// {"files":{…},"strict":true}; unknown fields are refused, so a misspelt
// argument fails loudly instead of being ignored. The result is
// {"ok":true,"value":…} or {"ok":false,"error":"…"}. Call never panics.
package wasmbridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/mcp"
)

// Names are the functions the bridge exposes.
var Names = []string{"scope", "lint", "format", "generate", "model", "query", "edit", "rules", "refs", "symbols", "capture", "agentTools", "agentCall", "init", "fidelity"}

// funcs maps each of Names to its decoder and core call.
var funcs = map[string]func(arg []byte) (any, error){
	// agentTools and agentCall are the app's agent chat panel's tools: the
	// MCP server's, run on the files the page holds (internal/mcp/agent.go).
	"agentTools": func(arg []byte) (any, error) {
		var a struct{}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return mcp.AgentTools(), nil
	},
	"agentCall": func(arg []byte) (any, error) {
		var a struct {
			Files core.Files      `json:"files"`
			Name  string          `json:"name"`
			Args  json.RawMessage `json:"args"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return mcp.AgentCall(a.Files, a.Name, a.Args)
	},
	// init is New Project: the files gantry init writes, for the host to
	// write into the empty folder the person picked.
	"init": func(arg []byte) (any, error) {
		var a struct {
			Profile string `json:"profile"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Init(a.Profile)
	},
	"scope":    filesOnly(func(f core.Files) (any, error) { return core.Scope(f) }),
	"format":   filesOnly(func(f core.Files) (any, error) { return core.Format(f) }),
	"generate": filesOnly(func(f core.Files) (any, error) { return core.Generate(f) }),
	"model":    filesOnly(func(f core.Files) (any, error) { return core.Model(f) }),
	"lint": func(arg []byte) (any, error) {
		var a struct {
			Files    core.Files `json:"files"`
			Strict   bool       `json:"strict"`
			Base     core.Files `json:"base"`
			Ancestor core.Files `json:"ancestor"`
			Paths    []string   `json:"paths"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Lint(a.Files, core.LintOptions{Strict: a.Strict, Base: a.Base, Ancestor: a.Ancestor, Paths: a.Paths})
	},
	"query": func(arg []byte) (any, error) {
		var a struct {
			Files core.Files `json:"files"`
			Expr  string     `json:"expr"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Query(a.Files, a.Expr)
	},
	"edit": func(arg []byte) (any, error) {
		var a struct {
			Files core.Files    `json:"files"`
			Ops   []core.EditOp `json:"ops"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Edit(a.Files, a.Ops)
	},
	"rules": func(arg []byte) (any, error) {
		var a struct{}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Rules(), nil
	},
	"refs": func(arg []byte) (any, error) {
		var a struct {
			Text         string `json:"text"`
			DefectPrefix string `json:"defectPrefix"`
			Markdown     bool   `json:"markdown"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Refs(a.Text, a.DefectPrefix, a.Markdown), nil
	},
	"symbols": func(arg []byte) (any, error) {
		var a struct {
			Path     string `json:"path"`
			Text     string `json:"text"`
			Platform string `json:"platform"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Symbols(a.Path, a.Text, a.Platform), nil
	},
	"capture": func(arg []byte) (any, error) {
		var a struct {
			Files   core.Files          `json:"files"`
			Inputs  []core.CaptureInput `json:"inputs"`
			Options core.CaptureOptions `json:"options"`
			Head    core.Head           `json:"head"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Capture(a.Files, a.Inputs, a.Options, a.Head)
	},
	// fidelity is called twice: with no images for the files it needs,
	// then with them (core.Fidelity).
	"fidelity": func(arg []byte) (any, error) {
		var a struct {
			Files   core.Files           `json:"files"`
			Images  map[string]string    `json:"images"`
			Options core.FidelityOptions `json:"options"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return core.Fidelity(a.Files, a.Images, a.Options)
	},
}

// filesOnly adapts a core function whose only argument is the project.
func filesOnly(fn func(core.Files) (any, error)) func([]byte) (any, error) {
	return func(arg []byte) (any, error) {
		var a struct {
			Files core.Files `json:"files"`
		}
		if err := decode(arg, &a); err != nil {
			return nil, err
		}
		return fn(a.Files)
	}
}

// errArgs marks an argument that is not the JSON object a function takes.
var errArgs = errors.New("invalid arguments")

// decode reads arg, one JSON object, into v, refusing unknown fields and
// trailing data.
func decode(arg []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(arg))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %w", errArgs, err)
	}
	// More reports false before a '}' or ']', so ask for the next token:
	// only the end of the input is no trailing data.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: trailing data after the object", errArgs)
	}
	return nil
}

type success struct {
	OK    bool `json:"ok"`
	Value any  `json:"value"`
}

type failure struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// Call runs the bridge function fn on the JSON argument arg and returns
// the JSON envelope. A panic in core comes back as an internal error.
func Call(fn, arg string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fail(fmt.Errorf("%s: internal error: %v", fn, r))
		}
	}()
	f, ok := funcs[fn]
	if !ok {
		return fail(fmt.Errorf("unknown function %q", fn))
	}
	v, err := f([]byte(arg))
	if err != nil {
		return fail(fmt.Errorf("%s: %w", fn, err))
	}
	b, err := json.Marshal(success{OK: true, Value: v})
	if err != nil {
		return fail(fmt.Errorf("%s: encoding the result: %w", fn, err))
	}
	return string(b)
}

// fail is the error envelope for err. Marshalling a string cannot fail.
func fail(err error) string {
	b, _ := json.Marshal(failure{Error: err.Error()})
	return string(b)
}
