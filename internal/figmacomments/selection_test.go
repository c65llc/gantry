// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmacomments

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const recordedComments = `{"comments":[
 {"id":"reply-2","file_key":"DesignKey","parent_id":"root-1","message":"Second reply","created_at":"2026-12-19T12:02:00Z","user":{"handle":"Reviewer Two","email":"two@example.test","img_url":"https://example.test/profile"}},
 {"id":"without-tag","file_key":"DesignKey","message":"Ordinary discussion","created_at":"2026-12-19T12:00:00Z","user":{"handle":"Reviewer"}},
 {"id":"root-1","file_key":"DesignKey","parent_id":"","message":"Spacing needs review #GANTRY\nSee the card. Email first@example.test.","created_at":"2026-12-19T12:00:00Z","resolved_at":null,"client_meta":{"node_id":"12:34","node_offset":{"x":2,"y":3}},"user":{"handle":"  Reviewer One  ","email":"first@example.test","img_url":"https://example.test/profile"}},
 {"id":"root-2","file_key":"DesignKey","message":"#gantry resolved","created_at":"2026-12-19T12:00:00Z","resolved_at":"2026-12-19T12:04:00Z","user":{"handle":"Reviewer"}},
 {"id":"root-3","file_key":"DesignKey","message":"#gantry old note","created_at":"2026-12-18T12:00:00Z","user":{"handle":"old@example.test"}},
 {"id":"reply-1","file_key":"DesignKey","parent_id":"root-1","message":"First reply mentions two@example.test","created_at":"2026-12-19T12:01:00Z","user":{"handle":"Reviewer Three"}},
 {"id":"prefix","file_key":"DesignKey","message":"#gantryish is another tag","created_at":"2026-12-19T12:00:00Z","user":{"handle":"Reviewer"}},
 {"id":"unanchored","file_key":"DesignKey","message":"Review unrelated location (#gantry)","created_at":"2026-12-19T12:00:00Z","client_meta":{"x":10,"y":12},"user":{"handle":"Reviewer"}},
 {"id":"pinned-invalid","file_key":"DesignKey","message":"#gantry review unusual pin","created_at":"2026-12-19T12:03:00Z","client_meta":{"node_id":"unexpected"},"user":{"handle":"Reviewer"}},
 {"id":"reply-tagged","file_key":"DesignKey","parent_id":"without-tag","message":"#gantry reply only","created_at":"2026-12-19T12:03:00Z","user":{"handle":"Reviewer"}}
]}`

func TestSelectThreadsShouldFilterRootsAndRetainChronologicalReplies(t *testing.T) {
	since := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	result, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{Since: since, Filter: "REVIEW"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 3 {
		t.Fatalf("selected %d threads: %+v", len(result), result)
	}
	if result[0].Source != "figma-comment:root-1" || result[0].Title != "Spacing needs review #GANTRY" || result[0].Root.Author != "Reviewer One" || result[0].Pin == nil || result[0].Pin.Ref() != "@figma:DesignKey/12:34" {
		t.Fatalf("root: %+v", result[0])
	}
	if len(result[0].Replies) != 2 || result[0].Replies[0].ID != "reply-1" || result[0].Replies[1].ID != "reply-2" {
		t.Fatalf("replies: %+v", result[0].Replies)
	}
	for _, thread := range result[1:] {
		if thread.Pin != nil || thread.PinReason == "" {
			t.Errorf("expected explicit missing pin reason: %+v", thread)
		}
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"first@example.test", "two@example.test", "https://example.test/profile"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("author metadata entered the selection: %s", secret)
		}
	}
	all, err := SelectThreads("DesignKey", []byte(recordedComments), Selection{})
	if err != nil || len(all) != 4 || all[0].Root.Author != "Figma reviewer" {
		t.Fatalf("default selection: %+v, %v", all, err)
	}
}

func TestSelectThreadsShouldUseConfiguredTagAsALiteralWord(t *testing.T) {
	source := `{"comments":[
 {"id":"one","file_key":"DesignKey","message":"x#review should not match","created_at":"2026-12-19T12:00:00Z"},
 {"id":"two","file_key":"DesignKey","message":"(#Review) Contact support@example.test","created_at":"2026-12-19T12:00:00Z"},
 {"id":"three","file_key":"DesignKey","message":"#review-later","created_at":"2026-12-19T12:00:00Z"},
 {"id":"four","file_key":"DesignKey","message":"#gantry","created_at":"2026-12-19T12:00:00Z"}]}`
	result, err := SelectThreads("DesignKey", []byte(source), Selection{Tag: "#review"})
	if err != nil || len(result) != 1 || result[0].Source != "figma-comment:two" || !strings.Contains(result[0].Root.Text, "support@example.test") {
		t.Fatalf("selection: %+v, %v", result, err)
	}
}

