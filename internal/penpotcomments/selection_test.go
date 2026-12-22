// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package penpotcomments

import (
	"embed"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

//go:embed testdata/*.json
var commentFixtures embed.FS

func fixtureBody(t *testing.T, name string) []map[string]any {
	t.Helper()
	data, err := commentFixtures.ReadFile("testdata/" + name + ".json")
	require.NoError(t, err)
	var fixture struct {
		Response struct {
			Body []map[string]any `json:"body"`
		} `json:"response"`
	}
	require.NoError(t, json.Unmarshal(data, &fixture))
	return fixture.Response.Body
}

func encoded(t *testing.T, records []map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(records)
	require.NoError(t, err)
	return data
}

func unresolvedFixture(t *testing.T) (string, []map[string]any, []map[string]any) {
	t.Helper()
	threads, comments := fixtureBody(t, "get-comment-threads-resolved"), fixtureBody(t, "get-comments")
	threads[0]["isResolved"] = false
	threads[0]["content"] = "Spacing #GANTRY\nContact fixture@example.invalid"
	comments[0]["content"] = threads[0]["content"]
	comments[1]["ownerFullname"] = "Second Reviewer second@example.invalid"
	comments[1]["ownerEmail"] = "second@example.invalid"
	comments[1]["content"] = "Please review with second@example.invalid"
	return threads[0]["fileId"].(string), threads, comments
}

func TestPenpotThreadSelectionUsesRecordedUnresolvedTaggedRootAndRedactsReplies(t *testing.T) {
	file, records, comments := unresolvedFixture(t)
	resolved := fixtureBody(t, "get-comment-threads-resolved")[0]
	resolved["id"] = "b7f7e9f1-26a0-81fd-8009-16827d49ff61"
	resolved["content"] = "Resolved #gantry"
	untagged := fixtureBody(t, "get-comment-threads-resolved")[0]
	untagged["id"] = "b7f7e9f1-26a0-81fd-8009-16827d49ff62"
	untagged["isResolved"] = false
	untagged["content"] = "Review #gantryish"
	records = append(records, resolved, untagged)
	selected, err := SelectThreads(file, encoded(t, records), "")
	require.NoError(t, err)
	require.Len(t, selected, 1)
	header := selected[0]
	require.Equal(t, "penpot-comment:b7f7e9f1-26a0-81fd-8009-16827d49ff60", header.Source)
	require.Equal(t, "@penpot:b7f7e9f1-26a0-81fd-8009-167f747632c0/144f57a0-9a8a-803c-8009-168156d4ed3e#b7f7e9f1-26a0-81fd-8009-167f747632c1", header.Citation)
	// RPC ordering is not assumed. The earliest comment is the root.
	thread, err := ReadReplies(header, encoded(t, []map[string]any{comments[1], comments[0]}))
	require.NoError(t, err)
	require.Equal(t, header.Source, thread.Source)
	require.Equal(t, "Spacing #GANTRY", thread.Title)
	require.Equal(t, "Starboard compatibility fixture", thread.Root.Author)
	require.Contains(t, thread.Root.Text, "[email removed]")
	require.Len(t, thread.Replies, 1)
	require.Equal(t, "Second Reviewer", thread.Replies[0].Author)
	require.Contains(t, thread.Replies[0].Text, "[email removed]")
	data, err := json.Marshal(thread)
	require.NoError(t, err)
	require.NotContains(t, string(data), "@example.invalid")
	require.NotContains(t, string(data), "ownerId")
	filtered, err := SelectThreads(file, encoded(t, records), "#review")
	require.NoError(t, err)
	require.Empty(t, filtered)
}

func TestPenpotSelectionRefusesInvalidAndCrossFileInventories(t *testing.T) {
	file, _, _ := unresolvedFixture(t)
	for _, test := range []struct {
		field string
		value any
	}{
		{"fileId", "00000000-0000-0000-0000-000000000001"}, {"id", "bad"}, {"pageId", "bad"}, {"frameId", "bad"},
		{"countComments", 0}, {"countComments", 10001}, {"createdAt", "yesterday"}, {"content", strings.Repeat("x", 64<<10+1)}, {"isResolved", nil},
	} {
		t.Run(test.field, func(t *testing.T) {
			_, records, _ := unresolvedFixture(t)
			records[0][test.field] = test.value
			result, err := SelectThreads(file, encoded(t, records), "")
			require.Error(t, err)
			require.Empty(t, result)
		})
	}
	_, records, _ := unresolvedFixture(t)
	for _, raw := range [][]byte{[]byte(`{}`), []byte(`null`), []byte(`[null]`), []byte(`[{}] trailing`), []byte(`[`), encoded(t, append(records, records[0])), []byte(strings.Repeat(" ", 16<<20+1))} {
		_, err := SelectThreads(file, raw, "")
		require.Error(t, err)
	}
	_, err := SelectThreads("file", encoded(t, records), "")
	require.Error(t, err)
	_, err = SelectThreads(file, encoded(t, records), "#bad tag")
	require.Error(t, err)
}

func TestPenpotRepliesRefuseChangedOrIncompleteThread(t *testing.T) {
	file, records, comments := unresolvedFixture(t)
	selected, err := SelectThreads(file, encoded(t, records), "")
	require.NoError(t, err)
	header := selected[0]
	for _, test := range []struct {
		field string
		value any
	}{
		{"threadId", "00000000-0000-0000-0000-000000000001"}, {"fileId", "00000000-0000-0000-0000-000000000001"}, {"id", "bad"}, {"createdAt", "bad"}, {"content", "Root changed"}, {"ownerFullname", strings.Repeat("x", 1025)},
	} {
		_, _, changed := unresolvedFixture(t)
		changed[0][test.field] = test.value
		_, err := ReadReplies(header, encoded(t, changed))
		require.Error(t, err, test.field)
	}
	_, err = ReadReplies(header, encoded(t, comments[:1]))
	require.Error(t, err)
	_, err = ReadReplies(header, encoded(t, []map[string]any{comments[0], comments[0]}))
	require.Error(t, err)
	_, err = ReadReplies(header, []byte(`{}`))
	require.Error(t, err)
}

func TestPenpotRepliesRedactAuthorsOfOtherThreads(t *testing.T) {
	file, records, comments := unresolvedFixture(t)
	other := fixtureBody(t, "get-comment-threads-resolved")[0]
	other["id"] = "b7f7e9f1-26a0-81fd-8009-16827d49ff61"
	other["ownerEmail"] = "peer@example.invalid"
	const text = "Contact peer@example.invalid, not other@example.invalid #gantry"
	records[0]["content"], comments[0]["content"] = text, text
	comments[1]["content"] = "Asked peer@example.invalid"
	selected, err := SelectThreads(file, encoded(t, append(records, other)), "")
	require.NoError(t, err)
	require.Len(t, selected, 1)
	thread, err := ReadReplies(selected[0], encoded(t, comments))
	require.NoError(t, err)
	require.Equal(t, "Contact [email removed], not other@example.invalid #gantry", thread.Root.Text)
	require.Equal(t, thread.Root.Text, thread.Title)
	require.Equal(t, "Asked [email removed]", thread.Replies[0].Text)
	require.Nil(t, thread.redactor, "a selected thread keeps no profile")
}

func TestPenpotThreadWithoutBoardReportsPinReason(t *testing.T) {
	file, records, comments := unresolvedFixture(t)
	records[0]["frameId"] = "00000000-0000-0000-0000-000000000000"
	selected, err := SelectThreads(file, encoded(t, records), "")
	require.NoError(t, err)
	require.Len(t, selected, 1)
	thread, err := ReadReplies(selected[0], encoded(t, comments))
	require.NoError(t, err)
	require.Empty(t, thread.Citation)
	require.NotEmpty(t, thread.PinReason)
}

func TestPenpotSelectionOrdersMultipleThreadsAndPreservesDecoderErrors(t *testing.T) {
	file, records, _ := unresolvedFixture(t)
	base := records[0]
	for _, item := range []struct{ id, date string }{
		{"00000000-0000-0000-0000-000000000002", "2026-12-12T01:17:04Z"},
		{"00000000-0000-0000-0000-000000000001", "2026-12-12T01:17:04Z"},
	} {
		thread := make(map[string]any, len(base))
		for key, value := range base {
			thread[key] = value
		}
		thread["id"], thread["createdAt"] = item.id, item.date
		records = append(records, thread)
	}
	selected, err := SelectThreads(file, encoded(t, records), "")
	require.NoError(t, err)
	require.Len(t, selected, 3)
	require.Equal(t, "00000000-0000-0000-0000-000000000001", selected[0].ID)
	require.Equal(t, "00000000-0000-0000-0000-000000000002", selected[1].ID)
	_, err = SelectThreads(file, []byte("["+strings.Repeat("null,", maxRecords)+"null]"), "")
	require.ErrorContains(t, err, "10,000 records")
	_, err = SelectThreads(file, []byte("[{}"), "")
	require.ErrorContains(t, err, "Refresh the Penpot thread or file")
	var syntax *json.SyntaxError
	require.ErrorAs(t, err, &syntax)
	_, err = SelectThreads(file, []byte("[!"), "")
	require.True(t, errors.As(err, &syntax))
}
