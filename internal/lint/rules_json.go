// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"encoding/json"
	"io"

	"github.com/c65llc/gantry/internal/diag"
)

// ruleEntry is one rule in WriteRulesJSON's report.
type ruleEntry struct {
	ID      string        `json:"id"`
	Rung    diag.Rung     `json:"rung"`
	Kind    string        `json:"kind"`
	Default diag.Severity `json:"default"`
	Summary string        `json:"summary"`
	Docs    string        `json:"docs"`
	Skip    string        `json:"skip,omitempty"`
	CLI     bool          `json:"cli,omitempty"`
}

// WriteRulesJSON writes every listed finding ID (Listed), in Rules order, as
// {"version":1,"rules":[…]} with a two-space indent, "cli": true marking a
// finding the CLI reports itself while reading --base (no rule runs for it): what
// `gantry rules --json` prints and the MCP server's gantry_rules returns.
func WriteRulesJSON(w io.Writer) error {
	rules := Listed()
	report := struct {
		Version int         `json:"version"`
		Rules   []ruleEntry `json:"rules"`
	}{Version: 1, Rules: make([]ruleEntry, len(rules))}
	for i, r := range rules {
		report.Rules[i] = ruleEntry{
			ID: r.ID, Rung: r.Rung, Kind: r.Kind(), Default: r.Default,
			Summary: r.Summary, Docs: diag.DocsURL(r.ID), Skip: r.Skip, CLI: r.CLI,
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(report)
}
