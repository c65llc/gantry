// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package importer

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/project"
)

const (
	oldPath = "old/ledger.md"
	newPath = "docs/design/rulings/tabs.md"
	oldText = "# Tabs\n\nStill under review. Café.\n"
)

func example() (project.MemFS, Plan, []Override) {
	m := project.MemFS{
		"gantry.yaml":                  []byte("version: 1\nplatforms:\n  ios: {}\n"),
		"docs/design/rulings/.gitkeep": nil,
		oldPath:                        []byte(oldText),
	}
	p := Plan{Version: 1, Sources: []Source{{oldPath, fmt.Sprintf("%x", sha256.Sum256(m[oldPath])), newPath,
		[]Span{{0, len(oldText), "Ruling and remaining notes"}}}},
		Records:   []Record{{newPath, oldPath, "Design context.\n", map[string]any{"id": "tabs", "noun": "Tabs"}}},
		Questions: []Question{{newPath, "/status"}}}
	o := []Override{{newPath, "/status", "The source describes a draft.", "Still under review", json.RawMessage(`"proposed"`)}}
	return m, p, o
}

func TestPrepareApplyAndRefuseStub(t *testing.T) {
	fsys, plan, answers := example()
	m, err := Prepare(fsys, plan, answers)
	require.NoError(t, err)
	assert.Equal(t, []SourceReport{{oldPath, len(oldText), 1, newPath}}, m.Report().Sources)
	assert.Equal(t, []string{newPath}, m.Report().Records)
	assert.Equal(t, 1, m.Report().Overrides)
	assert.Zero(t, m.Report().LoadFailures)
	assert.NotContains(t, fsys, newPath, "preview writes nothing")
	assert.NotContains(t, plan.Records[0].Fields, "status")
	require.NoError(t, m.Apply(fsys))
	assert.Contains(t, string(fsys[newPath]), "status: proposed")
	assert.Contains(t, string(fsys[oldPath]), StubMarker)
	assert.Contains(t, string(fsys[oldPath]), "../docs/design/rulings/tabs.md")
	assert.Contains(t, fsys, baseline.File)
	assert.Contains(t, fsys, "docs/design/generated/ledger.md")
	_, err = Prepare(fsys, plan, answers)
	assert.ErrorContains(t, err, "already a Gantry migration stub")
}

func TestPrepareReportsBaselineDebt(t *testing.T) {
	fsys, plan, answers := example()
	answers[0].Value = json.RawMessage(`"ruled"`)
	m, err := Prepare(fsys, plan, answers)
	require.NoError(t, err)
	assert.Contains(t, m.Report().Baseline, RuleCount{"ruling-assertion-missing", 1})
	require.NoError(t, m.Apply(fsys))
	entries, err := baseline.Load(fsys)
	require.NoError(t, err)
	assert.NotEmpty(t, entries)
}

