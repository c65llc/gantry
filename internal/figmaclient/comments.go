// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/c65llc/gantry/internal/refs"
)

const maximumCommentsBytes = 16 << 20

var replyIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Comments returns one bounded Figma comments response for the specified file.
// Callers must pass it through their selection/redaction logic before writing
// or displaying comment records.
func (c *Client) Comments(ctx context.Context, fileKey string) ([]byte, error) {
	if _, err := refs.ParseFigmaAddress("@figma:" + fileKey + "/0:0"); err != nil {
		return nil, err
	}
	var payload json.RawMessage
	if err := c.requestJSON(ctx, http.MethodGet, "/v1/files/"+fileKey+"/comments", nil, nil, "comments", maximumCommentsBytes, &payload); err != nil {
		return nil, err
	}
	return []byte(payload), nil
}

// ReplyToComment posts one explicit reply to a selected root comment. The
// caller owns the approval and successful-record prerequisite. A failure is
// returned without retrying because the reply may already have been posted.
func (c *Client) ReplyToComment(ctx context.Context, fileKey, rootID, message string) error {
	if _, err := refs.ParseFigmaAddress("@figma:" + fileKey + "/0:0"); err != nil {
		return err
	}
	if !replyIDPattern.MatchString(rootID) || strings.TrimSpace(message) == "" || len(message) > 4096 {
		return c.operationFailure("comment reply", "The root comment or reply text is invalid. Select a valid comment and retry", nil)
	}
	body, err := json.Marshal(struct {
		Message   string `json:"message"`
		CommentID string `json:"comment_id"`
	}{Message: message, CommentID: rootID})
	if err != nil {
		return c.operationFailure("comment reply", "The reply could not be prepared. Check the message", err)
	}
	var response struct {
		ID string `json:"id"`
	}
	if err = c.requestJSON(ctx, http.MethodPost, "/v1/files/"+fileKey+"/comments", nil, bytes.NewReader(body), "comment reply", 1<<20, &response); err != nil {
		return err
	}
	if !replyIDPattern.MatchString(response.ID) {
		return c.operationFailure("comment reply", "Figma returned no valid reply ID. Check the comment before retrying", nil)
	}
	return nil
}