func TestSelectThreadsShouldRefuseMalformedOrIncompleteData(t *testing.T) {
	for _, test := range []struct{ name, key, doc, tag, want string }{
		{"wrong file key", "../key", recordedComments, "", "file key"},
		{"bad tag", "DesignKey", recordedComments, "review team", "tag"},
		{"duplicate identity", "DesignKey", strings.Replace(recordedComments, `"id":"reply-2"`, `"id":"reply-1"`, 1), "", "duplicate"},
		{"foreign file", "DesignKey", strings.Replace(recordedComments, `"file_key":"DesignKey"`, `"file_key":"OtherKey"`, 1), "", "file"},
		{"invalid identity", "DesignKey", strings.Replace(recordedComments, `"id":"reply-2"`, `"id":"person@example.test"`, 1), "", "identity"},
		{"orphan reply", "DesignKey", strings.Replace(recordedComments, `"parent_id":"root-1"`, `"parent_id":"missing"`, 1), "", "root"},
		{"nested reply", "DesignKey", strings.Replace(recordedComments, `"parent_id":"root-1"`, `"parent_id":"reply-1"`, 1), "", "root"},
		{"bad date", "DesignKey", strings.Replace(recordedComments, "2026-12-19T12:02:00Z", "yesterday", 1), "", "timestamp"},
		{"bad resolution time", "DesignKey", strings.Replace(recordedComments, "2026-12-19T12:04:00Z", "yesterday", 1), "", "timestamp"},
		{"missing array", "DesignKey", `{}`, "", "comments"},
		{"null array", "DesignKey", `{"comments":null}`, "", "comments"},
		{"duplicate array", "DesignKey", `{"comments":[],"comments":[]}`, "", "comments"},
		{"invalid JSON", "DesignKey", `{"comments":[!`, "", "JSON"},
		{"trailing input", "DesignKey", recordedComments + `{}`, "", "JSON"},
		{"oversized", "DesignKey", strings.Repeat(" ", maxResponseBytes+1), "", "size"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := SelectThreads(test.key, []byte(test.doc), Selection{Tag: test.tag})
			if err == nil || len(result) != 0 || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "person@example.test") {
				t.Fatalf("got %+v, %v, want %s", result, err, test.want)
			}
		})
	}
}

func TestReadResponseShouldProtectStructuralAndTextLimits(t *testing.T) {
	tests := []struct{ raw, want string }{
		{`[]`, "envelope"},
		{`{"`, "JSON"},
		{`{"meta":!`, "JSON"},
		{`{"comments":[{}`, "JSON"},
		{`{"comments":[]`, "JSON"},
		{`{"comments":[{}}`, "JSON"},
		{`{"comments":[]]`, "JSON"},
		{string([]byte{0xff}), "UTF-8"},
		{`{"comments":[` + strings.TrimSuffix(strings.Repeat("{},", maxComments+1), ",") + `]}`, "count"},
	}
	for _, test := range tests {
		if _, err := readResponse([]byte(test.raw)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("expected %s refusal, got %v", test.want, err)
		}
	}
	result, err := readResponse([]byte(`{"meta":{"size":0},"comments":[]}`))
	if err != nil || len(result) != 0 {
		t.Fatalf("empty metadata response: %+v, %v", result, err)
	}
	_, err = readResponse([]byte(`{"comments":[!`))
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("decoder cause: %v", err)
	}
	for _, record := range []string{
		`{"id":"one","file_key":"DesignKey","parent_id":"invalid parent","message":"#gantry","created_at":"2026-12-19T12:00:00Z"}`,
		`{"id":"one","file_key":"DesignKey","message":"` + strings.Repeat("x", maxMessageBytes+1) + `","created_at":"2026-12-19T12:00:00Z"}`,
		`{"id":"one","file_key":"DesignKey","message":"#gantry","created_at":"2026-12-19T12:00:00Z","user":{"handle":"` + strings.Repeat("x", 1025) + `"}}`,
	} {
		if _, err := SelectThreads("DesignKey", []byte(`{"comments":[`+record+`]}`), Selection{}); err == nil {
			t.Errorf("oversized or malformed comment accepted")
		}
	}
}

func TestSelectThreadsShouldRedactKnownEmailsSurroundedByMarkdown(t *testing.T) {
	response := `{"comments":[
 {"id":"one","file_key":"DesignKey","message":"#gantry _first@example.test_ and ...FIRST@example.test. Keep otherfirst@example.test and _other@example.test_.","created_at":"2026-12-19T12:00:00Z","user":{"handle":"Reviewer One","email":"first@example.test"}},
 {"id":"two","file_key":"DesignKey","message":"__ _second@example.test__ and ..._second@example.test. Keep second@example.test.","parent_id":"one","created_at":"2026-12-19T12:01:00Z","user":{"handle":"Reviewer Two","email":"_second@example.test"}}]}`
	threads, err := SelectThreads("DesignKey", []byte(response), Selection{})
	if err != nil || len(threads) != 1 {
		t.Fatalf("selection: %+v, %v", threads, err)
	}
	root := threads[0]
	for _, value := range []string{root.Root.Text, root.Title} {
		if strings.Contains(value, "_first@example.test") || strings.Contains(value, "FIRST@example.test") || !strings.Contains(value, "otherfirst@example.test") || !strings.Contains(value, "_other@example.test_") {
			t.Errorf("unexpected root redaction: %s", value)
		}
	}
	reply := root.Replies[0].Text
	if strings.Contains(reply, "_second@example.test") || !strings.Contains(reply, "Keep second@example.test.") || strings.Count(reply, "[email removed]") != 2 {
		t.Errorf("unexpected reply redaction: %s", reply)
	}
}
