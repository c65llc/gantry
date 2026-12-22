// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// RenderedImage is an opaque provider reference for a rendered PNG. Its address
// may contain a signed credential and must be fetched only by the bounded image
// downloader. It is deliberately excluded from JSON and string/debug output.
type RenderedImage struct{ address string }

// String returns a safe description without the signed provider address.
func (RenderedImage) String() string { return "Figma rendered image" }

// GoString returns a safe debug representation without the signed address.
func (RenderedImage) GoString() string { return "figmaclient.RenderedImage{}" }

// MarshalJSON deliberately omits the signed address from serialized output.
func (RenderedImage) MarshalJSON() ([]byte, error) { return []byte("{}"), nil }

// RenderImages requests PNGs for one deduplicated file batch at version and scale
// (0.01 through 4). Absolute bounds match FrameBounds. It returns opaque references
// by node ID, or typed input/request errors for invalid scale/sources, transport
// failures and missing/unrenderable nodes. No URL is fetched and no file is written.
func (c *Client) RenderImages(ctx context.Context, addresses []string, version string, scale float64) (map[string]RenderedImage, error) {
	const operation = "image export"
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.01 || scale > 4 {
		return nil, c.operationFailure(operation, "The PNG export scale must be finite and between 0.01 and 4. Choose a supported scale and retry", nil)
	}
	batch, err := c.prepareBatch(addresses, version, operation)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Err    any                `json:"err"`
		Images map[string]*string `json:"images"`
	}
	query := url.Values{"ids": {strings.Join(batch.ids, ",")}, "version": {version}, "scale": {strconv.FormatFloat(scale, 'g', -1, 64)}, "format": {"png"}, "use_absolute_bounds": {"true"}}
	if err := c.readJSON(ctx, "/v1/images/"+batch.fileKey, query, operation, &payload); err != nil {
		return nil, err
	}
	if payload.Err != nil {
		return nil, c.operationFailure(operation, "Figma reported a render error. Check selected frame access and retry", nil)
	}
	images := make(map[string]RenderedImage, len(batch.ids))
	for _, id := range batch.ids {
		address := payload.Images[id]
		if address == nil || *address == "" {
			return nil, c.operationFailure(operation, fmt.Sprintf("Frame %s has no rendered image. Check that the frame exists and is visible, then retry", id), nil)
		}
		parsed, err := url.Parse(*address)
		if err != nil {
			return nil, &RequestError{operation: operation, detail: "Figma returned an invalid image reference. Render the selected frames again and retry", cause: err}
		}
		if parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Port() != "" || parsed.Fragment != "" {
			return nil, c.operationFailure(operation, "Figma returned an image reference without a safe HTTPS origin. Render the selected frames again and retry", nil)
		}
		images[id] = RenderedImage{address: *address}
	}
	return images, nil
}
