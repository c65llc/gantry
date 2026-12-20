// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"fmt"
	"strings"
	"time"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/scaffold"
)

// RecordFile is the canonical content of a new project-relative record.
type RecordFile struct {
	Name string
	Data []byte
}

// PreparedRecords holds the selected defects and the new files in dependency
// order. A proposed ruling precedes the defect that cites it.
type PreparedRecords struct {
	Defects []PlannedDefect
	Files   []RecordFile
}

// PrepareRecords plans selected, redacted Figma threads and renders canonical
// records without changing the loaded project. Existing sources produce no
// files. A caller must review and commit this complete result against the
// current project before sending any optional provider reply.
func PrepareRecords(p *project.Project, threads []Thread) (PreparedRecords, error) {
	plan, err := BuildPlan(p, threads)
	if err != nil {
		return PreparedRecords{}, err
	}
	result := PreparedRecords{Defects: plan}
	add := func(name string, data []byte) {
		result.Files = append(result.Files, RecordFile{Name: name, Data: data})
	}
	for _, entry := range plan {
		if entry.ExistingID != "" {
			continue
		}
		if entry.StubRuling != "" {
			name, data, err := scaffold.NewRuling(p, entry.StubRuling, entry.Thread.Title)
			if err != nil {
				return PreparedRecords{}, fmt.Errorf("prepare proposed Figma ruling %s: %w", entry.StubRuling, err)
			}
			add(name, data)
		}
		name, data, err := scaffold.NewDefectWithID(p, entry.DefectID, scaffold.DefectOpts{
			Title: entry.Thread.Title, Class: entry.Class, Rulings: entry.Rulings,
			Source: entry.Thread.Source, Body: recordBody(entry.Thread),
		})
		if err != nil {
			return PreparedRecords{}, fmt.Errorf("prepare Figma defect %s: %w", entry.DefectID, err)
		}
		add(name, data)
	}
	return result, nil
}

func recordBody(thread Thread) []byte {
	var body, quote strings.Builder
	if thread.Pin != nil {
		fmt.Fprintf(&body, "Figma node: %s\n\n", thread.Pin.Ref())
	} else {
		fmt.Fprintf(&quote, "Node pin: %s\n\n", thread.PinReason)
	}
	appendComment := func(comment Comment) {
		fmt.Fprintf(&quote, "%s (%s)\n%s\n\n", comment.Author, comment.CreatedAt.UTC().Format(time.RFC3339Nano), comment.Text)
	}
	appendComment(thread.Root)
	for _, reply := range thread.Replies {
		appendComment(reply)
	}
	// A fence longer than any run of backticks in the source keeps author
	// text inert to both Markdown rendering and Gantry's citation scanner.
	text := quote.String()
	width, run := 3, 0
	for _, char := range text {
		if char == '`' {
			run++
			width = max(width, run+1)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", width)
	fmt.Fprintf(&body, "%stext\n%s%s\n", fence, text, fence)
	return []byte(body.String())
}
