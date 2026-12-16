// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package wasmbridge

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/core"
	"github.com/c65llc/gantry/internal/mcp"
)

// minimal is examples/minimal as Files.
func minimal(t *testing.T) core.Files {
	t.Helper()
	return example(t, "minimal")
}

// example is the repo's examples/<name> as Files.
func example(t *testing.T, name string) core.Files {
	t.Helper()
	root := filepath.Join("..", "..", "examples", name)
	f := core.Files{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304: a file under the repo's own examples
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		f[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	require.NoError(t, err)
	return f
}

// call runs Call with args marshalled and returns the decoded envelope.
func call(t *testing.T, fn string, args any) (ok bool, value json.RawMessage, msg string) {
	t.Helper()
	in, err := json.Marshal(args)
	require.NoError(t, err)
	var out struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(Call(fn, string(in))), &out))
	return out.OK, out.Value, out.Error
}

func wire(t *testing.T, v any, err error) string {
	t.Helper()
	require.NoError(t, err)
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func TestAgentFunctionsMatchTheMCPPackage(t *testing.T) {
	f := minimal(t)
	ok, value, msg := call(t, "agentTools", map[string]any{})
	require.True(t, ok, msg)
	want, err := json.Marshal(mcp.AgentTools())
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(value))

	args := json.RawMessage(`{"ref":"safe-area"}`)
	res, err := mcp.AgentCall(f, "gantry_show", args)
	require.NoError(t, err)
	want, err = json.Marshal(res)
	require.NoError(t, err)
	ok, value, msg = call(t, "agentCall", map[string]any{"files": f, "name": "gantry_show", "args": args})
	require.True(t, ok, msg)
	assert.JSONEq(t, sansAudit(t, string(want)), sansAudit(t, string(value)))

	ok, _, msg = call(t, "agentCall", map[string]any{"files": f, "name": "gantry_evidence_add"})
	assert.False(t, ok)
	assert.Contains(t, msg, "unknown tool")
}

func TestNames(t *testing.T) {
	assert.Equal(t, []string{"scope", "lint", "format", "generate", "model", "query", "edit", "rules", "refs", "symbols", "capture", "agentTools", "agentCall", "init", "fidelity"}, Names)
}

func TestNamesMatchFuncs(t *testing.T) {
	for _, n := range Names {
		assert.Contains(t, funcs, n)
	}
	assert.Len(t, funcs, len(Names))
}

func TestCallEveryName(t *testing.T) {
	f := minimal(t)
	args := map[string]map[string]any{
		"scope":      {"files": f},
		"lint":       {"files": f, "strict": true},
		"format":     {"files": f},
		"generate":   {"files": f},
		"model":      {"files": f},
		"query":      {"files": f, "expr": "rulings"},
		"edit":       {"files": f, "ops": []core.EditOp{}},
		"rules":      {},
		"agentTools": {},
		"agentCall":  {"files": f, "name": "gantry_lint", "args": map[string]any{}},
		"refs":       {"text": "@ruling:tabs", "defectPrefix": "D-", "markdown": true},
		"symbols":    {"path": "a.test.ts", "text": "it('x', f)", "platform": "web"},
		"capture": {
			"files":   f,
			"inputs":  []core.CaptureInput{{Name: "a.png", Data: "iVBORw0KGgo="}},
			"options": core.CaptureOptions{Platform: "web", Appearance: "light"},
			"head":    core.Head{Commit: "abc"},
		},
		"fidelity": {"files": example(t, "reference-slice"), "images": map[string]string{}, "options": core.FidelityOptions{}},
	}
	for _, n := range Names {
		t.Run(n, func(t *testing.T) {
			ok, _, msg := call(t, n, args[n])
			assert.True(t, ok, msg)
		})
	}
}

func TestFidelityMatchesCore(t *testing.T) {
	f := example(t, "reference-slice")
	for _, images := range []map[string]string{nil, {}} {
		want, err := core.Fidelity(f, images, core.FidelityOptions{Pass: "037"})
		ok, v, msg := call(t, "fidelity", map[string]any{"files": f, "images": images, "options": map[string]any{"pass": "037"}})
		require.True(t, ok, msg)
		assert.JSONEq(t, wire(t, want, err), string(v))
	}
}

func TestCallMatchesCore(t *testing.T) {
	f := minimal(t)
	lint, err := core.Lint(f, core.LintOptions{Strict: true})
	ok, v, _ := call(t, "lint", map[string]any{"files": f, "strict": true})
	require.True(t, ok)
	assert.JSONEq(t, wire(t, lint, err), string(v))

	ok, v, _ = call(t, "rules", map[string]any{})
	require.True(t, ok)
	assert.JSONEq(t, wire(t, core.Rules(), nil), string(v))

	ok, v, _ = call(t, "refs", map[string]any{"text": "é D-4 `@pass:1`", "defectPrefix": "D-", "markdown": false})
	require.True(t, ok)
	assert.JSONEq(t, wire(t, core.Refs("é D-4 `@pass:1`", "D-", false), nil), string(v))

	ok, v, _ = call(t, "symbols", map[string]any{"path": "T.swift", "text": "class T { func testA() {} }", "platform": "ios"})
	require.True(t, ok)
	assert.JSONEq(t, `[{"name":"T.testA","bare":"testA","line":0}]`, string(v))

	q, err := core.Query(f, "rulings")
	ok, v, _ = call(t, "query", map[string]any{"files": f, "expr": "rulings"})
	require.True(t, ok)
	assert.JSONEq(t, wire(t, q, err), string(v))
}

