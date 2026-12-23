// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/scaffold"
)

// CellUpdate changes named values of one platform cell. Omitted values are
// preserved; a nil app answer removes that override and restores the default.
// A new cell needs a nonblank Default. Unknown platforms/apps and blank answers
// return ErrInvalidRulingChange. Existing configured app answers are not replaced
// by omission. For example, set answer := "Native focus" and use
// CellUpdate{Default: &answer}.
type CellUpdate struct {
	// Default replaces the platform answer; nil preserves it.
	Default *string `json:"default,omitempty"`
	// Apps changes named overrides; nil values remove those overrides.
	Apps map[string]*string `json:"apps,omitempty"`
}

// EditOp is one edit to the project. Op names it and the other fields are
// that op's arguments. Metadata follows the CLI grammar; optional Body/Cells
// changes use the existing ruling Markdown and cell grammar.
//
//	new-ruling: ID, Noun
//	answer:     Ruling, Owner, Body, Cells, Fields, Assertions, Status, By, Date
//	new-defect: Title, Class, Severity, Rulings, Platforms, Apps, Frames, Body
//	edit-defect: Defect, Title, Class, Severity, Rulings, Platforms, Apps, Frames, Body, Status, Why
//	new-pass:   Slug, Title, Date
//	edit-pass:  Pass, Title, Date, Status, Apps, Platforms, Appearances, Rulings, Defects, Body
//	amend:      Ruling, Summary, Replaces, Change, By, Pass, Date, Assertions, Evidence, Body, Cells
//	close:      Defect, Owes
//	new-primer-line:    Platform, ID, Wrong, Right, Defect, Reference, Why
//	rename-primer-line: Platform, ID, NewID
//	generate:
//
// edit-defect writes the whole of what new-defect writes over a defect that
// exists: a field left out is cleared, except Body and Status, which stay.
// Status is "open", "fixed" or, with Why, "wontfix"; only close closes a defect.
//
// edit-pass writes all of a pass that exists the same way: a list left out
// is cleared; Date, Status ("open" or "landed") and Body stay.
//
// answer drafts a proposed ruling's answer; with Status "ruled" it settles
// it, dated Date, and refuses while anything a ruled ruling needs is missing.
// generate, last in a list, writes the generated pages the ops before it
// made stale; it writes nothing while the project has load errors.
// rename-primer-line is `gantry rename-id primer:<platform>:<id> <new-id>`:
// it changes the primer, the defects' owes and citations that name the line,
// and the generated pages, so it may change several files.
// The host always passes Date: core reads no clock.
type EditOp struct {
	Op        string   `json:"op"`
	ID        string   `json:"id,omitempty"`
	Noun      string   `json:"noun,omitempty"`
	Title     string   `json:"title,omitempty"`
	Class     string   `json:"class,omitempty"`
	Severity  string   `json:"severity,omitempty"`
	Rulings   []string `json:"rulings,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	Apps      []string `json:"apps,omitempty"`
	Frames    []string `json:"frames,omitempty"`
	Slug      string   `json:"slug,omitempty"`
	// Appearances and Defects are edit-pass's: what the pass looked at, and what it found.
	Appearances []string `json:"appearances,omitempty"`
	Defects     []string `json:"defects,omitempty"`
	Date        string   `json:"date,omitempty"`
	Ruling      string   `json:"ruling,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Replaces    string   `json:"replaces,omitempty"`
	Change      string   `json:"change,omitempty"`
	By          string   `json:"by,omitempty"`
	Pass        string   `json:"pass,omitempty"`
	Assertions  []string `json:"assertions,omitempty"`
	Evidence    []string `json:"evidence,omitempty"`
	// Body replaces the current Markdown answer when present, including empty.
	Body *string `json:"body,omitempty"`
	// Cells updates only named platform defaults and app overrides.
	Cells  map[string]*CellUpdate `json:"cells,omitempty"`
	Defect string                 `json:"defect,omitempty"`
	Owes   []string               `json:"owes,omitempty"`
	// Platform, Wrong, Right, Reference and Why describe a primer line;
	// NewID is the ID rename-primer-line gives it.
	Platform  string `json:"platform,omitempty"`
	Wrong     string `json:"wrong,omitempty"`
	Right     string `json:"right,omitempty"`
	Reference string `json:"reference,omitempty"`
	Why       string `json:"why,omitempty"`
	NewID     string `json:"newId,omitempty"`
	// Owner and Status are answer's: who owns the ruling, and "ruled" to
	// settle it. edit-defect takes a Status too, "open", "fixed" or "wontfix", and so
	// does edit-pass, "open" or "landed".
	Owner  string `json:"owner,omitempty"`
	Status string `json:"status,omitempty"`
	// Fields is answer's too: the values of the ruling fields
	// rulings.required lists, by name.
	Fields map[string]string `json:"fields,omitempty"`
}

// EditResult is what an edit changed: the full new content of every
// changed or new file, the IDs of the records the ops created in op order,
// and the lint findings in the changed files. The host writes Files.
type EditResult struct {
	Files       map[string]string `json:"files"`
	Created     []string          `json:"created"`
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
}

