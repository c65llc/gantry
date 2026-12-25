// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/c65llc/gantry/internal/lint"
	"github.com/c65llc/gantry/internal/osfs"
	"github.com/c65llc/gantry/internal/project"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const commentResponse = `{"comments":[
  {"id":"root-match","file_key":"DesignKey","message":"Review spacing #design-review\nKeep the existing label.","created_at":"2026-12-20T10:00:00Z","user":{"handle":"Reviewer","email":"reviewer@example.test"},"client_meta":{"node_id":"12:34"}},
  {"id":"root-unruled","file_key":"DesignKey","message":"Review empty state #design-review","created_at":"2026-12-20T10:01:00Z","user":{"handle":"Designer","email":"designer@example.test"}},
  {"id":"reply-1","parent_id":"root-match","file_key":"DesignKey","message":"See reviewer@example.test","created_at":"2026-12-20T10:02:00Z","user":{"handle":"Reviewer"}},
  {"id":"root-old","file_key":"DesignKey","message":"Review old #design-review","created_at":"2026-12-18T10:00:00Z","user":{"handle":"Reviewer"}},
  {"id":"root-no-tag","file_key":"DesignKey","message":"Review unrelated #gantry","created_at":"2026-12-20T10:03:00Z","user":{"handle":"Reviewer"}}
]}`

func TestImportFigmaCommentsCommandUsesExistingImportSyntax(t *testing.T) {
	code, out, stderr := run("import", "--help")
	require.Equal(t, ExitOK, code, stderr)
	assert.Contains(t, out, "<plan.json>")
	assert.Contains(t, out, "figma-comments")
	code, out, stderr = run("import", "figma-comments", "--help")
	require.Equal(t, ExitOK, code, stderr)
	assert.Contains(t, out, "--file KEY")
	code, _, stderr = run("import", "figma-comments")
	require.Equal(t, ExitUsage, code, stderr)
	assert.Contains(t, stderr, "--file")
	code, _, stderr = run("import", "figma-comments", "--file", "DesignKey", "--since", "January")
	require.Equal(t, ExitUsage, code, stderr)
	assert.Contains(t, stderr, "YYYY-MM-DD")
}

func TestImportFigmaCommentsUsesConfiguredTagAndCreatesOnlyNewRecords(t *testing.T) {
	fsys, err := osfs.Open(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, fsys.Close()) })
	cfg, err := os.ReadFile("../../examples/minimal/gantry.yaml")
	require.NoError(t, err)
	require.NoError(t, fsys.WriteFile("gantry.yaml", append(cfg, []byte("\nfigma:\n  commentTag: '#design-review'\n")...)))
	ruling, err := os.ReadFile("../../examples/minimal/docs/design/rulings/safe-area.md")
	require.NoError(t, err)
	ruling = []byte(strings.Replace(string(ruling), "\n---\nAnything", "\ndesign: ['@figma:DesignKey/12:34']\n---\nAnything", 1))
	require.NoError(t, fsys.WriteFile("docs/design/rulings/safe-area.md", ruling))

	var replies []string
	client := recordedFigmaClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, fakeFigmaCredential, r.Header.Get("X-Figma-Token"))
		assert.Equal(t, "/v1/files/DesignKey/comments", r.URL.Path)
		if r.Method == http.MethodGet {
			_, _ = fmt.Fprint(w, commentResponse)
			return
		}
		var body struct {
			Message   string
			CommentID string `json:"comment_id"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Contains(t, body.Message, "Gantry")
		assert.NotContains(t, body.Message, fakeFigmaCredential)
		replies = append(replies, body.CommentID)
		_, _ = fmt.Fprint(w, `{"id":"reply-created"}`)
	})
	options := figmaCommentImportOptions{file: "DesignKey", filter: "review", since: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), dryRun: true, reply: true}
	preview, err := importFigmaComments(context.Background(), fsys, client, options)
	require.NoError(t, err)
	require.Len(t, preview.Defects, 2)
	assert.Equal(t, []string{"safe-area"}, preview.Defects[0].Rulings)
	assert.Equal(t, "unruled", preview.Defects[1].Class)
	assert.Empty(t, preview.Written)
	assert.Empty(t, replies)
	for _, file := range preview.Planned {
		_, err := fs.Stat(fsys, file)
		require.ErrorIs(t, err, fs.ErrNotExist)
	}
	options.dryRun = false
	applied, err := importFigmaComments(context.Background(), fsys, client, options)
	require.NoError(t, err)
	assert.Equal(t, preview.Planned, applied.Written)
	assert.Equal(t, []string{"root-match", "root-unruled"}, replies)
	for _, name := range applied.Written {
		data, err := fs.ReadFile(fsys, name)
		require.NoError(t, err)
		assert.NotContains(t, string(data), "@example.test")
		assert.NotContains(t, string(data), fakeFigmaCredential)
	}
	p, findings, err := project.Load(fsys)
	require.NoError(t, err)
	require.Empty(t, findings)
	require.Len(t, p.Defects, 2)
	for _, finding := range lint.Run(p, findings, lint.Options{}).Diagnostics {
		assert.NotContains(t, []string{"defect-ruling-missing", "unruled-without-stub", "frame-unresolved"}, finding.Rule)
	}
	repeated, err := importFigmaComments(context.Background(), fsys, client, options)
	require.NoError(t, err)
	assert.Empty(t, repeated.Planned)
	assert.Empty(t, repeated.Written)
	assert.Len(t, replies, 2)
	for _, entry := range repeated.Defects {
		assert.NotEmpty(t, entry.ExistingID)
	}
}