func TestCaptureThroughTheBridge(t *testing.T) {
	f := minimal(t)
	args := map[string]any{
		"files":   f,
		"inputs":  []core.CaptureInput{{Name: "a.png", Data: "iVBORw0KGgo="}},
		"options": core.CaptureOptions{Platform: "web", Appearance: "light"},
		"head":    core.Head{Commit: "abc", Dirty: true},
	}
	want, err := core.Capture(f, args["inputs"].([]core.CaptureInput), core.CaptureOptions{Platform: "web", Appearance: "light"}, core.Head{Commit: "abc", Dirty: true})
	ok, v, msg := call(t, "capture", args)
	require.True(t, ok, msg)
	assert.JSONEq(t, wire(t, want, err), string(v))
	assert.Contains(t, string(v), `"blobs":{"docs/design/evidence/blobs/`)

	// A refusal keeps the CLI's finding text.
	args["options"] = core.CaptureOptions{Platform: "beos", Appearance: "light"}
	ok, _, msg = call(t, "capture", args)
	assert.False(t, ok)
	assert.Equal(t, "capture: no platform beos in gantry.yaml", msg)

	// head and options are named, not positional: a misspelt one is refused.
	args["options"] = map[string]any{"platfrom": "web"}
	ok, _, msg = call(t, "capture", args)
	assert.False(t, ok)
	assert.Contains(t, msg, `unknown field "platfrom"`)
}

func TestCallUnknown(t *testing.T) {
	ok, _, msg := call(t, "explode", map[string]any{})
	assert.False(t, ok)
	assert.Equal(t, `unknown function "explode"`, msg)
}

func TestCallBadJSON(t *testing.T) {
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(Call("lint", "{")), &out))
	assert.False(t, out.OK)
	assert.Contains(t, out.Error, "lint: ")
}

func TestCallTrailingData(t *testing.T) {
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(Call("model", `{"files":{}} {}`)), &out))
	assert.False(t, out.OK)
	assert.Contains(t, out.Error, "model: invalid arguments")
}

func TestCallUnknownField(t *testing.T) {
	for _, fn := range Names {
		ok, _, msg := call(t, fn, map[string]any{"bogus": 1})
		assert.False(t, ok, fn)
		assert.Contains(t, msg, fn+`: invalid arguments: json: unknown field "bogus"`)
	}
}

func TestCoreErrorIsAnErrorEnvelope(t *testing.T) {
	ok, v, msg := call(t, "lint", map[string]any{"files": map[string]string{}})
	assert.False(t, ok)
	assert.Nil(t, v)
	assert.Contains(t, msg, "lint: ")
}

func TestCallPanicIsInternalError(t *testing.T) {
	saved := funcs["model"]
	t.Cleanup(func() { funcs["model"] = saved })
	funcs["model"] = func([]byte) (any, error) { panic("boom") }

	ok, _, msg := call(t, "model", map[string]any{})
	assert.False(t, ok)
	assert.Equal(t, "model: internal error: boom", msg)
}

func TestUnencodableValueIsAnErrorEnvelope(t *testing.T) {
	saved := funcs["model"]
	t.Cleanup(func() { funcs["model"] = saved })
	funcs["model"] = func([]byte) (any, error) { return func() {}, nil }

	ok, _, msg := call(t, "model", map[string]any{})
	assert.False(t, ok)
	assert.Contains(t, msg, "model: encoding the result")
}

// sansAudit is an agentCall result as JSON without its audit line, which
// names a random session and a duration, so two calls never match on it.
func sansAudit(t *testing.T, raw string) string {
	t.Helper()
	var v map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &v))
	assert.Contains(t, v["audit"], "class=read", "each call is audit-logged")
	delete(v, "audit")
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func TestInitMatchesCore(t *testing.T) {
	ok, value, msg := call(t, "init", map[string]any{"profile": "reference"})
	require.True(t, ok, msg)
	files, err := core.Init("reference")
	assert.JSONEq(t, wire(t, files, err), string(value))

	ok, value, msg = call(t, "init", map[string]any{})
	require.True(t, ok, msg)
	files, err = core.Init("minimal")
	assert.JSONEq(t, wire(t, files, err), string(value), "no profile is minimal")

	ok, _, msg = call(t, "init", map[string]any{"profile": "nope"})
	assert.False(t, ok)
	assert.Contains(t, msg, "unknown profile")
	ok, _, msg = call(t, "init", map[string]any{"platforms": []string{"web"}})
	assert.False(t, ok, "unknown fields are refused")
	assert.NotEmpty(t, msg)
}
