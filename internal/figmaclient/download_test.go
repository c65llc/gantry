// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestPublicImageAddress(t *testing.T) {
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !isPublicImageAddress(netip.MustParseAddr(address)) {
			t.Errorf("rejected public %s", address)
		}
	}
	for _, address := range []string{"0.0.0.0", "127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.0.1", "169.254.169.254", "100.64.0.1", "192.0.0.1", "192.0.2.1", "192.88.99.1", "192.88.99.2", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255", "::1", "::", "fc00::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "2001:db8::1", "2002:7f00:1::", "64:ff9b::7f00:1"} {
		if isPublicImageAddress(netip.MustParseAddr(address)) {
			t.Errorf("accepted nonpublic %s", address)
		}
	}
}

func TestPNGDownloadPinsValidatedAddresses(t *testing.T) {
	downloader := NewPNGDownloader()
	var dialed string
	downloader.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	original := errors.New("dial rejected")
	downloader.dial = func(_ context.Context, _ string, address string) (net.Conn, error) {
		dialed = address
		return nil, original
	}
	_, err := downloader.dialPublic(context.Background(), "tcp", "images.example:443")
	if dialed != "8.8.8.8:443" || !errors.Is(err, original) {
		t.Fatalf("dial=%q error=%v", dialed, err)
	}
	downloader.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	dialed = ""
	if _, err := downloader.dialPublic(context.Background(), "tcp", "images.example:443"); err == nil || dialed != "" {
		t.Fatalf("mixed answer dialed %q: %v", dialed, err)
	}
}

func TestPNGDownloadAnonymousAndValidated(t *testing.T) {
	var valid bytes.Buffer
	if err := png.Encode(&valid, image.NewNRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, body string
		status     int
		wantError  bool
	}{
		{"valid", valid.String(), 200, false},
		{"redirect", "private response", 302, true},
		{"server error", "private response", 503, true},
		{"not PNG", "<svg/>", 200, true},
		{"truncated", valid.String()[:40], 200, true},
		{"too large", strings.Repeat("x", (32<<20)+1), 200, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			downloader := NewPNGDownloader()
			downloader.http.Transport = downloadRoundTrip(func(request *http.Request) (*http.Response, error) {
				if request.Header.Get("X-Figma-Token") != "" || request.Header.Get("Authorization") != "" || request.Header.Get("Cookie") != "" || request.Header.Get("Referer") != "" {
					t.Fatal("credential forwarded")
				}
				return &http.Response{StatusCode: test.status, Header: http.Header{"Location": {"http://127.0.0.1/private-secret"}}, Body: io.NopCloser(strings.NewReader(test.body))}, nil
			})
			data, err := downloader.Download(context.Background(), RenderedImage{address: "https://images.example/render?signature=private-signature"})
			if (err != nil) != test.wantError {
				t.Fatalf("unexpected result: %v", err)
			}
			if !test.wantError && !bytes.Equal(data, valid.Bytes()) {
				t.Fatal("PNG bytes changed")
			}
			if err != nil && (strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), "images.example")) {
				t.Fatalf("unsafe error: %v", err)
			}
		})
	}
}

type downloadRoundTrip func(*http.Request) (*http.Response, error)

func (transport downloadRoundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestPNGDownloadRejectsDestinationFailuresBeforeDial(t *testing.T) {
	original := errors.New("resolver unavailable")
	for _, test := range []struct {
		name, destination string
		addresses         []netip.Addr
		cause             error
	}{
		{name: "malformed", destination: "missing-port"},
		{name: "wrong port", destination: "images.example:80"},
		{name: "lookup failure", destination: "images.example:443", cause: original},
		{name: "empty answer", destination: "images.example:443"},
	} {
		t.Run(test.name, func(t *testing.T) {
			downloader := NewPNGDownloader()
			downloader.lookup = func(context.Context, string, string) ([]netip.Addr, error) { return test.addresses, test.cause }
			downloader.dial = func(context.Context, string, string) (net.Conn, error) { t.Fatal("unsafe dial"); return nil, nil }
			_, err := downloader.dialPublic(context.Background(), "tcp", test.destination)
			if err == nil || (test.cause != nil && !errors.Is(err, test.cause)) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestPNGDownloadConnectsOnlyResolvedAddress(t *testing.T) {
	downloader := NewPNGDownloader()
	downloader.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("2606:4700:4700::1111")}, nil
	}
	client, server := net.Pipe()
	defer func() { _ = client.Close(); _ = server.Close() }()
	downloader.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		if address != "[2606:4700:4700::1111]:443" {
			t.Fatalf("address=%s", address)
		}
		return client, nil
	}
	connection, err := downloader.dialPublic(context.Background(), "tcp", "images.example:443")
	if err != nil || connection != client {
		t.Fatalf("connection=%v error=%v", connection, err)
	}
	transport, ok := downloader.http.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil || transport.DialContext == nil || !transport.DisableKeepAlives {
		t.Fatal("unsafe transport configuration")
	}
	if err := downloader.http.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect=%v", err)
	}
}

func TestPNGDownloadRejectsUnsafeReferencesBeforeRequest(t *testing.T) {
	for _, address := range []string{"%", "", "http://images.example/x", "https://user:secret@images.example/x", "https://images.example:443/x", "https://images.example/x#fragment"} {
		downloader := NewPNGDownloader()
		downloader.http.Transport = downloadRoundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unsafe request sent"); return nil, nil })
		if _, err := downloader.Download(context.Background(), RenderedImage{address: address}); err == nil {
			t.Fatalf("accepted %q", address)
		}
	}
	downloader := NewPNGDownloader()
	var missingContext context.Context
	if _, err := downloader.Download(missingContext, RenderedImage{address: "https://images.example/x"}); err == nil {
		t.Fatal("nil context accepted")
	}
}

func TestPNGDownloadPreservesSafeFailureCauses(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("transport failed for https://images.example/x?signature=private-secret")} {
		downloader := NewPNGDownloader()
		downloader.http.Transport = downloadRoundTrip(func(*http.Request) (*http.Response, error) { return nil, cause })
		_, err := downloader.Download(context.Background(), RenderedImage{address: "https://images.example/x?signature=private-secret"})
		if !errors.Is(err, cause) || strings.Contains(err.Error(), "private-secret") {
			t.Fatalf("error=%v", err)
		}
	}
	original := errors.New("body read failure")
	downloader := NewPNGDownloader()
	downloader.http.Transport = downloadRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(downloadErrorReader{cause: original})}, nil
	})
	if _, err := downloader.Download(context.Background(), RenderedImage{address: "https://images.example/x"}); !errors.Is(err, original) {
		t.Fatalf("read failure=%v", err)
	}
}

type downloadErrorReader struct{ cause error }

func (reader downloadErrorReader) Read([]byte) (int, error) { return 0, reader.cause }

func TestPNGDownloadRejectsOversizedPixelHeaderBeforeDecode(t *testing.T) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	binary.BigEndian.PutUint32(data[16:20], 8001)
	binary.BigEndian.PutUint32(data[20:24], 4000)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	downloader := NewPNGDownloader()
	downloader.http.Transport = downloadRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	_, err := downloader.Download(context.Background(), RenderedImage{address: "https://images.example/x"})
	if err == nil || !strings.Contains(err.Error(), "32 million pixels") {
		t.Fatalf("pixel bound=%v", err)
	}
}
