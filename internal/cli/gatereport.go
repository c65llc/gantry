// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/c65llc/gantry/internal/gate"
	"github.com/c65llc/gantry/internal/osfs"
)

// gateJSONFlag is the flag of the commands that are gates themselves.
var gateJSONFlag = Flag{Name: "json", Summary: "print the gate report as JSON on a terminal too, as sweep reads it from a pipe"}

// isRead reports whether the command's output goes to a terminal, where
// someone reads it, rather than to gantry sweep.
func isRead(w io.Writer) bool {
	if s, ok := w.(*stickyWriter); ok {
		w = s.w
	}
	return osfs.IsTerminal(w)
}

// writeGateReport prints a gate's report: for a reader as text, and
// otherwise as the JSON gantry sweep reads.
func writeGateReport(w io.Writer, rep gate.Report, asText bool) {
	if !asText {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(rep) // a write error is Run's to report
		return
	}
	for _, f := range rep.Findings {
		at := f.File
		if at != "" && f.Line > 0 {
			at += ":" + strconv.Itoa(f.Line)
		}
		if at != "" {
			at += " "
		}
		_, _ = fmt.Fprintf(w, "%s%s: %s\n", at, f.Rule, f.Message)
	}
	for _, x := range rep.Exemptions {
		_, _ = fmt.Fprintf(w, "accepted in %s: %s\n", x.File, x.Reason)
	}
	for _, c := range rep.Checks {
		_, _ = fmt.Fprintf(w, "%s: examined %d\n", c.ID, c.Scanned)
	}
	_, _ = fmt.Fprintf(w, "gate %s: %s\n", rep.Gate, countOf(len(rep.Findings), "finding"))
}

// countOf is n things, as "1 finding" or "2 findings".
func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
