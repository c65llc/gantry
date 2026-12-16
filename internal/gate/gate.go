// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package gate is the gate protocol (spec §6.6): a project's own check
// script prints a JSON report, and Judge refuses to believe a clean result
// that read nothing.
package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
)

// ErrTimeout is the error a gate run that outlived its timeout returns
// (hostexec.RunGate's ErrTimeout).
var ErrTimeout = errors.New("gate timed out")

// The rule IDs of the gates rung.
const (
	RuleFailed          = "gate-failed"
	RuleEmptyScan       = "gate-empty-scan"
	RuleSelftestMissing = "gate-selftest-missing"
)

// Check is one check a gate ran and how many items it scanned.
type Check struct {
	ID      string `json:"id"`
	Scanned int    `json:"scanned"`
}

// Selftest is the gate proving it can still detect what it checks for.
type Selftest struct {
	Flagged int  `json:"flagged"`
	Ignored int  `json:"ignored"`
	OK      bool `json:"ok"`
}

// Finding is one problem a gate found.
type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
	Rule    string `json:"rule"`
}

// Exemption is a place a gate was told to look away, and why.
type Exemption struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Marker string `json:"marker"`
	Reason string `json:"reason"`
}

// Report is what a gate prints.
type Report struct {
	Gate     string    `json:"gate"`
	Checks   []Check   `json:"checks"`
	Selftest *Selftest `json:"selftest"`
	Scanned  struct {
		Files int `json:"files"`
		Items int `json:"items"`
	} `json:"scanned"`
	Findings   []Finding   `json:"findings"`
	Exemptions []Exemption `json:"exemptions"`
}

// Judge decides whether the gate id, run as cfg, can be believed. stdout and
// exit are what it printed and its exit status; runErr is why it could not be
// run or timed out. It returns one diagnostic per problem, all errors, and the
// gate's tally row: examined is the items the gate scanned. A gate that
// printed nothing, or not JSON, has failed, however it exited.
func Judge(id string, cfg config.Gate, stdout []byte, exit int, runErr error) (ds []diag.Diagnostic, row diag.TallyRow) {
	row = diag.TallyRow{Rung: diag.RungGates, Rule: id}
	add := func(rule, file, path string, line int, format string, args ...any) {
		ds = append(ds, diag.Diagnostic{
			Rule: rule, Severity: diag.Error, File: file, Path: path, Line: line,
			Message: fmt.Sprintf(format, args...), Docs: diag.DocsURL(rule),
		})
	}
	here := func(rule, format string, args ...any) {
		add(rule, config.FileName, "gates."+id, 0, "gate "+id+": "+format, args...)
	}
	defer func() { row.Findings = len(ds) }()

	if runErr != nil {
		if errors.Is(runErr, ErrTimeout) {
			here(RuleFailed, "timed out after %s", cfg.Timeout)
		} else {
			here(RuleFailed, "could not run: %v", runErr)
		}
		return ds, row
	}
	var r Report
	if err := json.Unmarshal(stdout, &r); err != nil {
		here(RuleFailed, "printed no JSON report (exit %d): %v", exit, err)
		return ds, row
	}
	if r.Gate != id {
		here(RuleFailed, "reported itself as %q", r.Gate)
		return ds, row
	}
	row.Examined = r.Scanned.Items

	for _, f := range r.Findings {
		file := config.FileName
		path := "gates." + id
		if f.File != "" {
			file, path = f.File, ""
		}
		msg := f.Message
		if f.Rule != "" {
			msg = f.Rule + ": " + msg
		}
		add(RuleFailed, file, path, f.Line, "%s", msg)
	}
	if exit != 0 && len(r.Findings) == 0 {
		here(RuleFailed, "exited %d without reporting a finding", exit)
	}
	for _, e := range r.Exemptions {
		if strings.TrimSpace(e.Reason) == "" {
			file, path := e.File, ""
			if file == "" {
				file, path = config.FileName, "gates."+id
			}
			add(RuleFailed, file, path, e.Line, "gate %s: exemption %q has no reason", id, e.Marker)
		}
	}
	if missing, extra := checkDiff(cfg.Checks, r.Checks); len(missing)+len(extra) > 0 {
		here(RuleFailed, "reported checks differ from the declared ones: missing %s; undeclared %s",
			listOrNone(missing), listOrNone(extra))
	}

	// A negative count is no more a scan than zero.
	if r.Scanned.Items <= 0 {
		here(RuleEmptyScan, "scanned no items")
	}
	for _, c := range r.Checks {
		if c.Scanned <= 0 {
			here(RuleEmptyScan, "check %s scanned no items", c.ID)
		}
	}
	switch {
	case r.Selftest == nil || !r.Selftest.OK:
		here(RuleSelftestMissing, "has no passing selftest")
	case r.Selftest.Flagged <= 0:
		// A selftest that flags nothing proves nothing.
		here(RuleSelftestMissing, "selftest flagged nothing, so it proves nothing")
	}
	return ds, row
}

// checkDiff is the declared check IDs the report lacks and the reported ones
// that were not declared, each sorted.
func checkDiff(declared []string, reported []Check) (missing, extra []string) {
	got := make([]string, len(reported))
	for i, c := range reported {
		got[i] = c.ID
	}
	for _, d := range declared {
		if !slices.Contains(got, d) {
			missing = append(missing, d)
		}
	}
	for _, g := range got {
		if !slices.Contains(declared, g) {
			extra = append(extra, g)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	return slices.Compact(missing), slices.Compact(extra)
}

func listOrNone(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, ", ")
}
