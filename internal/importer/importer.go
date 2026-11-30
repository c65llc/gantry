// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package importer applies a project-specific parser's migration plan.
package importer

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/c65llc/gantry/internal/baseline"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/format"
	"github.com/c65llc/gantry/internal/generate"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/lintrun"
	"github.com/c65llc/gantry/internal/project"
)

// StubMarker identifies a legacy file that has already been migrated.
const StubMarker = "<!-- Gantry migration stub -->"

// Plan is the versioned output of an adopter’s deterministic parser.
type Plan struct {
	Version   int        `json:"version"`
	Sources   []Source   `json:"sources"`
	Records   []Record   `json:"records"`
	Questions []Question `json:"questions"`
}

// Source names the exact input bytes and the record or page that replaces them.
type Source struct {
	File, SHA256, Destination string
	Coverage                  []Span
}

// Span accounts for a half-open range of UTF-8 bytes in a legacy source.
type Span struct {
	Start, End int
	Reason     string
}

// Record describes one destination record before applying overrides.
type Record struct {
	File, Source, Body string
	Fields             map[string]any
}

// Question marks one record field whose value requires a decision.
type Question struct {
	File, Field string
}

// Override answers one question with a value, a literal quote, and a reason.
type Override struct {
	File, Field, Reason, Quote string
	Value                      json.RawMessage
}

// SourceReport summarizes the validated coverage of one input file.
type SourceReport struct {
	File        string `json:"file"`
	Bytes       int    `json:"bytes"`
	Spans       int    `json:"spans"`
	Destination string `json:"destination"`
}

// RuleCount is a baseline finding count for one lint rule.
type RuleCount struct {
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

// Report is the coverage and lint summary of a validated migration.
type Report struct {
	Sources      []SourceReport `json:"sources"`
	Records      []string       `json:"records"`
	Overrides    int            `json:"overrides"`
	LoadFailures int            `json:"loadFailures"`
	Baseline     []RuleCount    `json:"baseline"`
}

// Decode reads a single JSON plan or overrides file. Unknown fields are
// errors so a typo cannot silently change what the importer does.
func Decode(r io.Reader, value any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("expected a single JSON value")
	}
	return nil
}

// Prepare validates the complete migration against an overlay without
// changing the project. Apply writes only the prepared bytes.
func Prepare(fsys fs.FS, plan Plan, overrides []Override) (*Migration, error) {
	if plan.Version != 1 || len(plan.Sources) == 0 || len(plan.Records) == 0 {
		return nil, errors.New("import needs version 1, at least one source, and at least one record")
	}
	p, err := load(fsys)
	if err != nil {
		return nil, err
	}
	m := &Migration{patch: overlay{FS: fsys, files: project.MemFS{}}, old: map[string]snapshot{},
		report: Report{Sources: []SourceReport{}, Records: []string{}, Baseline: []RuleCount{}, Overrides: len(overrides)}}
	sources, err := m.prepareSources(p, plan.Sources)
	if err != nil {
		return nil, err
	}
	records := map[string]Record{}
	for _, r := range plan.Records {
		if _, ok := sources[r.Source]; !ok || !recordPath(p.Config.Content, r.File) {
			return nil, fmt.Errorf("record %q needs a valid record path and a listed source", r.File)
		}
		if _, duplicate := records[r.File]; duplicate || r.Fields == nil {
			return nil, fmt.Errorf("record %q is repeated or has no fields", r.File)
		}
		r.Fields = maps.Clone(r.Fields)
		records[r.File] = r
	}
	if err := applyOverrides(records, sources, plan.Questions, overrides); err != nil {
		return nil, err
	}
	for _, file := range slices.Sorted(maps.Keys(records)) {
		r := records[file]
		yml, err := yaml.Marshal(r.Fields)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		data, err := format.File(file, fmt.Appendf(nil, "---\n%s---\n%s", yml, r.Body), p.Config)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if err := m.stage(file, data, false); err != nil {
			return nil, err
		}
		m.report.Records = append(m.report.Records, file)
	}
	if err := m.finish(plan.Sources, sources); err != nil {
		return nil, err
	}
	return m, nil
}

func load(fsys fs.FS) (*project.Project, error) {
	p, ds, err := project.Load(fsys)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return nil, fmt.Errorf("project could not load cleanly: %s: %s: %s", d.File, d.Rule, d.Message)
		}
	}
	return p, nil
}

func recordPath(content, file string) bool {
	prefix := path.Join(content) + "/"
	if path.Clean(content) == "." {
		prefix = ""
	}
	rel, ok := strings.CutPrefix(file, prefix)
	if !ok || !validPath(file) {
		return false
	}
	parts := strings.Split(rel, "/")
	switch parts[0] {
	case "rulings", "defects", "primers":
		return len(parts) == 2 && parts[1] != ".md" && path.Ext(parts[1]) == ".md"
	case "passes":
		return len(parts) == 3 && parts[2] == "pass.md"
	default:
		return false
	}
}

