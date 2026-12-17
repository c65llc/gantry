// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package evidence

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/c65llc/gantry/internal/records"
)

var update = flag.Bool("update", false, "rewrite web/app/test/fixtures/blob-paths.json")

// blobPathCase is one BlobPath call and its answer, as web/app's
// evidence.test.ts reads them to keep its blobPath equal to this one. For
// a sha256 that is not 64 lowercase hex digits the app throws instead;
// those cases record what BlobPath itself would build (a ".." one leaves
// the blob store), which is why the app refuses them.
type blobPathCase struct {
	Content string `json:"content"`
	SHA256  string `json:"sha256"`
	MIME    string `json:"mime"`
	Kind    string `json:"kind,omitempty"`
	Path    string `json:"path"`
}

// TestBlobPathGolden writes BlobPath's answers for every MIME type and edge
// to web/app/test/fixtures/blob-paths.json under -update, and otherwise
// checks the fixture still holds them.
func TestBlobPathGolden(t *testing.T) {
	const oid = "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
	inputs := []struct{ content, sha, mime, kind string }{
		{"docs/design", oid, "image/png", ""},
		{"docs/design", oid, "image/jpeg", ""},
		{"docs/design", oid, "image/gif", ""},
		{"docs/design", oid, "image/webp", ""},
		{"docs/design", oid, "video/mp4", ""},
		{"docs/design", oid, "image/svg+xml", ""},
		{"docs/design", oid, "", ""},
		{"docs/design", oid, "application/json", ""},
		{"docs/design", oid, "video/webm", ""},
		{"docs/design", oid, "video/webm", "frame"},
		{"docs/design", oid, "video/webm", "clip"},
		{"docs/design", oid, "video/mp4", "clip"},
		{"docs/design", oid, "image/gif", "clip"},
		{"docs/design", oid, "application/json", "trace"},
		{"kb", oid, "image/png", ""},
		{".", oid, "image/png", ""},
		{"docs/design/", oid, "image/png", ""},
		{"docs/design", "ab", "image/png", ""},
		{"docs/design", "a", "image/png", ""},
		{"docs/design", "", "image/png", ""},
		// Not hashes: the app refuses these rather than build a path from them.
		{"docs/design", "../../../../outside", "image/png", ""},
		{"docs/design", "AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12AB12", "image/png", ""},
		{"docs/design", "ab12/../../../../../../../../../../../../../../../../../../../xx", "image/png", ""},
	}
	cases := make([]blobPathCase, 0, len(inputs))
	for _, in := range inputs {
		cases = append(cases, blobPathCase{in.content, in.sha, in.mime, in.kind, BlobPath(in.content, records.Frame{SHA256: in.sha, MIME: in.mime, Kind: in.kind})})
	}
	enc, err := json.MarshalIndent(cases, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	enc = append(enc, '\n')
	golden := filepath.Join("..", "..", "web", "app", "test", "fixtures", "blob-paths.json")
	if *update {
		if err := os.WriteFile(golden, enc, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) //nolint:gosec // G304: a fixture in the repository
	if err != nil {
		t.Fatalf("%v: run go test ./internal/evidence -run TestBlobPathGolden -update", err)
	}
	if string(want) != string(enc) {
		t.Errorf("web/app/test/fixtures/blob-paths.json is stale: run go test ./internal/evidence -run TestBlobPathGolden -update")
	}
}
