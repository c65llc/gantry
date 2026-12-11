// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package diag

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// WriteText writes ds in sorted order, one per line, as
// "file:line: severity rule: message (path)", then the tally, one row per
// rule, as "rung rule: examined N, findings M", with " (+K baselined)" when
// the baseline suppressed some. The ":line" part is left out
// when the line is unknown, and " (path)" when the path is empty. A finding
// about no file (sibling-unchecked counts references across the project)
// has no "file:" prefix at all: "severity rule: message".
func WriteText(w io.Writer, ds []Diagnostic, tally []TallyRow) {
	var b strings.Builder
	for _, d := range sorted(ds) {
		if d.File != "" {
			b.WriteString(d.File)
			if d.Line > 0 {
				fmt.Fprintf(&b, ":%d", d.Line)
			}
			b.WriteString(": ")
		}
		fmt.Fprintf(&b, "%s %s: %s", d.Severity, d.Rule, d.Message)
		if d.Path != "" {
			fmt.Fprintf(&b, " (%s)", d.Path)
		}
		b.WriteByte('\n')
	}
	for _, r := range sortedTally(tally) {
		fmt.Fprintf(&b, "%s %s: examined %d, findings %d", r.Rung, r.Rule, r.Examined, r.Findings)
		if r.Baselined > 0 {
			fmt.Fprintf(&b, " (+%d baselined)", r.Baselined)
		}
		if r.Skipped != "" {
			fmt.Fprintf(&b, " (skipped: %s)", r.Skipped)
		}
		if r.Note != "" {
			fmt.Fprintf(&b, " (note: %s)", r.Note)
		}
		b.WriteByte('\n')
	}
	_, _ = io.WriteString(w, b.String())
}

// report is the JSON document WriteJSON emits.
type report struct {
	Version  int          `json:"version"`
	Errors   []Diagnostic `json:"errors"`
	Warnings []Diagnostic `json:"warnings"`
	Infos    []Diagnostic `json:"infos"`
	Tally    []TallyRow   `json:"tally"`
}

// WriteJSON writes ds and the tally as
// {"version":1,"errors":[…],"warnings":[…],"infos":[…],"tally":[…]} with a
// two-space indent, each list in sorted order. Findings at Off are dropped.
func WriteJSON(w io.Writer, ds []Diagnostic, tally []TallyRow) error {
	r := report{
		Version:  1,
		Errors:   []Diagnostic{},
		Warnings: []Diagnostic{},
		Infos:    []Diagnostic{},
		Tally:    sortedTally(tally),
	}
	if r.Tally == nil {
		r.Tally = []TallyRow{}
	}
	for _, d := range sorted(ds) {
		switch d.Severity {
		case Error:
			r.Errors = append(r.Errors, d)
		case Warn:
			r.Warnings = append(r.Warnings, d)
		case Info:
			r.Infos = append(r.Infos, d)
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// ghData escapes a workflow-command message.
var ghData = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")

// ghProp escapes a workflow-command property value.
var ghProp = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")

// WriteGitHub writes each finding as a GitHub workflow command
// (::error, ::warning or ::notice with file, line and title=rule; file and
// line only when the finding names a file), then the
// tally as a Markdown table for $GITHUB_STEP_SUMMARY. Findings at Off are
// dropped, and the table is left out when there are no tally rows.
func WriteGitHub(w io.Writer, ds []Diagnostic, tally []TallyRow) {
	var b strings.Builder
	for _, d := range sorted(ds) {
		var level string
		switch d.Severity {
		case Error:
			level = "error"
		case Warn:
			level = "warning"
		case Info:
			level = "notice"
		default:
			continue
		}
		// A finding about no file is an annotation on the run, not on a
		// file: no file= or line= property.
		fmt.Fprintf(&b, "::%s ", level)
		if d.File != "" {
			fmt.Fprintf(&b, "file=%s,", ghProp.Replace(d.File))
			if d.Line > 0 {
				fmt.Fprintf(&b, "line=%d,", d.Line)
			}
		}
		fmt.Fprintf(&b, "title=%s::%s\n", ghProp.Replace(d.Rule), ghData.Replace(d.Message))
	}
	if len(tally) > 0 {
		b.WriteString("| Rung | Rule | Examined | Findings | Skipped |\n")
		b.WriteString("| --- | --- | ---: | ---: | --- |\n")
		cell := strings.NewReplacer("|", `\|`)
		for _, r := range sortedTally(tally) {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %s |\n",
				cell.Replace(string(r.Rung)), cell.Replace(r.Rule), r.Examined, r.Findings, cell.Replace(skippedOrNote(r)))
		}
	}
	_, _ = io.WriteString(w, b.String())
}

// skippedOrNote is a tally row's last cell in the GitHub summary: the
// reason the rule was skipped, or its note, marked as one.
func skippedOrNote(r TallyRow) string {
	if r.Note != "" && r.Skipped == "" {
		return "note: " + r.Note
	}
	return r.Skipped
}
