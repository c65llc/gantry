// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package figmacomments selects bounded Figma review threads without retaining
// provider profile attributes or writing project records.
package figmacomments

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c65llc/gantry/internal/refs"
)

const (
	maxResponseBytes = 16 << 20
	maxComments      = 10_000
	maxMessageBytes  = 64 << 10
)

var (
	tagPattern     = regexp.MustCompile(`^#[A-Za-z0-9_-]{1,64}$`)
	commentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	emailPattern   = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z0-9-]+`)
)

// Selection filters root comments only. The default tag is #gantry, and an
// absent date or text filter imposes no further constraint.
type Selection struct {
	Tag    string
	Since  time.Time
	Filter string
}

// Comment retains only the display identity, message and ordering metadata.
type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

// Thread holds one proposed defect source and its complete chronological
// reply history. Unpinned or unsupported positions carry a review reason.
type Thread struct {
	Source    string             `json:"source"`
	Title     string             `json:"title"`
	Root      Comment            `json:"root"`
	Replies   []Comment          `json:"replies"`
	Pin       *refs.FigmaAddress `json:"pin,omitempty"`
	PinReason string             `json:"pinReason,omitempty"`
}

// InvalidCommentsError identifies a refused selection without echoing provider
// payloads or rejected identity fields.
type InvalidCommentsError struct {
	Reason string
	cause  error
}

// Error describes the failed constraint and recovery.
func (e *InvalidCommentsError) Error() string {
	return e.Reason + ". Check the Figma comments response and selection settings"
}

// Unwrap retains a decoder or time parsing cause for callers.
func (e *InvalidCommentsError) Unwrap() error { return e.cause }

func invalid(reason string, cause error) *InvalidCommentsError {
	return &InvalidCommentsError{Reason: reason, cause: cause}
}

type wireComment struct {
	ID         string `json:"id"`
	ParentID   string `json:"parent_id"`
	FileKey    string `json:"file_key"`
	Message    string `json:"message"`
	CreatedAt  string `json:"created_at"`
	ResolvedAt string `json:"resolved_at"`
	User       struct {
		Handle string `json:"handle"`
		Email  string `json:"email"`
	} `json:"user"`
	ClientMeta struct {
		NodeID string `json:"node_id"`
	} `json:"client_meta"`
}

type parsedComment struct {
	message  Comment
	parent   string
	resolved bool
	nodeID   string
}

// SelectThreads validates an entire recorded REST response, selects unresolved
// tagged root comments, and retains their replies in timestamp and ID order.
// The file key and source IDs use the same canonical identity rules as Gantry's
// Figma citations and defect source schema. It performs no I/O.
func SelectThreads(fileKey string, data []byte, selection Selection) ([]Thread, error) {
	if _, err := refs.ParseFigmaAddress("@figma:" + fileKey + "/0:0"); err != nil {
		return nil, invalid("Invalid Figma file key", err)
	}
	tag := selection.Tag
	if tag == "" {
		tag = "#gantry"
	}
	if !tagPattern.MatchString(tag) {
		return nil, invalid("Invalid comment tag", nil)
	}
	tagWord := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_-])` + regexp.QuoteMeta(tag) + `($|[^\p{L}\p{N}_-])`)
	wire, err := readResponse(data)
	if err != nil {
		return nil, err
	}
	comments, err := parseComments(fileKey, wire)
	if err != nil {
		return nil, err
	}
	return selectRoots(fileKey, comments, selection, tagWord)
}

func readResponse(data []byte) ([]wireComment, error) {
	if len(data) > maxResponseBytes {
		return nil, invalid("Figma comments response exceeds the size limit", nil)
	}
	if !utf8.Valid(data) {
		return nil, invalid("Figma comments response is not UTF-8", nil)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, invalid("Invalid Figma comments JSON envelope", err)
	}
	var comments []wireComment
	found := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, invalid("Invalid Figma comments JSON", err)
		}
		if key != "comments" {
			var ignored json.RawMessage
			if err := decoder.Decode(&ignored); err != nil {
				return nil, invalid("Invalid Figma comments JSON", err)
			}
			continue
		}
		if found {
			return nil, invalid("Figma response repeats the comments array", nil)
		}
		found = true
		if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
			return nil, invalid("Figma response requires a comments array", err)
		}
		for decoder.More() {
			if len(comments) >= maxComments {
				return nil, invalid("Figma comments response exceeds the comment count limit", nil)
			}
			var comment wireComment
			if err := decoder.Decode(&comment); err != nil {
				return nil, invalid("Invalid Figma comment JSON", err)
			}
			comments = append(comments, comment)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, invalid("Invalid Figma comments JSON", err)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, invalid("Invalid Figma comments JSON", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, invalid("Figma comments response must contain one JSON document", err)
	}
	if !found {
		return nil, invalid("Figma response is missing the comments array", nil)
	}
	return comments, nil
}