// Edit applies ops to f in order, each seeing the results of the ones
// before, through the scaffolding `gantry new`, `amend` and `close` use. Any
// op's error fails the whole call, with a zero result, as
// "op <i> (<op>): <message>"; an amend or close of a record that does not
// exist wraps ErrUnknownRecord. Invalid cell targets/answers wrap
// ErrInvalidRulingChange; the answer and amendment are both left untouched.
// An op whose file would not be a
// project-relative path (a content directory outside the project) wraps
// ErrInvalidPath. new-pass and amend need a Date in YYYY-MM-DD form. Edit changes nothing it was given.
func Edit(f Files, ops []EditOp) (EditResult, error) {
	work := maps.Clone(f)
	changed := map[string]string{}
	created := []string{}
	for i, op := range ops {
		files, id, err := applyAll(work, op)
		if err != nil {
			return EditResult{}, fmt.Errorf("op %d (%s): %w", i, op.Op, err)
		}
		for _, file := range slices.Sorted(maps.Keys(files)) {
			if !validName(file) {
				return EditResult{}, fmt.Errorf("op %d (%s): %w: %q", i, op.Op, ErrInvalidPath, file)
			}
			if project.InVendor(file) {
				return EditResult{}, fmt.Errorf("op %d (%s): %w: %s is in the vendored copy of a base, which gantry extends vendor writes", i, op.Op, ErrReadOnly, file)
			}
		}
		for file, data := range files {
			work[file], changed[file] = string(data), string(data)
		}
		if id != "" {
			created = append(created, id)
		}
	}
	res, err := Lint(work, LintOptions{})
	if err != nil {
		return EditResult{}, err
	}
	found := []diag.Diagnostic{}
	for _, d := range res.Diagnostics {
		if _, ok := changed[d.File]; ok {
			found = append(found, d)
		}
	}
	return EditResult{Files: changed, Created: created, Diagnostics: found}, nil
}

// applyAll runs one op on the project in f and returns every file it
// writes with its content, and the ID of the record it created, if any.
// rename-primer-line and generate are the ops that may write several files.
func applyAll(f Files, op EditOp) (files map[string][]byte, id string, err error) {
	if op.Op == "generate" {
		files, err = stalePages(f)
		return files, "", err
	}
	if op.Op != "rename-primer-line" {
		file, data, id, err := apply(f, op)
		if err != nil {
			return nil, "", err
		}
		return map[string][]byte{file: data}, id, nil
	}
	_, p, _, err := load(f)
	if err != nil {
		return nil, "", err
	}
	if p == nil {
		return nil, "", ErrNotLoaded
	}
	rename, err := scaffold.RenamePrimerLine(p, op.Platform, op.ID, op.NewID)
	if err != nil {
		return nil, "", err
	}
	return rename.Changes(), "", nil
}

// stalePages is every generated page of the project in f that is missing or
// stale. A project with load errors has none: its pages cannot be worked
// out, which must not stop the edit that may be what mends it.
func stalePages(f Files) (map[string][]byte, error) {
	res, err := Generate(f)
	if errors.Is(err, ErrNotLoaded) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(res.Write))
	for name, text := range res.Write {
		files[name] = []byte(text)
	}
	return files, nil
}

// cellUpdates is an op's Cells as scaffold takes them.
func cellUpdates(op EditOp) map[string]*scaffold.CellUpdate {
	cells := make(map[string]*scaffold.CellUpdate, len(op.Cells))
	for platform, update := range op.Cells {
		if update != nil {
			cells[platform] = &scaffold.CellUpdate{Default: update.Default, Apps: update.Apps}
		} else {
			cells[platform] = nil
		}
	}
	return cells
}

