// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
)

// PlannedDefect describes a new defect or an existing import in a dry run.
// An empty DefectID means the source is already represented by ExistingID.
// StubRuling names a proposed ruling needed when no ruled citation matches.
// Class remains unset for matched comments until a reviewer classifies them.
type PlannedDefect struct {
	Thread     Thread   `json:"thread"`
	ExistingID string   `json:"existingId,omitempty"`
	DefectID   string   `json:"defectId,omitempty"`
	Rulings    []string `json:"rulings,omitempty"`
	StubRuling string   `json:"stubRuling,omitempty"`
	Class      string   `json:"class,omitempty"`
}

// PlanError reports ambiguous or invalid import inputs without echoing the
// original comment payload.
type PlanError struct{ Reason string }

// Error describes the refused plan and its recovery.
func (e *PlanError) Error() string {
	return e.Reason + ". Check the loaded project records and selected Figma comments before importing"
}

// BuildPlan allocates defects in selection order without editing the project.
// All defect statuses participate in source identity checks; exact canonical
// file/node citations in ruled (including inherited) rulings supply matches.
// Unmatched comments allocate a proposed ruling without reusing an existing
// ruling name, including names reserved by unparsed files.
func BuildPlan(p *project.Project, threads []Thread) ([]PlannedDefect, error) {
	existing := make(map[string]string)
	for _, id := range slices.Sorted(maps.Keys(p.Defects)) {
		source := p.Defects[id].Source
		if source == "" {
			continue
		}
		if _, exists := existing[source]; exists {
			return nil, &PlanError{Reason: "The project contains duplicate defect source identities"}
		}
		existing[source] = id
	}
	matches := ruledDesignIndex(p)
	reserved := make(map[string]bool)
	for id := range p.Rulings {
		reserved[id] = true
	}
	for source := range p.Sources {
		if path.Dir(source) == path.Join(p.Config.Content, "rulings") {
			reserved[strings.TrimSuffix(path.Base(source), ".md")] = true
		}
	}
	next := records.NextDefectNumber(p.DefectNames(), p.Config.DefectID)
	seen := make(map[string]bool)
	plan := make([]PlannedDefect, 0, len(threads))
	for _, thread := range threads {
		if err := validatePlannedThread(thread, seen); err != nil {
			return nil, err
		}
		entry := PlannedDefect{Thread: thread, ExistingID: existing[thread.Source]}
		if entry.ExistingID == "" {
			if next <= 0 {
				return nil, &PlanError{Reason: "The next defect number is outside the supported range"}
			}
			entry.DefectID = records.FormatDefectID(next, p.Config.DefectID)
			if thread.Pin != nil {
				entry.Rulings = slices.Clone(matches[*thread.Pin])
			}
			if len(entry.Rulings) == 0 {
				entry.StubRuling = reserveStub(next, reserved)
				entry.Rulings = []string{entry.StubRuling}
				entry.Class = "unruled"
			}
			next++
		}
		plan = append(plan, entry)
	}
	return plan, nil
}

func validatePlannedThread(thread Thread, seen map[string]bool) error {
	if !commentPattern.MatchString(thread.Root.ID) || thread.Source != "figma-comment:"+thread.Root.ID {
		return &PlanError{Reason: "Invalid selected comment source identity"}
	}
	if seen[thread.Source] {
		return &PlanError{Reason: "The selected comments contain a duplicate source identity"}
	}
	seen[thread.Source] = true
	if strings.TrimSpace(thread.Title) == "" {
		return &PlanError{Reason: "A selected comment is missing its title"}
	}
	if thread.Pin != nil {
		if _, err := refs.ParseFigmaAddress(thread.Pin.Ref()); err != nil {
			return &PlanError{Reason: "A selected comment has an invalid node pin"}
		}
	}
	return nil
}

func ruledDesignIndex(p *project.Project) map[refs.FigmaAddress][]string {
	index := make(map[refs.FigmaAddress][]string)
	for _, id := range slices.Sorted(maps.Keys(p.Rulings)) {
		ruling := p.Rulings[id]
		if ruling.Status != "ruled" {
			continue
		}
		for _, citation := range ruling.Design {
			address, err := refs.ParseFigmaAddress(citation)
			if err == nil && !slices.Contains(index[address], id) {
				index[address] = append(index[address], id)
			}
		}
	}
	return index
}

func reserveStub(number int, reserved map[string]bool) string {
	base := "figma-comment-" + strconv.Itoa(number)
	id := base
	for suffix := 2; reserved[id]; suffix++ {
		id = base + "-" + strconv.Itoa(suffix)
	}
	reserved[id] = true
	return id
}
