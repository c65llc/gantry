// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/query"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
)

// ModelResult is the read view of a project that the web app, the editor
// extension and the MCP server render. Its field names are API. Every list
// and map is non-nil. CitedBy maps "ruling:<id>", "defect:<id>" and
// "pass:<id>" to the records that cite it, each as "<kind>:<id>" (the kind
// may also be primer or frame).
type ModelResult struct {
	Config     ModelConfig         `json:"config"`
	Rulings    []Ruling            `json:"rulings"`
	Defects    []Defect            `json:"defects"`
	Passes     []Pass              `json:"passes"`
	Primers    []Primer            `json:"primers"`
	Frames     []Frame             `json:"frames"`
	CitedBy    map[string][]string `json:"citedBy"`
	LoadErrors int                 `json:"loadErrors"`
	// References maps each reference the records make, as written
	// ("@token:button-bg"), to what it leads to: every one that does not
	// resolve, and every one to a Starboard or Airframe record. One to a
	// sibling that could not be checked is absent.
	References map[string]Reference `json:"references"`
}

// Reference is what a reference leads to. Broken is why it leads nowhere,
// and Nearest the reference with the closest name; both are "" for one that
// resolves. Title is what the sibling calls the record, if anything, and
// Facts what it says of it (a token's value, a screen's status), never nil.
type Reference struct {
	Broken  string `json:"broken"`
	Nearest string `json:"nearest"`
	Title   string `json:"title"`
	Facts   []Fact `json:"facts"`
}

// Fact is one thing a sibling says of its record. Color is Value as CSS
// paints it, for a colour, and "" for anything else.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Color string `json:"color,omitempty"`
}

// ModelConfig is the part of gantry.yaml a UI needs. Platforms are in the
// order gantry.yaml writes them, and Core says whether the project has a
// core platform. Classes are the defect classes in gantry.yaml's order, and
// ClassOwes is what closing a defect of each one must carry.
type ModelConfig struct {
	Content   string   `json:"content"`
	Platforms []string `json:"platforms"`
	// PlatformLabels is what each platform is called, for those gantry.yaml
	// labels other than by their name.
	PlatformLabels       map[string]string    `json:"platformLabels,omitempty"`
	Core                 bool                 `json:"core"`
	Apps                 []string             `json:"apps"`
	Appearances          []string             `json:"appearances"`
	Severities           []string             `json:"severities"`
	Classes              []string             `json:"classes"`
	ClassOwes            map[string]ClassOwes `json:"classOwes"`
	Owners               []string             `json:"owners"`
	RequiredRulingFields []string             `json:"requiredRulingFields"`
	DefectPrefix         string               `json:"defectPrefix"`
	// Gates maps each gate gantry.yaml declares to the IDs of its checks.
	Gates map[string][]string `json:"gates"`
	// TestGlobs maps each platform, and "core" when the project has one, to
	// the globs of its test files, project-relative, as doublestar reads
	// them. A platform with no globs maps to an empty list.
	TestGlobs map[string][]string `json:"testGlobs"`
	// Extends is the pinned base the project follows; absent without one.
	Extends       *Extends `json:"extends,omitempty"`
	PenpotBaseURL string   `json:"penpotBaseUrl,omitempty"`
}

// ClassOwes is what closing a defect of one class must carry, as
// defect-closed-owing checks it: an owe of one of the kinds in AnyOf, or one
// of every kind in AllOf, and, when AssertionKinds is set, an assertion of
// one of those kinds (a gate check counts as a ui-test). The lists are
// never nil.
type ClassOwes struct {
	AnyOf          []string `json:"anyOf"`
	AllOf          []string `json:"allOf"`
	AssertionKinds []string `json:"assertionKinds"`
}

// Assertion is a test that holds a ruling.
type Assertion struct {
	Kind     string `json:"kind"`
	Ref      string `json:"ref"`
	Platform string `json:"platform"`
}

// Cell is a ruling's rule for one platform: the default and any per-app
// override.
type Cell struct {
	Default string            `json:"default"`
	Apps    map[string]string `json:"apps"`
}

// Replaces says what an amendment replaces.
type Replaces struct {
	Ruling  string `json:"ruling"`
	Pass    string `json:"pass"`
	Section string `json:"section"`
	None    bool   `json:"none"`
}

// Amendment is one dated change to a ruling.
type Amendment struct {
	Date       string      `json:"date"`
	Pass       string      `json:"pass"`
	By         string      `json:"by"`
	Summary    string      `json:"summary"`
	Change     string      `json:"change"`
	Replaces   Replaces    `json:"replaces"`
	Assertions []Assertion `json:"assertions"`
	Evidence   []string    `json:"evidence"`
}