// apply runs one op on the project in f and returns the file it writes, its
// content, and the ID of the record it created, if any.
func apply(f Files, op EditOp) (file string, data []byte, id string, err error) {
	_, p, _, err := load(f)
	if err != nil {
		return "", nil, "", err
	}
	if p == nil {
		return "", nil, "", ErrNotLoaded
	}
	switch op.Op {
	case "new-ruling":
		file, data, err = scaffold.NewRuling(p, op.ID, op.Noun)
		id = op.ID
	case "new-defect":
		id, file, data, err = scaffold.NewDefect(p, scaffold.DefectOpts{
			Title: op.Title, Class: op.Class, Severity: op.Severity,
			Rulings: op.Rulings, Platforms: op.Platforms, Apps: op.Apps, Frames: op.Frames, Body: op.Body,
		})
	case "edit-defect":
		if _, ok := p.Defects[op.Defect]; !ok {
			return "", nil, "", fmt.Errorf("%w: defect %s", ErrUnknownRecord, op.Defect)
		}
		file, data, err = scaffold.EditDefect(p, op.Defect, scaffold.DefectChange{Status: op.Status, WontfixReason: op.Why, DefectOpts: scaffold.DefectOpts{
			Title: op.Title, Class: op.Class, Severity: op.Severity,
			Rulings: op.Rulings, Platforms: op.Platforms, Apps: op.Apps, Frames: op.Frames, Body: op.Body,
		}})
	case "new-pass":
		if err = checkDate(op.Date); err == nil {
			id, file, data, err = scaffold.NewPass(p, op.Slug, op.Title, op.Date)
		}
	case "edit-pass":
		if _, ok := p.Passes[op.Pass]; !ok {
			return "", nil, "", fmt.Errorf("%w: pass %s", ErrUnknownRecord, op.Pass)
		}
		if op.Date != "" {
			if err = checkDate(op.Date); err != nil {
				return "", nil, "", err
			}
		}
		file, data, err = scaffold.EditPass(p, op.Pass, scaffold.PassChange{
			Title: op.Title, Date: op.Date, Status: op.Status, Apps: op.Apps, Platforms: op.Platforms,
			Appearances: op.Appearances, Rulings: op.Rulings, Defects: op.Defects, Body: op.Body,
		})
	case "answer":
		if _, ok := p.Rulings[op.Ruling]; !ok {
			return "", nil, "", fmt.Errorf("%w: ruling %s", ErrUnknownRecord, op.Ruling)
		}
		if op.Status != "" && op.Status != "ruled" {
			return "", nil, "", fmt.Errorf("status must be ruled, or left out to keep the ruling proposed, not %s", op.Status)
		}
		if op.Status == "ruled" {
			if err = checkDate(op.Date); err != nil {
				return "", nil, "", err
			}
		}
		var assertions []records.Assertion
		if assertions, err = parseAssertions(op.Assertions); err != nil {
			return "", nil, "", err
		}
		file, data, err = scaffold.AnswerRuling(p, op.Ruling, scaffold.Answer{
			Owner: op.Owner, Body: op.Body, Cells: cellUpdates(op), Fields: op.Fields, Assertions: assertions,
			Ruled: op.Status == "ruled", By: op.By, Date: op.Date,
		})
	case "amend":
		r, ok := p.Rulings[op.Ruling]
		if !ok {
			return "", nil, "", fmt.Errorf("%w: ruling %s", ErrUnknownRecord, op.Ruling)
		}
		if err = scaffold.ReadOnly(r); err != nil {
			return "", nil, "", err
		}
		if err = checkDate(op.Date); err != nil {
			return "", nil, "", err
		}
		var a records.Amendment
		if a, err = amendment(op); err == nil {
			file, data, err = scaffold.AmendContent(p, op.Ruling, a, op.Body, cellUpdates(op))
		}
	case "close":
		if _, ok := p.Defects[op.Defect]; !ok {
			return "", nil, "", fmt.Errorf("%w: defect %s", ErrUnknownRecord, op.Defect)
		}
		var owes []records.Owe
		for _, s := range op.Owes {
			o, perr := scaffold.ParseOwe(s)
			if perr != nil {
				return "", nil, "", fmt.Errorf("owes: %w", perr)
			}
			owes = append(owes, o)
		}
		file, data, err = scaffold.Close(p, op.Defect, owes)
	case "new-primer-line":
		file, data, err = scaffold.NewPrimerLine(p, op.Platform, records.PrimerLine{
			ID: op.ID, Wrong: op.Wrong, Right: op.Right, Defect: op.Defect, Reference: op.Reference, Why: op.Why,
		})
	default:
		err = fmt.Errorf("unknown op %q", op.Op)
	}
	return file, data, id, err
}

// checkDate checks the Date a new-pass or amend op carries: the host
// passes it, since core reads no clock, and it must be a calendar day.
func checkDate(date string) error {
	if date == "" {
		return errors.New("date is required")
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return errors.New("date must be YYYY-MM-DD")
	}
	return nil
}

// amendment builds the amendment an amend op describes, checking what
// `gantry amend` checks.
func amendment(op EditOp) (records.Amendment, error) {
	if op.Summary == "" || op.Replaces == "" {
		return records.Amendment{}, errors.New("summary and replaces are required")
	}
	if op.Change != "" && !slices.Contains([]string{"answer", "none", "scope"}, op.Change) {
		return records.Amendment{}, fmt.Errorf("change must be answer, none or scope, not %s", op.Change)
	}
	replaces, err := scaffold.ParseReplaces(op.Replaces)
	if err != nil {
		return records.Amendment{}, err
	}
	a := records.Amendment{
		Date: op.Date, Pass: op.Pass, By: op.By, Summary: op.Summary,
		Change: op.Change, Replaces: replaces, Evidence: op.Evidence,
	}
	if a.Assertions, err = parseAssertions(op.Assertions); err != nil {
		return records.Amendment{}, err
	}
	return a, nil
}

// parseAssertions reads an op's assertions, each <kind>:<platform>:<symbol>.
func parseAssertions(lines []string) ([]records.Assertion, error) {
	var assertions []records.Assertion
	for _, line := range lines {
		assertion, err := scaffold.ParseAssertion(line)
		if err != nil {
			return nil, fmt.Errorf("assertion %q: %w", line, err)
		}
		assertions = append(assertions, assertion)
	}
	return assertions, nil
}
