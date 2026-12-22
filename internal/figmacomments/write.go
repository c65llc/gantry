// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"fmt"
	"strings"
	"time"

	"github.com/c65llc/gantry/internal/mdlinks"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/refs"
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
	nouns := takenNouns(p)
	for _, entry := range plan {
		if entry.ExistingID != "" {
			continue
		}
		title := inertTitle(entry.Thread.Title, p.Config.DefectID.Prefix)
		if entry.StubRuling != "" {
			name, data, err := scaffold.NewRuling(p, entry.StubRuling, reserveNoun(title, entry.StubRuling, nouns))
			if err != nil {
				return PreparedRecords{}, fmt.Errorf("prepare proposed Figma ruling %s: %w", entry.StubRuling, err)
			}
			add(name, data)
		}
		body := recordBody(entry.Thread)
		name, data, err := scaffold.NewDefectWithID(p, entry.DefectID, scaffold.DefectOpts{
			Title: title, Class: entry.Class, Rulings: entry.Rulings,
			Source: entry.Thread.Source, Body: &body,
		})
		if err != nil {
			return PreparedRecords{}, fmt.Errorf("prepare Figma defect %s: %w", entry.DefectID, err)
		}
		add(name, data)
	}
	return result, nil
}

// inertTitle is a comment's title with each word that cites a record, or that
// is a Figma address, set as code. Lint reads the references in a defect's
// title, and a reviewer's words are a quotation, not this project's citation;
// the body keeps them as written. A Markdown link can span words, and lint
// follows those in titles too, so a title that holds one is code throughout.
func inertTitle(title, defectPrefix string) string {
	if len(mdlinks.Find(title)) != 0 {
		return "`" + strings.ReplaceAll(title, "`", "'") + "`"
	}
	if len(refs.Find([]byte(title), defectPrefix)) == 0 && !refs.IsFigmaURL(title) {
		return title
	}
	// A backtick already there would pair with the ones added here.
	words := strings.Fields(strings.ReplaceAll(title, "`", "'"))
	for i, word := range words {
		if len(refs.Find([]byte(word), defectPrefix)) != 0 || refs.IsFigmaURL(word) {
			words[i] = "`" + word + "`"
		}
	}
	return strings.Join(words, " ")
}

// nounKey is a noun as lint's ruling-duplicate-noun compares it.
func nounKey(noun string) string { return strings.ToLower(strings.TrimSpace(noun)) }

// takenNouns is every ruling's noun, whatever its status and inherited or not.
func takenNouns(p *project.Project) map[string]bool {
	taken := make(map[string]bool, len(p.Rulings))
	for _, ruling := range p.Rulings {
		taken[nounKey(ruling.Noun)] = true
	}
	return taken
}

// reserveNoun is title, or title told apart by its stub's ID when a ruling or
// an earlier stub of the batch has it: one noun may name only one ruling.
func reserveNoun(title, stub string, taken map[string]bool) string {
	title = strings.TrimSpace(title)
	noun := title
	for suffix := 1; taken[nounKey(noun)]; suffix++ {
		noun = fmt.Sprintf("%s (%s)", title, stub)
		if suffix > 1 {
			noun = fmt.Sprintf("%s (%s, %d)", title, stub, suffix)
		}
	}
	taken[nounKey(noun)] = true
	return noun
}

func recordBody(thread Thread) string {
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
	return body.String()
}