func parseComments(fileKey string, wire []wireComment) (map[string]parsedComment, error) {
	// Some integrations add profile fields to a recorded REST response. Use
	// supplied author emails only to redact them from text; never retain them.
	emails := make(map[string]int)
	for _, comment := range wire {
		if email := strings.TrimSpace(comment.User.Email); email != "" {
			rememberEmail(emails, email)
		}
		for _, email := range emailPattern.FindAllString(comment.User.Handle, -1) {
			rememberEmail(emails, email)
		}
	}
	parsed := make(map[string]parsedComment, len(wire))
	for _, raw := range wire {
		if !commentPattern.MatchString(raw.ID) || (raw.ParentID != "" && !commentPattern.MatchString(raw.ParentID)) {
			return nil, invalid("Invalid Figma comment identity", nil)
		}
		if _, exists := parsed[raw.ID]; exists {
			return nil, invalid("Figma response contains a duplicate comment identity", nil)
		}
		if raw.FileKey != fileKey {
			return nil, invalid("Figma response contains a comment from a different file", nil)
		}
		if len(raw.Message) > maxMessageBytes || len(raw.User.Handle) > 1024 {
			return nil, invalid("Figma comment exceeds the message or display name limit", nil)
		}
		created, err := time.Parse(time.RFC3339Nano, raw.CreatedAt)
		if err != nil {
			return nil, invalid("Invalid Figma comment creation timestamp", err)
		}
		if raw.ResolvedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, raw.ResolvedAt); err != nil {
				return nil, invalid("Invalid Figma comment resolution timestamp", err)
			}
		}
		author := strings.Join(strings.Fields(emailPattern.ReplaceAllString(raw.User.Handle, "")), " ")
		if author == "" {
			author = "Figma reviewer"
		}
		message := emailPattern.ReplaceAllStringFunc(raw.Message, func(email string) string {
			key := strings.TrimLeft(strings.ToLower(email), "._")
			if length := emails[key]; length > 0 && length <= len(email) {
				return email[:len(email)-length] + "[email removed]"
			}
			return email
		})
		parsed[raw.ID] = parsedComment{
			message: Comment{ID: raw.ID, Author: author, Text: message, CreatedAt: created.UTC()},
			parent:  raw.ParentID, resolved: raw.ResolvedAt != "", nodeID: raw.ClientMeta.NodeID,
		}
	}
	return parsed, nil
}

// Leading dots and underscores may be absorbed from Markdown or punctuation.
// Index the remaining address and keep the shortest actual known suffix so an
// unrelated address without the required prefix is preserved.
func rememberEmail(emails map[string]int, email string) {
	lower := strings.ToLower(email)
	key := strings.TrimLeft(lower, "._")
	if length, exists := emails[key]; !exists || len(lower) < length {
		emails[key] = len(lower)
	}
}

func selectRoots(fileKey string, comments map[string]parsedComment, selection Selection, tag *regexp.Regexp) ([]Thread, error) {
	replies := make(map[string][]Comment)
	for _, comment := range comments {
		if comment.parent != "" {
			parent, exists := comments[comment.parent]
			if !exists || parent.parent != "" {
				return nil, invalid("Figma response contains a reply without its root", nil)
			}
			replies[comment.parent] = append(replies[comment.parent], comment.message)
		}
	}
	var threads []Thread
	filter := strings.ToLower(selection.Filter)
	for id, comment := range comments {
		if comment.parent != "" || comment.resolved ||
			comment.message.CreatedAt.Before(selection.Since) ||
			!tag.MatchString(comment.message.Text) ||
			!strings.Contains(strings.ToLower(comment.message.Text), filter) {
			continue
		}
		history := replies[id]
		slices.SortFunc(history, compareComments)
		thread := Thread{
			Source: "figma-comment:" + id, Root: comment.message, Replies: history,
			Title: strings.TrimSpace(strings.SplitN(strings.TrimSpace(comment.message.Text), "\n", 2)[0]),
		}
		if comment.nodeID == "" {
			thread.PinReason = "Comment has no node-relative pin"
		} else if pin, err := refs.ParseFigmaAddress("@figma:" + fileKey + "/" + comment.nodeID); err != nil {
			thread.PinReason = "Comment pin cannot be represented as a Gantry Figma node citation"
		} else {
			thread.Pin = &pin
		}
		threads = append(threads, thread)
	}
	slices.SortFunc(threads, func(left, right Thread) int { return compareComments(left.Root, right.Root) })
	return threads, nil
}

func compareComments(left, right Comment) int {
	if order := left.CreatedAt.Compare(right.CreatedAt); order != 0 {
		return order
	}
	return strings.Compare(left.ID, right.ID)
}