func validPath(file string) bool {
	return file != "." && fs.ValidPath(file) && !strings.ContainsAny(file, "\\:#?\r\n") &&
		file != ".git" && !strings.HasPrefix(file, ".git/")
}

func (m *Migration) prepareSources(p *project.Project, list []Source) (map[string][]byte, error) {
	sources := map[string][]byte{}
	generatedDir, _ := generate.Dir(p)
	for _, s := range list {
		destination := recordPath(p.Config.Content, s.Destination) || strings.HasPrefix(s.Destination, generatedDir+"/")
		if !destination || !validPath(s.File) || path.Ext(s.File) != ".md" || !validPath(s.Destination) ||
			strings.HasPrefix(s.File, generatedDir+"/") || recordPath(p.Config.Content, s.File) {
			return nil, fmt.Errorf("invalid source or replacement path for %q", s.File)
		}
		if _, duplicate := sources[s.File]; duplicate {
			return nil, fmt.Errorf("duplicate source %q", s.File)
		}
		data, err := fs.ReadFile(m.patch.FS, s.File)
		if err != nil {
			return nil, err
		}
		if bytes.HasPrefix(data, []byte(StubMarker)) {
			return nil, fmt.Errorf("%s is already a Gantry migration stub", s.File)
		}
		if !utf8.Valid(data) || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(data)), s.SHA256) {
			return nil, fmt.Errorf("%s is not the UTF-8 source captured in the plan", s.File)
		}
		if err := coverage(s, data); err != nil {
			return nil, err
		}
		sources[s.File] = data
		m.report.Sources = append(m.report.Sources, SourceReport{s.File, len(data), len(s.Coverage), s.Destination})
	}
	slices.SortFunc(m.report.Sources, func(a, b SourceReport) int { return strings.Compare(a.File, b.File) })
	return sources, nil
}

func coverage(source Source, data []byte) error {
	next := 0
	for _, span := range source.Coverage {
		if span.Start != next || span.End <= span.Start || span.End > len(data) ||
			(span.End < len(data) && !utf8.RuneStart(data[span.End])) || strings.TrimSpace(span.Reason) == "" {
			return fmt.Errorf("%s: invalid coverage span starting at byte %d", source.File, span.Start)
		}
		next = span.End
	}
	if next != len(data) {
		return fmt.Errorf("%s: coverage stops at byte %d of %d", source.File, next, len(data))
	}
	return nil
}

func (m *Migration) finish(sources []Source, original map[string][]byte) error {
	p, err := load(m.patch)
	if err != nil {
		return err
	}
	loaded := p.RecordFiles()
	for _, file := range m.report.Records {
		if _, ok := slices.BinarySearch(loaded, file); !ok {
			return fmt.Errorf("%s was not loaded as a Gantry record", file)
		}
	}
	generated := generate.All(p)
	for _, file := range slices.Sorted(maps.Keys(generated)) {
		if err := m.stage(file, generated[file], true); err != nil {
			return err
		}
	}
	for _, s := range sources {
		target, err := fs.Stat(m.patch, s.Destination)
		if err != nil {
			return fmt.Errorf("%s has no replacement at %s: %w", s.File, s.Destination, err)
		}
		if target.IsDir() {
			return fmt.Errorf("%s replacement %s must be a file", s.File, s.Destination)
		}
		link := (&url.URL{Path: relative(s.File, s.Destination)}).EscapedPath()
		data := fmt.Appendf(nil, "%s\n\nThis material moved to [the Gantry records](<%s>).\n", StubMarker, link)
		if err := m.stage(s.File, data, true); err != nil {
			return err
		}
		if !bytes.Equal(m.old[s.File].data, original[s.File]) {
			return fmt.Errorf("%s changed while the migration was prepared", s.File)
		}
		m.stubs = append(m.stubs, s.File)
	}
	opts, err := lintrun.Options(p, nil, m.patch, false)
	if err != nil {
		return err
	}
	opts.Baseline = nil
	var accepted []diag.Diagnostic
	count := map[string]int{}
	for _, d := range lint.Run(p, nil, opts).Diagnostics {
		if lint.NeverBaselined(d.Rule) {
			return fmt.Errorf("%s: %s: %s", d.File, d.Rule, d.Message)
		}
		accepted = append(accepted, d)
		count[d.Rule]++
	}
	for _, rule := range slices.Sorted(maps.Keys(count)) {
		m.report.Baseline = append(m.report.Baseline, RuleCount{rule, count[rule]})
	}
	return m.stage(baseline.File, baseline.Encode(accepted), false)
}
