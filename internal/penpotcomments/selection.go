// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package penpotcomments selects recorded Penpot JSON RPC discussion threads
// and verifies their complete redacted reply history before record planning.
package penpotcomments

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c65llc/gantry/internal/reviewcomments"
)

const (
	maxResponseBytes = 16 << 20
	maxRecords       = 10_000
	maxMessageBytes  = 64 << 10
	maxProfileBytes  = 1024
	zeroUUID         = "00000000-0000-0000-0000-000000000000"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Header is a selected, unresolved thread identity and pinned revision of its
// initial message and reply count. It carries no provider profile fields.
type Header struct {
	Source    string `json:"source"`
	ID        string `json:"threadId"`
	FileID    string `json:"fileId"`
	PageID    string `json:"pageId"`
	FrameID   string `json:"frameId,omitempty"`
	Citation  string `json:"citation,omitempty"`
	PinReason string `json:"pinReason,omitempty"`
	count     int
	createdAt time.Time
	rootHash  [sha256.Size]byte
	// redactor knows every author of the inventory: a message may give the
	// address of one who wrote only in another thread. A Thread drops it.
	redactor *reviewcomments.Redactor
}

// Thread is the selected canonical source, optional frame citation and complete
// chronological redacted comment history.
type Thread struct {
	Header
	Title   string                   `json:"title"`
	Root    reviewcomments.Comment   `json:"root"`
	Replies []reviewcomments.Comment `json:"replies"`
}

// InvalidResponseError names a refused RPC response and preserves its cause.
type InvalidResponseError struct {
	Reason string
	cause  error
}

func (e *InvalidResponseError) Error() string {
	return e.Reason + ". Refresh the Penpot thread or file and preview again"
}

// Unwrap exposes the original decoder or timestamp error to trusted callers.
func (e *InvalidResponseError) Unwrap() error { return e.cause }

func invalid(reason string, cause error) *InvalidResponseError {
	return &InvalidResponseError{Reason: reason, cause: cause}
}

func uuid(value string) bool { return uuidPattern.MatchString(value) && value != zeroUUID }

type threadWire struct {
	ID            string `json:"id"`
	FileID        string `json:"fileId"`
	PageID        string `json:"pageId"`
	FrameID       string `json:"frameId"`
	Content       string `json:"content"`
	CreatedAt     string `json:"createdAt"`
	OwnerFullname string `json:"ownerFullname"`
	OwnerEmail    string `json:"ownerEmail"`
	CountComments int    `json:"countComments"`
	IsResolved    *bool  `json:"isResolved"`
}

type commentWire struct {
	ID            string `json:"id"`
	FileID        string `json:"fileId"`
	ThreadID      string `json:"threadId"`
	Content       string `json:"content"`
	CreatedAt     string `json:"createdAt"`
	OwnerFullname string `json:"ownerFullname"`
	OwnerEmail    string `json:"ownerEmail"`
}

func readArray[T any](data []byte) ([]T, error) {
	if len(data) > maxResponseBytes || !utf8.Valid(data) {
		return nil, invalid("Penpot comment response exceeds the byte limit or is not UTF-8", nil)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return nil, invalid("Penpot comment response must be a JSON array", err)
	}
	var items []T
	for decoder.More() {
		if len(items) >= maxRecords {
			return nil, invalid("Penpot comment response exceeds 10,000 records", nil)
		}
		var value T
		if err := decoder.Decode(&value); err != nil {
			return nil, invalid("Invalid Penpot comment record", err)
		}
		items = append(items, value)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, invalid("Invalid Penpot comment response", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, invalid("Penpot comment response must contain one JSON array", err)
	}
	return items, nil
}

func withinTextLimits(message, name, email string) bool {
	return len(message) <= maxMessageBytes && len(name) <= maxProfileBytes && len(email) <= maxProfileBytes
}

// SelectThreads selects tagged unresolved root summaries from the recorded
// get-comment-threads JSON array. It validates the complete inventory before
// returning any selected header and makes no requests or writes.
func SelectThreads(fileID string, data []byte, tag string) ([]Header, error) {
	if !uuid(fileID) {
		return nil, invalid("Invalid Penpot file identity", nil)
	}
	fileID = strings.ToLower(fileID)
	selector, err := reviewcomments.Tag(tag)
	if err != nil {
		return nil, invalid("Invalid Penpot comment tag", err)
	}
	wire, err := readArray[threadWire](data)
	if err != nil {
		return nil, err
	}
	profiles := make([]reviewcomments.Profile, 0, len(wire))
	for _, item := range wire {
		profiles = append(profiles, reviewcomments.Profile{DisplayName: item.OwnerFullname, Email: item.OwnerEmail})
	}
	redactor := reviewcomments.NewRedactor(profiles)
	selected := []Header{}
	seen := make(map[string]bool)
	for _, item := range wire {
		tid := strings.ToLower(item.ID)
		if !uuid(tid) || seen[tid] || !strings.EqualFold(item.FileID, fileID) || !uuid(item.PageID) || (item.FrameID != "" && item.FrameID != zeroUUID && !uuid(item.FrameID)) {
			return nil, invalid("Penpot thread has an invalid, repeated or foreign identity", nil)
		}
		seen[tid] = true
		if item.IsResolved == nil || item.CountComments < 1 || item.CountComments > maxRecords || !withinTextLimits(item.Content, item.OwnerFullname, item.OwnerEmail) {
			return nil, invalid("Penpot thread has missing status or invalid comment limits", nil)
		}
		created, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
		if err != nil {
			return nil, invalid("Invalid Penpot thread creation timestamp", err)
		}
		if *item.IsResolved || !selector.MatchString(redactor.Text(item.Content)) {
			continue
		}
		header := Header{ID: tid, Source: "penpot-comment:" + tid, FileID: fileID, PageID: strings.ToLower(item.PageID), FrameID: strings.ToLower(item.FrameID), count: item.CountComments, createdAt: created.UTC(), rootHash: sha256.Sum256([]byte(item.Content)), redactor: &redactor}
		if header.FrameID == "" || header.FrameID == zeroUUID {
			header.PinReason = "Penpot thread has no board-relative pin"
			header.FrameID = ""
		} else {
			header.Citation = "@penpot:" + header.FileID + "/" + header.FrameID + "#" + header.PageID
		}
		selected = append(selected, header)
	}
	slices.SortFunc(selected, func(left, right Header) int {
		if order := left.createdAt.Compare(right.createdAt); order != 0 {
			return order
		}
		return strings.Compare(left.ID, right.ID)
	})
	return selected, nil
}

// ReadReplies validates the selected header against get-comments JSON and
// returns a complete redacted history. A different root or comment count means
// selection has become stale and no partial result is returned.
func ReadReplies(header Header, data []byte) (Thread, error) {
	wire, err := readArray[commentWire](data)
	if err != nil {
		return Thread{}, err
	}
	if header.count < 1 || len(wire) != header.count {
		return Thread{}, invalid("Penpot thread comment count changed or is incomplete", nil)
	}
	profiles := make([]reviewcomments.Profile, 0, len(wire))
	for _, item := range wire {
		profiles = append(profiles, reviewcomments.Profile{DisplayName: item.OwnerFullname, Email: item.OwnerEmail})
	}
	redactor := header.redactor.With(profiles)
	type checkedComment struct {
		comment reviewcomments.Comment
		hash    [sha256.Size]byte
	}
	comments := make([]checkedComment, 0, len(wire))
	seen := map[string]bool{}
	for _, item := range wire {
		id := strings.ToLower(item.ID)
		if !uuid(id) || seen[id] || !strings.EqualFold(item.FileID, header.FileID) || !strings.EqualFold(item.ThreadID, header.ID) {
			return Thread{}, invalid("Penpot reply has an invalid, repeated or foreign identity", nil)
		}
		seen[id] = true
		if !withinTextLimits(item.Content, item.OwnerFullname, item.OwnerEmail) {
			return Thread{}, invalid("Penpot reply exceeds message or display profile limits", nil)
		}
		created, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
		if err != nil {
			return Thread{}, invalid("Invalid Penpot reply creation timestamp", err)
		}
		comments = append(comments, checkedComment{comment: reviewcomments.Comment{ID: id, Author: redactor.Name(item.OwnerFullname, "Penpot reviewer"), Text: redactor.Text(item.Content), CreatedAt: created.UTC()}, hash: sha256.Sum256([]byte(item.Content))})
	}
	slices.SortFunc(comments, func(left, right checkedComment) int { return reviewcomments.Compare(left.comment, right.comment) })
	initial := comments[0]
	if !initial.comment.CreatedAt.Equal(header.createdAt) || initial.hash != header.rootHash {
		return Thread{}, invalid("Penpot thread initial comment changed since selection", nil)
	}
	header.redactor = nil
	thread := Thread{Header: header, Title: reviewcomments.Title(initial.comment.Text), Root: initial.comment, Replies: []reviewcomments.Comment{}}
	for _, reply := range comments[1:] {
		thread.Replies = append(thread.Replies, reply.comment)
	}
	return thread, nil
}