// Ruling is a ruled pattern. Fields holds the profile fields beyond the
// fixed ones, with dates as "2006-01-02" text.
type Ruling struct {
	ID           string          `json:"id"`
	Noun         string          `json:"noun"`
	Status       string          `json:"status"`
	SupersededBy string          `json:"supersededBy"`
	Owner        string          `json:"owner"`
	Apps         []string        `json:"apps"`
	Cells        map[string]Cell `json:"cells"`
	Fields       map[string]any  `json:"fields"`
	Assertions   []Assertion     `json:"assertions"`
	Refs         []string        `json:"refs"`
	// Design cites Figma and Penpot nodes and screens with design comps.
	Design []string `json:"design"`
	// Motion is the Airframe transition tokens the ruling holds, by name.
	Motion     []string    `json:"motion"`
	Amendments []Amendment `json:"amendments"`
	Body       string      `json:"body"`
	File       string      `json:"file"`
	// Base is the base project a base ruling was read from (gantry.yaml's
	// extends), "" for the project's own ruling. A base ruling is
	// read-only: its File is under extends/<base>/, and Source is the same
	// file in the vendored copy, .gantry/base/<base>/.
	Base   string `json:"base"`
	Source string `json:"source"`
	// Exempt is set when extends.exempt says the project does not follow
	// this base ruling, on Platforms (every platform when empty); absent
	// otherwise.
	Exempt *Exemption `json:"exempt,omitempty"`
}

// Exemption is an extends.exempt entry: the platforms a base ruling is not
// followed on (every one when the list is empty) and why.
type Exemption struct {
	Platforms []string `json:"platforms"`
	Reason    string   `json:"reason"`
}

// Extends is the base gantry.yaml's extends block pins.
type Extends struct {
	Name   string `json:"name"`
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Path   string `json:"path"`
}

// PrimerRef names a line of a platform's primer.
type PrimerRef struct {
	Platform string `json:"platform"`
	Line     string `json:"line"`
}

// Owe is one thing a defect owes before it closes. Kind says which of the
// other fields is set.
type Owe struct {
	Kind      string     `json:"kind"`
	Assertion *Assertion `json:"assertion,omitempty"`
	Primer    *PrimerRef `json:"primer,omitempty"`
	Gate      string     `json:"gate,omitempty"`
	Amendment string     `json:"amendment,omitempty"`
}

// Defect is a seen defect.
type Defect struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Platforms         []string `json:"platforms"`
	Apps              []string `json:"apps"`
	Rulings           []string `json:"rulings"`
	Severity          string   `json:"severity"`
	Class             string   `json:"class"`
	Status            string   `json:"status"`
	Source            string   `json:"source,omitempty"`
	LegacyDuplicateOf string   `json:"legacyDuplicateOf"`
	WontfixReason     string   `json:"wontfixReason"`
	Frames            []string `json:"frames"`
	Issue             string   `json:"issue"`
	Owes              []Owe    `json:"owes"`
	Body              string   `json:"body"`
	File              string   `json:"file"`
}

// Pass is one design pass.
type Pass struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Date        string   `json:"date"`
	Status      string   `json:"status"`
	Apps        []string `json:"apps"`
	Platforms   []string `json:"platforms"`
	Appearances []string `json:"appearances"`
	Rulings     []string `json:"rulings"`
	Defects     []string `json:"defects"`
	Body        string   `json:"body"`
	File        string   `json:"file"`
}

// PrimerLine is one wrong/right pair of a platform's primer.
type PrimerLine struct {
	ID        string `json:"id"`
	Wrong     string `json:"wrong"`
	Right     string `json:"right"`
	Reference string `json:"reference"`
	Why       string `json:"why"`
	Defect    string `json:"defect"`
}

// Primer is one platform's primer.
type Primer struct {
	Platform string       `json:"platform"`
	Lines    []PrimerLine `json:"lines"`
	Body     string       `json:"body"`
	File     string       `json:"file"`
}

