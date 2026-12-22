// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package figmaclient implements bounded authenticated Figma API transport.
package figmaclient

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/c65llc/gantry/internal/refs"
)

// Client reads metadata from the fixed Figma API origin. It never follows redirects.
type Client struct {
	credential string
	http       *http.Client
}

// String returns a safe client description without its environment credential.
func (Client) String() string { return "Figma API client" }

// GoString returns a safe debug representation without retained credentials.
func (Client) GoString() string { return "figmaclient.Client{}" }

// Metadata contains the opaque file version needed to pin a design render.
type Metadata struct{ Version string }

// RequestError reports an actionable, sanitized Figma failure. A nonzero
// RetryAfter is the server's requested delay in seconds; no retry is automatic.
type RequestError struct {
	StatusCode int
	operation  string
	RetryAfter time.Duration
	detail     string
	cause      error
	safeCause  string
}

// Error describes the failed operation and supplied retry wait without response
// bodies or credentials.
func (e RequestError) Error() string {
	detail := e.detail
	if e.safeCause != "" {
		detail += " (" + e.safeCause + ")"
	}
	if e.RetryAfter > 0 {
		detail += " (retry after " + e.RetryAfter.String() + ")"
	}
	operation := e.operation
	if operation == "" {
		operation = "metadata"
	}
	return "Figma " + operation + ": " + detail
}

// GoString returns the sanitized message instead of expanding retained causes.
func (e RequestError) GoString() string { return e.Error() }

// Unwrap preserves the transport or decoder cause for errors.Is and errors.As.
func (e *RequestError) Unwrap() error { return e.cause }

// New creates a metadata client using credential supplied by the environment
// boundary. Missing or whitespace/control-containing credentials are rejected.
// A nil transport uses http.DefaultTransport; injected transports support tests.
func New(credential string, transport http.RoundTripper) (*Client, error) {
	if credential == "" || strings.IndexFunc(credential, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) >= 0 {
		return nil, &RequestError{detail: "FIGMA_TOKEN is missing or invalid. Set a valid environment token and retry"}
	}
	return &Client{credential: credential, http: &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) failure(detail string, cause error) *RequestError {
	safe := ""
	if cause != nil {
		safe = strings.ReplaceAll(cause.Error(), c.credential, "[redacted]")
	}
	return &RequestError{detail: detail, cause: cause, safeCause: safe}
}

// FileMetadata reads the opaque version for the file named by frameAddress.
// It validates the source before requesting GET /v1/files/:key/meta, accepts
// caller cancellation, and reads at most 1 MiB. Invalid sources return the pure
// parser's typed error; transport, status and payload failures return RequestError.
func (c *Client) FileMetadata(ctx context.Context, frameAddress string) (Metadata, error) {
	source, err := refs.ParseFigmaAddress(frameAddress)
	if err != nil {
		return Metadata{}, err
	}
	var payload struct {
		File struct {
			Version string `json:"version"`
		} `json:"file"`
	}
	if err := c.readJSON(ctx, "/v1/files/"+source.FileKey+"/meta", nil, "metadata", &payload); err != nil {
		return Metadata{}, err
	}
	if strings.TrimSpace(payload.File.Version) == "" {
		return Metadata{}, c.failure("The metadata response has no file version. Check Figma service availability and retry", nil)
	}
	return Metadata{Version: payload.File.Version}, nil
}