func TestPrepareRejectsInvalidPlans(t *testing.T) {
	for _, tc := range []struct {
		name, errorText string
		modify          func(project.MemFS, *Plan, *[]Override)
	}{
		{"version", "version 1", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Version = 2 }},
		{"source missing", oldPath, func(m project.MemFS, _ *Plan, _ *[]Override) { delete(m, oldPath) }},
		{"changed", "not the UTF-8 source", func(m project.MemFS, _ *Plan, _ *[]Override) { m[oldPath] = []byte("changed") }},
		{"old record", "invalid source", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources[0].File = newPath }},
		{"bad destination", "invalid source", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources[0].Destination = "../out.md" }},
		{"duplicate source", "duplicate source", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources = append(p.Sources, p.Sources[0]) }},
		{"gap", "coverage stops", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources[0].Coverage[0].End = 6 }},
		{"split rune", "invalid coverage span", func(_ project.MemFS, p *Plan, _ *[]Override) {
			p.Sources[0].Coverage[0].End = strings.Index(oldText, "é") + 1
		}},
		{"coverage reason", "invalid coverage span", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources[0].Coverage[0].Reason = " " }},
		{"bad record path", "needs a valid record path", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Records[0].File = "other.md" }},
		{"duplicate record", "is repeated", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Records = append(p.Records, p.Records[0]) }},
		{"unknown question", "invalid or repeated question", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Questions[0].File = "other.md" }},
		{"unanswered", "unanswered question", func(_ project.MemFS, _ *Plan, o *[]Override) { *o = nil }},
		{"extra override", "no unanswered question", func(_ project.MemFS, _ *Plan, o *[]Override) { *o = append(*o, (*o)[0]) }},
		{"unsupported quote", "needs a reason and a quote", func(_ project.MemFS, _ *Plan, o *[]Override) { (*o)[0].Quote = "made up" }},
		{"bad value", "invalid character", func(_ project.MemFS, _ *Plan, o *[]Override) { (*o)[0].Value = json.RawMessage(`?`) }},
		{"bad pointer", "needs a JSON pointer", func(_ project.MemFS, p *Plan, o *[]Override) {
			p.Questions[0].Field, (*o)[0].Field = "status", "status"
		}},
		{"schema failure", "could not load cleanly", func(_ project.MemFS, _ *Plan, o *[]Override) { (*o)[0].Value = json.RawMessage(`"made-up-status"`) }},
		{"no replacement", "has no replacement", func(_ project.MemFS, p *Plan, _ *[]Override) { p.Sources[0].Destination = "docs/design/rulings/no.md" }},
		{"no project", "gantry.yaml", func(m project.MemFS, _ *Plan, _ *[]Override) { delete(m, "gantry.yaml") }},
		{"record conflict", "would overwrite", func(m project.MemFS, _ *Plan, _ *[]Override) {
			m[newPath] = []byte("---\nid: tabs\nnoun: Existing\nstatus: proposed\n---\n")
		}},
		{"baseline conflict", "would overwrite", func(m project.MemFS, _ *Plan, _ *[]Override) { m[baseline.File] = []byte(`{"version":1,"entries":[]}`) }},
		{"baseline malformed", "unexpected end", func(m project.MemFS, _ *Plan, _ *[]Override) { m[baseline.File] = []byte("{") }},
		{"generated orphan", "generated-stale", func(m project.MemFS, _ *Plan, _ *[]Override) { m["docs/design/generated/old.md"] = []byte("a") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys, plan, answers := example()
			tc.modify(fsys, &plan, &answers)
			_, err := Prepare(fsys, plan, answers)
			assert.ErrorContains(t, err, tc.errorText)
		})
	}
}

func TestOverrideObjectAndArrayPaths(t *testing.T) {
	fields := map[string]any{"items": []any{map[string]any{"a/b": "old"}, "old"}}
	require.NoError(t, setField(fields, "/items/0/a~1b", "new"))
	require.NoError(t, setField(fields, "/items/1", "new"))
	assert.Equal(t, []any{map[string]any{"a/b": "new"}, "new"}, fields["items"])
	assert.ErrorContains(t, setField(fields, "/items/2", "x"), "invalid array index")
	assert.ErrorContains(t, setField(fields, "/items/~2", "x"), "pointer escape")
	assert.ErrorContains(t, setField(fields, "/no/child", "x"), "is not an object")
}

func TestRecordPaths(t *testing.T) {
	assert.True(t, recordPath(".", "passes/001-one/pass.md"))
	assert.True(t, recordPath("kb", "kb/primers/ios.md"))
	assert.False(t, recordPath("kb", "kb/../rulings/x.md"))
	assert.False(t, recordPath(".", "rulings/subdir/x.md"))
	assert.False(t, recordPath(".", "rulings/.md"))
	assert.False(t, recordPath(".", "passes/001/a.md"))
}

func TestPrepareRejectsIgnoredRecord(t *testing.T) {
	fsys, plan, answers := example()
	plan.Sources[0].Destination = "docs/design/generated/ledger.md"
	plan.Records[0].File = "docs/design/rulings/.md"
	plan.Questions[0].File = plan.Records[0].File
	answers[0].File = plan.Records[0].File
	_, err := Prepare(fsys, plan, answers)
	assert.ErrorContains(t, err, "needs a valid record path")
	assert.Equal(t, oldText, string(fsys[oldPath]))
}

