// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func (c *Client) operationFailure(operation, detail string, cause error) *RequestError {
	failure := c.failure(detail, cause)
	failure.operation = operation
	return failure
}

func (c *Client) readJSON(ctx context.Context, endpoint string, query url.Values, operation string, payload any) error {
	return c.requestJSON(ctx, http.MethodGet, endpoint, query, nil, operation, 1<<20, payload)
}

func (c *Client) requestJSON(ctx context.Context, method, endpoint string, query url.Values, body io.Reader, operation string, maximumBodyBytes int64, payload any) error {
	address := "https://api.figma.com" + endpoint
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return c.operationFailure(operation, "The Figma API request could not be prepared. Check the request context and retry", err)
	}
	request.Header.Set("X-Figma-Token", c.credential)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return c.operationFailure(operation, "The Figma API request could not complete. Check the connection and retry", err)
	}
	// Closing a consumed or rejected response releases resources; it cannot change
	// the already decoded result or the original request/read failure.
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK && (method != http.MethodPost || response.StatusCode != http.StatusCreated) {
		failure := c.operationFailure(operation, fmt.Sprintf("The Figma server returned HTTP %d. Check Figma service availability and retry", response.StatusCode), nil)
		failure.StatusCode = response.StatusCode
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			failure.detail = "The token is expired or lacks file access. Check FIGMA_TOKEN and file permissions, then retry"
		case http.StatusNotFound:
			failure.detail = "The Figma file was not found or is inaccessible. Check the frame citation and token permissions, then retry"
		case http.StatusTooManyRequests:
			failure.detail = "Figma rate limited the request. Wait for Retry-After before retrying"
			if seconds, parseErr := strconv.ParseUint(response.Header.Get("Retry-After"), 10, 32); parseErr == nil {
				failure.RetryAfter = time.Duration(seconds) * time.Second
			}
		}
		return failure
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumBodyBytes+1))
	if err != nil {
		return c.operationFailure(operation, "The Figma API response could not be read. Check the connection and retry", err)
	}
	if int64(len(data)) > maximumBodyBytes {
		return c.operationFailure(operation, fmt.Sprintf("The Figma API response exceeds %d MiB. Check Figma service availability and retry", maximumBodyBytes>>20), nil)
	}

	if err := json.Unmarshal(data, payload); err != nil {
		return c.operationFailure(operation, "The Figma API response is invalid JSON. Check Figma service availability and retry", err)
	}
	return nil
}
