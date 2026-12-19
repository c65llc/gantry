// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/c65llc/gantry/internal/figmaclient"
	"github.com/c65llc/gantry/internal/project"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeFigmaCredential = "recorded-fixture-token"

type recordedFigmaTransport struct{ target *url.URL }

func (transport recordedFigmaTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	forwarded := request.Clone(request.Context())
	forwarded.URL.Scheme = transport.target.Scheme
	forwarded.URL.Host = transport.target.Host
	return http.DefaultTransport.RoundTrip(forwarded)
}

func recordedFigmaClient(t *testing.T, handler http.HandlerFunc) *figmaclient.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	client, err := figmaclient.New(fakeFigmaCredential, recordedFigmaTransport{target})
	require.NoError(t, err)
	return client
}

type recordedPNG struct {
	data  []byte
	calls int
	err   error
}

func (p *recordedPNG) Download(context.Context, figmaclient.RenderedImage) ([]byte, error) {
	p.calls++
	return p.data, p.err
}

func TestAddFigmaEvidenceBatchesByFileAndRecordsPinnedProvenance(t *testing.T) {
	fsys := evidenceFS(t)
	var calls []string
	client := recordedFigmaClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, fakeFigmaCredential, r.Header.Get("X-Figma-Token"))
		calls = append(calls, r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/meta") {
			_, _ = fmt.Fprint(w, `{"file":{"version":"v-pinned"}}`)
			return
		}
		assert.Equal(t, "v-pinned", r.URL.Query().Get("version"))
		assert.Equal(t, "2", r.URL.Query().Get("scale"))
		assert.Equal(t, "png", r.URL.Query().Get("format"))
		assert.Equal(t, "true", r.URL.Query().Get("use_absolute_bounds"))
		switch r.URL.Path {
		case "/v1/images/FirstKey":
			assert.Equal(t, "1:2,3:4", r.URL.Query().Get("ids"))
			_, _ = fmt.Fprint(w, `{"images":{"1:2":"https://cdn.figma.com/a.png","3:4":"https://cdn.figma.com/b.png"}}`)
		case "/v1/images/OtherKey":
			assert.Equal(t, "7:8", r.URL.Query().Get("ids"))
			_, _ = fmt.Fprint(w, `{"images":{"7:8":"https://cdn.figma.com/c.png"}}`)
		default:
			t.Errorf("unexpected render request %s", r.URL.Path)
		}
	})
	downloader := &recordedPNG{data: tinyPNG(t)}
	options := figmaAddOptions{pass: "001", appearance: "dark", scale: 2, labels: []string{"one", "two", "again", "three"}}
	addresses := []string{"https://www.figma.com/design/FirstKey/Example?node-id=1-2", "@figma:FirstKey/3:4", "@figma:FirstKey/1:2", "@figma:OtherKey/7:8"}
	var out, errs bytes.Buffer
	require.Equal(t, ExitOK, addFigmaEvidence(context.Background(), fsys, client, downloader, addresses, options, &out, &errs), errs.String())
	require.Equal(t, []string{"/v1/files/FirstKey/meta", "/v1/images/FirstKey", "/v1/files/OtherKey/meta", "/v1/images/OtherKey"}, calls)
	require.Equal(t, 3, downloader.calls)
	require.NotContains(t, out.String()+errs.String(), fakeFigmaCredential)
	loaded, diags, err := project.Load(fsys)
	require.NoError(t, err)
	require.Empty(t, diags)
	require.Len(t, loaded.Manifest.Frames, 4)
	for _, frame := range loaded.Manifest.Frames {
		require.Equal(t, "figma", frame.Source)
		require.NotNil(t, frame.Figma)
		require.Equal(t, "v-pinned", frame.Figma.Version)
		require.Equal(t, 2.0, frame.Figma.Scale)
		require.Equal(t, "001", frame.Pass)
		require.Equal(t, "dark", frame.Appearance)
		require.Empty(t, frame.Platform)
		require.Empty(t, frame.Device)
		require.Empty(t, frame.Commit)
	}
}

func TestAddFigmaEvidenceRefusesRateLimitsAndMissingNodesWithoutWrites(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusOK} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			fsys := evidenceFS(t)
			before := maps.Clone(fsys)
			client := recordedFigmaClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/meta") {
					_, _ = fmt.Fprint(w, `{"file":{"version":"v"}}`)
					return
				}
				w.Header().Set("Retry-After", "17")
				w.WriteHeader(status)
				if status == http.StatusOK {
					_, _ = fmt.Fprint(w, `{"images":{"1:2":null}}`)
				} else {
					_, _ = io.WriteString(w, fakeFigmaCredential)
				}
			})
			downloader := &recordedPNG{data: tinyPNG(t)}
			var out, errs bytes.Buffer
			code := addFigmaEvidence(context.Background(), fsys, client, downloader, []string{"@figma:FirstKey/1:2"}, figmaAddOptions{pass: "001", scale: 2, labels: []string{"one"}}, &out, &errs)
			require.NotEqual(t, ExitOK, code)
			require.Equal(t, before, fsys)
			require.Zero(t, downloader.calls)
			require.NotContains(t, errs.String(), fakeFigmaCredential)
			if status == 429 {
				require.Contains(t, errs.String(), "17s")
			} else {
				require.Contains(t, errs.String(), "no rendered image")
			}
		})
	}
}

