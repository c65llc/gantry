// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/c65llc/gantry/internal/gate"
)

func TestWriteGateReportShouldReadAsTextOnATerminal(t *testing.T) {
	rep := gate.Report{
		Gate:       "motion",
		Checks:     []gate.Check{{ID: "duration", Scanned: 35}},
		Findings:   []gate.Finding{{File: "docs/design/evidence.yaml", Line: 4, Rule: "duration", Message: "drifts: amend <ruling>"}, {Rule: "traces", Message: "none"}},
		Exemptions: []gate.Exemption{{File: "docs/design/rulings/x.md", Reason: "slow on purpose"}},
	}
	var out bytes.Buffer
	writeGateReport(&out, rep, true)
	assert.Equal(t, `docs/design/evidence.yaml:4 duration: drifts: amend <ruling>
traces: none
accepted in docs/design/rulings/x.md: slow on purpose
duration: examined 35
gate motion: 2 findings
`, out.String())

	out.Reset()
	writeGateReport(&out, rep, false)
	assert.Contains(t, out.String(), `"message": "drifts: amend <ruling>"`)
	assert.Equal(t, "1 finding", countOf(1, "finding"))
}

func TestIsReadShouldBeFalseForAPipe(t *testing.T) {
	assert.False(t, isRead(&stickyWriter{w: &bytes.Buffer{}}))
}
