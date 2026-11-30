// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package scaffold

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/records"
)

func TestNewPrimerLine(t *testing.T) {
	m := defectFS(cfgWidth3, "D-10")
	chosen := records.PrimerLine{ID: "safe-area", Wrong: "Pin at the edge", Right: "Use the safe area", Defect: "D-10", Why: "Avoid overlap", Reference: "ui/tabs"}
	file, data, err := NewPrimerLine(load(t, m), "ios", chosen)
	require.NoError(t, err)
	assert.Equal(t, "docs/design/primers/ios.md", file)
	parsed, ds := records.ParsePrimer(file, data)
	require.Empty(t, ds)
	require.Equal(t, []records.PrimerLine{chosen}, parsed.Lines)

	m[file] = append(data, []byte("# Context\n\nNotes.\n")...)
	p := load(t, m)
	_, _, err = NewPrimerLine(p, "ios", chosen)
	assert.ErrorContains(t, err, "already exists")

	auto := records.PrimerLine{Wrong: "123! Keep the real words together", Right: "Prefer stable IDs", Defect: "D-10"}
	_, data, err = NewPrimerLine(p, "ios", auto)
	require.NoError(t, err)
	parsed, ds = records.ParsePrimer(file, data)
	require.Empty(t, ds)
	require.Len(t, parsed.Lines, 2)
	assert.Equal(t, "keep-the-real-words", parsed.Lines[1].ID)
	assert.Equal(t, "# Context\n\nNotes.\n", string(parsed.Body))
}

func TestNewPrimerLineValidation(t *testing.T) {
	m := defectFS(cfgWidth3, "D-10")
	p := load(t, m)
	line := records.PrimerLine{Wrong: "Too close", Right: "Inset", Defect: "D-10"}
	_, _, err := NewPrimerLine(p, "fake", line)
	assert.ErrorContains(t, err, "unknown platform")
	_, _, err = NewPrimerLine(p, "ios", records.PrimerLine{})
	assert.ErrorContains(t, err, "--wrong and --right")
	missing := line
	missing.Defect = "D-99"
	_, _, err = NewPrimerLine(p, "ios", missing)
	assert.ErrorContains(t, err, "unknown defect")
	badID := line
	badID.ID = "123"
	_, _, err = NewPrimerLine(p, "ios", badID)
	assert.ErrorContains(t, err, "start with a letter")
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: ios\n---\nNotes.\n")
	_, data, err := NewPrimerLine(load(t, m), "ios", line)
	require.NoError(t, err)
	assert.Contains(t, string(data), "id: too-close")
	m["docs/design/primers/ios.md"] = []byte("---\nplatform: [\n---\n")
	_, _, err = NewPrimerLine(load(t, m), "ios", line)
	assert.ErrorContains(t, err, "did not load")
}
