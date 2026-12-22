// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// PNGDownloader fetches rendered PNGs without API authentication or redirects.
// Its transport resolves and pins public addresses before dialing, bypassing proxies.
type PNGDownloader struct {
	http   *http.Client
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
}

// NewPNGDownloader creates a public-network-only downloader. Requests have a
// 30-second ceiling; callers may supply earlier context deadlines to Download.
func NewPNGDownloader() *PNGDownloader {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	downloader := &PNGDownloader{lookup: net.DefaultResolver.LookupNetIP, dial: dialer.DialContext}
	downloader.http = &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{DialContext: downloader.dialPublic, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 15 * time.Second, DisableKeepAlives: true},
	}
	return downloader
}

func isPublicImageAddress(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	if address.Is6() && !netip.MustParsePrefix("2000::/3").Contains(address) {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		if netip.MustParsePrefix(prefix).Contains(address) {
			return false
		}
	}
	return true
}

func (d *PNGDownloader) dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	hostname, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("invalid image destination: %w", err)
	}
	if port != "443" {
		return nil, errors.New("image destination requires HTTPS port 443")
	}
	addresses, err := d.lookup(ctx, "ip", hostname)
	if err != nil {
		return nil, fmt.Errorf("image destination lookup: %w", err)
	}
	if len(addresses) == 0 {
		return nil, errors.New("image destination has no public addresses")
	}
	for _, resolved := range addresses {
		if !isPublicImageAddress(resolved) {
			return nil, errors.New("image destination includes a non-public address")
		}
	}
	var failures []error
	for _, resolved := range addresses {
		connection, err := d.dial(ctx, network, net.JoinHostPort(resolved.String(), port))
		if err == nil {
			return connection, nil
		}
		failures = append(failures, err)
	}
	return nil, fmt.Errorf("connect to validated image destination: %w", errors.Join(failures...))
}

func downloadFailure(detail string, cause error) *RequestError {
	// Signed image references may occur in url.Error and transport causes. Preserve
	// the original chain for callers, but surface only a credential-free category.
	if errors.Is(cause, context.Canceled) {
		detail += " (request canceled)"
	}
	if errors.Is(cause, context.DeadlineExceeded) {
		detail += " (deadline exceeded)"
	}
	return &RequestError{operation: "PNG download", detail: detail, cause: cause}
}

// Download returns the original validated PNG bytes for reference. It rejects
// unsafe origins, redirects, non-200 responses, bodies over 32 MiB, images over
// 32 million pixels and malformed PNGs with RequestError. Network/decode causes
// remain available through errors.Is/As without displaying signed addresses.
// It writes no files and sends no API token, cookies or authorization headers.
func (d *PNGDownloader) Download(ctx context.Context, reference RenderedImage) ([]byte, error) {
	address, err := url.Parse(reference.address)
	if err != nil {
		return nil, downloadFailure("The image reference is invalid. Render the frame again and retry", err)
	}
	if address.Scheme != "https" || address.Hostname() == "" || address.User != nil || address.Port() != "" || address.Fragment != "" {
		return nil, downloadFailure("The image reference requires a safe HTTPS origin. Render the frame again and retry", nil)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, reference.address, nil)
	if err != nil {
		return nil, downloadFailure("The image request could not be prepared. Check the request context and retry", err)
	}
	response, err := d.http.Do(request)
	if err != nil {
		return nil, downloadFailure("The image request could not complete. Check the public-network connection and retry", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		failure := downloadFailure(fmt.Sprintf("The image server returned HTTP %d. Render the frame again and retry", response.StatusCode), nil)
		failure.StatusCode = response.StatusCode
		return nil, failure
	}
	const maximumBytes = 32 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumBytes+1))
	if err != nil {
		return nil, downloadFailure("The PNG could not be read. Check the connection and retry", err)
	}
	if len(data) > maximumBytes {
		return nil, downloadFailure("The PNG exceeds 32 MiB. Reduce the export scale and retry", nil)
	}
	dimensions, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, downloadFailure("The response is not a valid PNG. Render the frame again and retry", err)
	}
	if dimensions.Width > 32_000_000/dimensions.Height {
		return nil, downloadFailure("The PNG exceeds 32 million pixels. Reduce the export scale and retry", nil)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return nil, downloadFailure("The PNG is incomplete or corrupt. Render the frame again and retry", err)
	}
	return data, nil
}