func TestDecodePlan(t *testing.T) {
	var plan Plan
	require.NoError(t, Decode(strings.NewReader(`{"version":1}`), &plan))
	assert.Equal(t, 1, plan.Version)
	assert.ErrorContains(t, Decode(strings.NewReader(`{"version":1,"typo":true}`), &plan), "unknown field")
	assert.ErrorContains(t, Decode(strings.NewReader(`{} {}`), &plan), "single JSON value")
}

type writeFailure struct {
	project.MemFS
	file string
}

func (m writeFailure) WriteFile(file string, data []byte) error {
	if file == m.file {
		return errors.New("write failed")
	}
	return m.MemFS.WriteFile(file, data)
}

func TestApplyChecksForChangesAndRollsBack(t *testing.T) {
	fsys, plan, answers := example()
	fsys["docs/design/generated/ledger.md"] = []byte("previous page")
	m, err := Prepare(fsys, plan, answers)
	require.NoError(t, err)
	fsys[oldPath] = []byte("edited later")
	assert.ErrorContains(t, m.Apply(fsys), "changed after")
	assert.NotContains(t, fsys, newPath)

	fsys[oldPath] = []byte(oldText)
	assert.ErrorContains(t, m.Apply(writeFailure{fsys, oldPath}), "write failed")
	assert.Equal(t, oldText, string(fsys[oldPath]))
	assert.Equal(t, "previous page", string(fsys["docs/design/generated/ledger.md"]))
	assert.NotContains(t, fsys, newPath)
	assert.NotContains(t, fsys, baseline.File)
	_, err = fs.Stat(fsys, "docs/design/generated/platforms/ios.md")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestApplyKeepsIdenticalRecords(t *testing.T) {
	fsys, plan, answers := example()
	fsys[newPath] = []byte("---\nid: tabs\nnoun: Tabs\nstatus: proposed\n---\nDesign context.\n")
	m, err := Prepare(fsys, plan, answers)
	require.NoError(t, err)
	require.NoError(t, m.Apply(writeFailure{fsys, newPath}), "identical record is left alone")
}

func TestOverlayReadDirErrors(t *testing.T) {
	o := overlay{FS: project.MemFS{"file": []byte("x"), "ok/b": []byte("b")}, files: project.MemFS{"ok/a": []byte("a")}}
	_, err := o.ReadDir("file")
	require.Error(t, err)
	_, err = o.ReadDir("missing")
	require.ErrorIs(t, err, fs.ErrNotExist)
	entries, err := o.ReadDir("ok")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "a", entries[0].Name())
	assert.Equal(t, "b", entries[1].Name())
	_, err = snapshotFile(o, "ok")
	require.Error(t, err, "a directory cannot be staged as a file")
}

func TestRelativeStubPaths(t *testing.T) {
	assert.Equal(t, "docs/design/generated/ledger.md", relative("ledger.md", "docs/design/generated/ledger.md"))
	assert.Equal(t, "design/generated/ledger.md", relative("docs/old.md", "docs/design/generated/ledger.md"))
}

func TestStubCanPointAtGeneratedPage(t *testing.T) {
	fsys, plan, answers := example()
	plan.Sources[0].Destination = "docs/design/generated/ledger.md"
	m, err := Prepare(fsys, plan, answers)
	require.NoError(t, err)
	require.NoError(t, m.Apply(fsys))
	assert.Contains(t, string(fsys[oldPath]), "../docs/design/generated/ledger.md")

	fsys, plan, answers = example()
	fsys["docs/design/generated/folder/wrong.md"] = []byte("stale output")
	plan.Sources[0].Destination = "docs/design/generated/folder"
	_, err = Prepare(fsys, plan, answers)
	assert.ErrorContains(t, err, "must be a file")
}