// Frame is one entry of the evidence manifest.
type Frame struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
	MIME   string `json:"mime"`
	// Kind is frame (a screenshot), clip (a recording of a transition) or
	// trace (measured animation timings).
	Kind       string `json:"kind"`
	Platform   string `json:"platform"`
	Device     string `json:"device"`
	Appearance string `json:"appearance"`
	App        string `json:"app"`
	Pass       string `json:"pass"`
	Commit     string `json:"commit"`
	Note       string `json:"note"`
	Bytes      int64  `json:"bytes"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Dirty      bool   `json:"dirty"`
	// State is where the frame's blob stands: pulled (the real file),
	// pointer (a Git LFS pointer, not yet pulled) or missing (no file).
	State string `json:"state"`
	// Source defaults to capture; design renders carry provider-specific identity.
	Source string           `json:"source,omitempty"`
	Figma  *FigmaProvenance `json:"figma,omitempty"`
}

// FigmaProvenance describes the rendered design node and its exact file version.
type FigmaProvenance struct {
	File    string  `json:"file"`
	Node    string  `json:"node"`
	Version string  `json:"version"`
	Scale   float64 `json:"scale,omitempty"`
}

// Model returns f as a ModelResult, as far as it loaded: a record that does not parse is
// absent, and LoadErrors counts the load findings of error severity so a
// UI can say "fix lint first". A gantry.yaml that does not parse gives an
// empty model with LoadErrors set. Only ErrInvalidPath and ErrNoProject
// are errors.
func Model(f Files) (ModelResult, error) {
	fsys, p, ds, err := load(f)
	if err != nil {
		return ModelResult{}, err
	}
	return projectModel(fsys, p, ds), nil
}

// ModelLoaded projects an already loaded project p, its original load findings
// ds and captured evidence heads. This Go-only entry point lets in-module
// adapters preserve loader context that a files-only reload cannot represent.
// It does not read or retain p.FS or any provider. heads is a map of blob paths
// to their captured prefix bytes; absent heads are missing evidence. The result
// contains copied serializable records and the error-finding count. A nil p
// gives an empty model. Outer consumers normally use Model(Files).
//
// An in-module host can call ModelLoaded(p, findings, Files{blob: string(head)})
// after loading p and capturing its evidence heads through the same read view.
func ModelLoaded(p *project.Project, ds []diag.Diagnostic, heads Files) ModelResult {
	fsys := project.MemFS{}
	for name, data := range heads {
		fsys[name] = []byte(data)
	}
	return projectModel(fsys, p, ds)
}

func projectModel(fsys project.MemFS, p *project.Project, ds []diag.Diagnostic) ModelResult {
	m := ModelResult{
		Config:  ModelConfig{},
		Rulings: []Ruling{}, Defects: []Defect{}, Passes: []Pass{}, Primers: []Primer{}, Frames: []Frame{},
		CitedBy: map[string][]string{}, References: map[string]Reference{},
	}
	m.Config = modelConfig(nil)
	for _, d := range ds {
		if d.Severity == diag.Error {
			m.LoadErrors++
		}
	}
	if p == nil {
		return m
	}
	m.Config = modelConfig(p.Config)
	for _, r := range p.Rulings {
		m.Rulings = append(m.Rulings, rulingOf(r, p.Config.PenpotBaseURL))
		if x, ok := p.Extends.Exempted(r); ok {
			m.Rulings[len(m.Rulings)-1].Exempt = &Exemption{Platforms: nonNil(x.Platforms), Reason: x.Reason}
		}
	}
	for text, r := range lint.References(p) {
		facts := []Fact{}
		for _, f := range r.Facts {
			facts = append(facts, Fact(f))
		}
		m.References[text] = Reference{Broken: r.Broken, Nearest: r.Nearest, Title: r.Title, Facts: facts}
	}
	slices.SortFunc(m.Rulings, func(a, b Ruling) int {
		return cmp.Or(cmp.Compare(a.Noun, b.Noun), cmp.Compare(a.ID, b.ID))
	})
	for _, d := range p.Defects {
		m.Defects = append(m.Defects, defectOf(d))
	}
	slices.SortFunc(m.Defects, func(a, b Defect) int {
		return records.CompareDefectIDs(a.ID, b.ID, p.Config.DefectID)
	})
	for _, ps := range p.Passes {
		m.Passes = append(m.Passes, passOf(ps))
	}
	slices.SortFunc(m.Passes, func(a, b Pass) int { return cmp.Compare(a.ID, b.ID) })
	for _, pr := range p.Primers {
		m.Primers = append(m.Primers, primerOf(pr))
	}
	slices.SortFunc(m.Primers, func(a, b Primer) int { return cmp.Compare(a.Platform, b.Platform) })
	for _, fr := range p.Manifest.Frames {
		m.Frames = append(m.Frames, frameOf(fsys, p.Config.Content, fr))
	}
	exists := func(ref string) bool {
		kind, id, _ := strings.Cut(ref, ":")
		switch kind {
		case query.Ruling:
			return p.Rulings[id] != nil
		case query.Defect:
			return p.Defects[id] != nil
		case query.Pass:
			return p.Passes[id] != nil
		}
		return false
	}
	for ref, citers := range query.CitedByIndex(p) {
		if !exists(ref) {
			continue // a dangling ref is ref-unresolved's finding, not the model's
		}
		for _, c := range citers {
			m.CitedBy[ref] = append(m.CitedBy[ref], c.Kind+":"+c.ID)
		}
	}
	return m
}

// frameOf is fr with the state of its blob in fsys, as lint reads it: no
// more than its first evidence.HeadSize bytes. MemFS reads never fail.
func frameOf(fsys project.MemFS, content string, fr records.Frame) Frame {
	st, _, _ := evidence.Inspect(fsys, evidence.BlobPath(content, fr))
	frame := Frame{
		ID: fr.ID, SHA256: fr.SHA256, MIME: fr.MIME, Kind: evidence.KindOf(fr), Platform: fr.Platform, Device: fr.Device,
		Appearance: fr.Appearance, App: fr.App, Pass: fr.Pass, Commit: fr.Commit, Note: fr.Note,
		Bytes: fr.Bytes, Width: fr.Width, Height: fr.Height, Dirty: fr.Dirty, State: string(st), Source: fr.Source,
	}
	if fr.Figma != nil {
		provenance := FigmaProvenance(*fr.Figma)
		frame.Figma = &provenance
	}
	return frame
}

func modelConfig(c *config.Config) ModelConfig {
	if c == nil {
		c = &config.Config{}
	}
	owes := make(map[string]ClassOwes, len(c.Classes))
	for name, o := range c.Classes {
		owes[name] = ClassOwes{AnyOf: nonNil(o.AnyOf), AllOf: nonNil(o.AllOf), AssertionKinds: nonNil(o.AssertionKinds)}
	}
	globs := make(map[string][]string, len(c.Platforms)+1)
	for name, p := range c.Platforms {
		globs[name] = nonNil(p.Tests)
	}
	labels := map[string]string{}
	for name, p := range c.Platforms {
		if p.Label != "" && p.Label != name {
			labels[name] = p.Label
		}
	}
	if c.Core != nil {
		globs["core"] = nonNil(c.Core.Tests)
	}
	gates := make(map[string][]string, len(c.Gates))
	for name, gate := range c.Gates {
		gates[name] = nonNil(gate.Checks)
	}
	return ModelConfig{
		Content:              c.Content,
		Platforms:            nonNil(c.PlatformOrder),
		PlatformLabels:       labels,
		Core:                 c.Core != nil,
		Apps:                 nonNil(c.Apps),
		Appearances:          nonNil(c.Appearances),
		Severities:           nonNil(c.Severities),
		Classes:              nonNil(c.ClassOrder),
		ClassOwes:            owes,
		Owners:               nonNil(c.Owners),
		RequiredRulingFields: nonNil(c.RequiredRulingFields),
		DefectPrefix:         c.DefectID.Prefix,
		Gates:                gates,
		TestGlobs:            globs,
		Extends:              extendsOf(c.Extends),
		PenpotBaseURL:        c.PenpotBaseURL,
	}
}

func extendsOf(e *config.Extends) *Extends {
	if e == nil {
		return nil
	}
	return &Extends{Name: e.Name, Repo: e.Repo, Commit: e.Commit, Path: e.Path}
}

// nonNil is s, or an empty list for nil, so that it marshals to [].
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return slices.Clone(s)
}

func assertionsOf(as []records.Assertion) []Assertion {
	out := make([]Assertion, len(as))
	for i, a := range as {
		out[i] = Assertion(a)
	}
	return out
}

// canonicalCitations exposes valid design URLs as the same identity as typed
// references while leaving other citations and malformed input visible.
func canonicalCitations(citations []string, penpotBase string) []string {
	out := nonNil(citations)
	for i, citation := range out {
		if address, err := refs.ParseDesignAddress(citation, penpotBase); err == nil {
			out[i] = address.Citation
		}
	}
	return out
}

func rulingOf(r *records.Ruling, penpotBase string) Ruling {
	out := Ruling{
		ID: r.ID, Noun: r.Noun, Status: r.Status, SupersededBy: r.SupersededBy, Owner: r.Owner,
		Apps: nonNil(r.Apps), Cells: map[string]Cell{}, Fields: map[string]any{},
		Assertions: assertionsOf(r.Assertions), Refs: canonicalCitations(r.Refs, penpotBase), Design: canonicalCitations(r.Design, penpotBase), Motion: nonNil(r.Motion), Amendments: []Amendment{},
		Body: string(r.Body), File: r.File, Base: r.Base, Source: project.SourceFile(r),
	}
	for pl, c := range r.Cells {
		apps := map[string]string{}
		maps.Copy(apps, c.Apps)
		out.Cells[pl] = Cell{Default: c.Default, Apps: apps}
	}
	for k, v := range r.Fields {
		out.Fields[k] = plain(v)
	}
	for _, a := range r.Amendments {
		out.Amendments = append(out.Amendments, Amendment{
			Date: a.Date, Pass: a.Pass, By: a.By, Summary: a.Summary, Change: a.Change,
			Replaces:   Replaces(a.Replaces),
			Assertions: assertionsOf(a.Assertions), Evidence: nonNil(a.Evidence),
		})
	}
	return out
}

// plain is v with every date as its YAML text, so that it marshals to the
// same JSON on every run.
func plain(v any) any {
	switch v := v.(type) {
	case time.Time:
		return v.Format(time.DateOnly)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = plain(e)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[fmt.Sprint(k)] = plain(e)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = plain(e)
		}
		return out
	}
	return v
}

func defectOf(d *records.Defect) Defect {
	out := Defect{
		ID: d.ID, Title: d.Title, Platforms: nonNil(d.Platforms), Apps: nonNil(d.Apps), Rulings: nonNil(d.Rulings),
		Severity: d.Severity, Class: d.Class, Status: d.Status, Source: d.Source, LegacyDuplicateOf: d.LegacyDuplicateOf,
		WontfixReason: d.WontfixReason, Frames: nonNil(d.Frames), Issue: d.Issue, Owes: []Owe{},
		Body: string(d.Body), File: d.File,
	}
	for _, o := range d.Owes {
		owe := Owe{Kind: o.Kind, Gate: o.Gate, Amendment: o.Amendment}
		if o.Assertion != nil {
			a := Assertion(*o.Assertion)
			owe.Assertion = &a
		}
		if o.Primer != nil {
			pr := PrimerRef(*o.Primer)
			owe.Primer = &pr
		}
		out.Owes = append(out.Owes, owe)
	}
	return out
}

func passOf(p *records.Pass) Pass {
	return Pass{
		ID: p.ID, Title: p.Title, Date: p.Date, Status: p.Status,
		Apps: nonNil(p.Apps), Platforms: nonNil(p.Platforms), Appearances: nonNil(p.Appearances),
		Rulings: nonNil(p.Rulings), Defects: nonNil(p.Defects), Body: string(p.Body), File: p.File,
	}
}

func primerOf(p *records.Primer) Primer {
	out := Primer{Platform: p.Platform, Lines: []PrimerLine{}, Body: string(p.Body), File: p.File}
	for _, l := range p.Lines {
		out.Lines = append(out.Lines, PrimerLine(l))
	}
	return out
}

// Query lists the records expr selects as their front-matter objects,
// sorted by ID, exactly as `gantry query --json` does. The expression is a
// kind (rulings, defects, passes or frames) and any field=value terms. A
// bad expression is an error. It returns ErrNotLoaded when gantry.yaml does
// not parse.
func Query(f Files, expr string) ([]any, error) {
	_, p, _, err := load(f)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNotLoaded
	}
	got, err := query.Run(p, expr)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	return got, nil
}

// RuleInfo describes a lint rule, as `gantry rules --json` does.
type RuleInfo struct {
	ID      string `json:"id"`
	Rung    string `json:"rung"`
	Kind    string `json:"kind"`
	Default string `json:"default"`
	Summary string `json:"summary"`
	Docs    string `json:"docs"`
	// CLI is true for a finding the CLI reports itself while reading --base
	// (base-empty, base-unavailable): no lint rule runs for it.
	CLI bool `json:"cli,omitempty"`
}

// Rules lists every lint rule by rung, then ID, as `gantry rules` does,
// with the findings the CLI reports while reading --base (base-empty,
// base-unavailable) among them, so every finding a user can meet is listed.
func Rules() []RuleInfo {
	rules := lint.Listed()
	out := make([]RuleInfo, len(rules))
	for i, r := range rules {
		out[i] = RuleInfo{
			ID: r.ID, Rung: string(r.Rung), Kind: r.Kind(), Default: string(r.Default),
			Summary: r.Summary, Docs: diag.DocsURL(r.ID), CLI: r.CLI,
		}
	}
	return out
}