func TestEvidenceAddFigmaRequiresPerNodeLabelsPassAndFiniteScale(t *testing.T) {
	for _, arguments := range [][]string{
		{"evidence", "add-figma"},
		{"evidence", "add-figma", "--pass", "001", "@figma:FirstKey/1:2"},
		{"evidence", "add-figma", "--label", "one", "@figma:FirstKey/1:2"},
		{"evidence", "add-figma", "--pass", "001", "--label", "one", "--scale", "NaN", "@figma:FirstKey/1:2"},
	} {
		var out, errs bytes.Buffer
		require.Equal(t, ExitUsage, Run(arguments, nil, &out, &errs), errs.String())
	}
}

func TestEvidenceAddFigmaCLIValidatesCredentialAndSource(t *testing.T) {
	dir := t.TempDir()
	args := []string{"--dir", dir, "evidence", "add-figma", "--pass", "001", "--label", "one", "bad-source"}
	code, _, errs := run(args...)
	require.Equal(t, ExitUsage, code, errs)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gantry.yaml"), []byte(evidenceConfig), 0o600))
	t.Setenv("FIGMA_TOKEN", "")
	code, _, errs = run(args...)
	require.Equal(t, ExitUsage, code, errs)
	require.Contains(t, errs, "FIGMA_TOKEN")
	t.Setenv("FIGMA_TOKEN", fakeFigmaCredential)
	code, _, errs = run(append(args, "--scale", "nope")...)
	require.Equal(t, ExitUsage, code, errs)
	require.Contains(t, errs, "must be a number")
	code, _, errs = run(append(args, "--scale", "2")...)
	require.Equal(t, ExitFindings, code, errs)
	require.NotContains(t, errs, fakeFigmaCredential)
	require.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(manifestPath)))
}

func TestAddFigmaEvidenceReturnsFailuresFromEveryStage(t *testing.T) {
	address := []string{"@figma:FirstKey/1:2"}
	options := figmaAddOptions{pass: "001", scale: 2, labels: []string{"one"}}
	client := recordedFigmaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/meta") {
			_, _ = fmt.Fprint(w, `{"file":{"version":"v"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"images":{"1:2":"https://cdn.figma.com/a.png"}}`)
	})
	failedMetadata := recordedFigmaClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	fsys := evidenceFS(t)
	before := maps.Clone(fsys)
	downloader := &recordedPNG{data: tinyPNG(t)}
	left := 0
	for _, tc := range []struct {
		name       string
		fsys       project.WriteFS
		renderer   figmaRenderer
		downloader figmaDownloader
		options    figmaAddOptions
		want       int
		message    string
	}{
		{"invalid options", fsys, client, downloader, figmaAddOptions{}, ExitUsage, "--pass"},
		{"metadata", fsys, failedMetadata, downloader, options, ExitFindings, "FIGMA_TOKEN"},
		{"download", fsys, client, &recordedPNG{err: errors.New("download refused")}, options, ExitFindings, "download refused"},
		{"missing configuration", project.MemFS{}, client, downloader, options, ExitUsage, "gantry.yaml"},
		{"invalid configuration", project.MemFS{"gantry.yaml": []byte("[invalid")}, client, downloader, options, ExitFindings, "gantry.yaml"},
		{"invalid context", fsys, client, downloader, figmaAddOptions{pass: "missing", scale: 2, labels: []string{"one"}}, ExitFindings, "missing"},
		{"write error", failAfter{fsys, &left}, client, downloader, options, ExitUsage, "disk full"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errs bytes.Buffer
			require.Equal(t, tc.want, addFigmaEvidence(context.Background(), tc.fsys, tc.renderer, tc.downloader, address, tc.options, &out, &errs), errs.String())
			require.Contains(t, errs.String(), tc.message)
			require.Equal(t, before, fsys)
		})
	}
}

func TestFigmaRenderBatchRefusesAggregateBytesBeforeWriting(t *testing.T) {
	fsys := evidenceFS(t)
	before := maps.Clone(fsys)
	renderer := recordedFigmaClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/meta") {
			_, _ = fmt.Fprint(w, `{"file":{"version":"v"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"images":{"1:1":"https://cdn.figma.com/a.png","1:2":"https://cdn.figma.com/b.png","1:3":"https://cdn.figma.com/c.png","1:4":"https://cdn.figma.com/d.png","1:5":"https://cdn.figma.com/e.png"}}`)
	})
	addresses := []string{"@figma:FirstKey/1:1", "@figma:FirstKey/1:2", "@figma:FirstKey/1:3", "@figma:FirstKey/1:4", "@figma:FirstKey/1:5"}
	options := figmaAddOptions{pass: "001", scale: 2, labels: []string{"one", "two", "three", "four", "five"}}
	downloader := &recordedPNG{data: make([]byte, maxFigmaBatchBytes/4)}
	var out, errs bytes.Buffer
	require.Equal(t, ExitFindings, addFigmaEvidence(context.Background(), fsys, renderer, downloader, addresses, options, &out, &errs))
	require.Contains(t, errs.String(), "exceeds 128 MiB")
	require.Equal(t, before, fsys)
}
