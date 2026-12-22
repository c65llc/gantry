// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
	"github.com/c65llc/gantry/internal/refs"
	"github.com/stretchr/testify/require"
)

func recordProject(t *testing.T) project.MemFS {
	t.Helper()
	config, err := os.ReadFile("../../examples/minimal/gantry.yaml")
	require.NoError(t, err)
	ruling, err := os.ReadFile("../../examples/minimal/docs/design/rulings/safe-area.md")
	require.NoError(t, err)
	withDesign := strings.Replace(string(ruling), "\n---\nAnything", "\ndesign: ['@figma:DesignKey/12:34']\n---\nAnything", 1)
	return project.MemFS{
		"gantry.yaml":                      config,
		"docs/design/rulings/safe-area.md": []byte(withDesign),
		"docs/design/defects/D-0004.md":    []byte("---\nid: D-0004\ntitle: Previous import\nrulings: [safe-area]\nstatus: open\nsource: figma-comment:root-3\n---\n"),
	}
}

func TestPrepareRecordsWritesCanonicalDefectsAndUnruledStubsWithoutChangingProject(t *testing.T) {
	files := recordProject(t)
	p, findings, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, findings)
	threads, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{})
	require.NoError(t, err)
	// A malicious-looking quotation must display literally and must not turn
	// into a Gantry citation, HTML, or a premature Markdown fence close.
	threads[1].Replies[0].Text += "\n```\n@ruling:unknown D-0099 <script>ignored</script>\n`````"
	result, err := PrepareRecords(p, threads)
	require.NoError(t, err)
	require.Equal(t, "D-0004", result.Defects[0].ExistingID)
	require.Len(t, files, 3)
	require.Len(t, p.Sources, 3)
	require.Len(t, result.Files, 5)
	require.Equal(t, "docs/design/defects/D-0005.md", result.Files[0].Name)
	require.Equal(t, "docs/design/rulings/figma-comment-6.md", result.Files[1].Name)
	require.Equal(t, "docs/design/defects/D-0006.md", result.Files[2].Name)
	for _, record := range result.Files {
		require.NotContains(t, string(record.Data), "@example.test")
		require.NotContains(t, string(record.Data), "example.test/profile")
		require.NoError(t, files.WriteFile(record.Name, record.Data))
	}
	loaded, diagnostics, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	matched := loaded.Defects["D-0005"]
	require.Equal(t, "figma-comment:root-1", matched.Source)
	require.Equal(t, []string{"safe-area"}, matched.Rulings)
	require.Empty(t, matched.Class)
	require.Equal(t, "open", matched.Status)
	require.Contains(t, string(matched.Body), "Reviewer One")
	require.Contains(t, string(matched.Body), "Reviewer Three")
	require.Contains(t, string(matched.Body), "Reviewer Two")
	require.Contains(t, string(matched.Body), "First reply")
	require.Contains(t, string(matched.Body), "Second reply")
	require.Less(t, strings.Index(string(matched.Body), "First reply"), strings.Index(string(matched.Body), "Second reply"))
	require.Contains(t, string(matched.Body), "<script>ignored</script>")
	require.Equal(t, []refs.Ref{{Kind: "figma", ID: "DesignKey/12:34", Offset: strings.Index(string(matched.Body), "@figma:")}}, refs.Find(matched.Body, "D-"))
	unmatched := loaded.Defects["D-0006"]
	require.Equal(t, "unruled", unmatched.Class)
	require.Equal(t, []string{"figma-comment-6"}, unmatched.Rulings)
	require.Equal(t, "proposed", loaded.Rulings["figma-comment-6"].Status)
	require.Contains(t, string(unmatched.Body), "Node pin")
	checked := lint.Run(loaded, diagnostics, lint.Options{})
	require.Zero(t, checked.Errors, "%+v", checked.Diagnostics)
	for _, finding := range checked.Diagnostics {
		require.NotContains(t, []string{"defect-ruling-missing", "unruled-without-stub", "frame-unresolved", "ref-unresolved"}, finding.Rule)
	}
	replayed, err := PrepareRecords(loaded, threads)
	require.NoError(t, err)
	require.Empty(t, replayed.Files)
	for _, entry := range replayed.Defects {
		require.NotEmpty(t, entry.ExistingID)
	}
}

func TestPrepareRecordsRejectsInvalidSelectionWithoutPartialChanges(t *testing.T) {
	files := recordProject(t)
	p, findings, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, findings)
	valid := Thread{Source: "figma-comment:new", Title: "Review", Root: Comment{ID: "new"}}
	for _, threads := range [][]Thread{{valid, valid}, {valid, {Source: "bad", Title: "Bad"}}} {
		result, err := PrepareRecords(p, threads)
		require.Error(t, err)
		require.Empty(t, result.Files)
		require.Len(t, files, 3)
	}
}

func TestPrepareRecordsKeepsTitlesInertAndStubNounsUnique(t *testing.T) {
	files := recordProject(t)
	p, findings, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, findings)
	taken := p.Rulings["safe-area"].Noun
	p.Rulings["other"] = &records.Ruling{ID: "other", Noun: "same title (figma-comment-7)"}
	var threads []Thread
	for i, title := range []string{
		"#gantry Fix D-0099, `then` @ruling:unknown", "Same title", "same title ", taken,
		"https://www.figma.com/design/DesignKey/Name", "@figma:broken",
		"#gantry Compare [the `old` example](example.png) with D-0099",
	} {
		id := fmt.Sprintf("title-%d", i)
		threads = append(threads, Thread{Source: "figma-comment:" + id, Title: title, Root: Comment{ID: id, Text: title}})
	}
	result, err := PrepareRecords(p, threads)
	require.NoError(t, err)
	for _, record := range result.Files {
		require.NoError(t, files.WriteFile(record.Name, record.Data))
	}
	loaded, diagnostics, err := project.Load(files)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	first := loaded.Defects["D-0005"]
	require.Equal(t, "#gantry Fix `D-0099,` 'then' `@ruling:unknown`", first.Title)
	require.Contains(t, string(first.Body), "#gantry Fix D-0099, `then` @ruling:unknown", "the body keeps the reviewer's words")
	require.Equal(t, "Same title", loaded.Rulings["figma-comment-6"].Noun)
	require.Equal(t, "same title (figma-comment-7, 2)", loaded.Rulings["figma-comment-7"].Noun)
	require.Equal(t, taken+" (figma-comment-8)", loaded.Rulings["figma-comment-8"].Noun)
	linked := loaded.Defects["D-0011"]
	require.Equal(t, "`#gantry Compare [the 'old' example](example.png) with D-0099`", linked.Title)
	require.Contains(t, string(linked.Body), "Compare [the `old` example](example.png)", "the body keeps the reviewer's words")
	checked := lint.Run(loaded, diagnostics, lint.Options{})
	require.Zero(t, checked.Errors, "%+v", checked.Diagnostics)
	for _, finding := range checked.Diagnostics {
		require.NotContains(t, []string{"ref-unresolved", "ruling-duplicate-noun", "figma-file-unknown", "link-unresolved"}, finding.Rule, "%+v", finding)
	}
}
