// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "github.com/c65llc/gantry/core" //nolint:revive // the tests read as core's own
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/records"
)

const evManifest = "docs/design/evidence/manifest.yaml"

// pngOf is a w by h PNG whose pixels vary, so that it does not compress
// below evidence.HeadSize when it is large.
func pngOf(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	x := uint32(1)
	for i := range w * h {
		x = x*1664525 + 1013904223                                                                    // an LCG: noise, which does not compress
		img.Set(i%w, i/w, color.RGBA{R: uint8(x >> 24), G: uint8(x >> 16), B: uint8(x >> 8), A: 255}) //nolint:gosec // G115: keeps the low byte on purpose
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.String()
}

// evBlob is one frame of an evidence project: its manifest entry and the
// file at its blob path, "" for none.
type evBlob struct {
	id, sha, pass string
	size          int64
	file          string
}

func (b evBlob) path() string {
	return evidence.BlobPath("docs/design", records.Frame{SHA256: b.sha, MIME: "image/png"})
}

func realBlob(t *testing.T, id, data string) evBlob {
	t.Helper()
	sha, n, err := evidence.Hash(strings.NewReader(data))
	require.NoError(t, err)
	return evBlob{id: id, sha: sha, size: n, file: data}
}

func pointerBlob(id string, n int, size int64) evBlob {
	sha := fmt.Sprintf("%064x", n+1)
	return evBlob{id: id, sha: sha, size: size,
		file: fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", sha, size)}
}

// withEvidence adds a manifest of blobs and their files to f.
func withEvidence(f Files, blobs ...evBlob) Files {
	var m strings.Builder
	m.WriteString("frames:\n")
	for _, b := range blobs {
		fmt.Fprintf(&m, "  - id: %s\n    sha256: %q\n    bytes: %d\n    mime: image/png\n", b.id, b.sha, b.size)
		if b.pass != "" {
			fmt.Fprintf(&m, "    pass: %q\n", b.pass)
		}
		if b.file != "" {
			f[b.path()] = b.file
		}
	}
	f[evManifest] = m.String()
	return f
}

func TestScopeHeads(t *testing.T) {
	a, b := pointerBlob("a", 0, 10), pointerBlob("b", 1, 10)
	gone := pointerBlob("gone", 2, 10)
	listing := Files{
		"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n",
		evManifest: fmt.Sprintf("frames:\n  - {id: b, sha256: %q, bytes: 10, mime: image/png}\n"+
			"  - {id: a, sha256: %q, bytes: 10, mime: image/png}\n  - {id: gone, sha256: %q, bytes: 10, mime: image/png}\n",
			b.sha, a.sha, gone.sha),
		a.path(): "",
		b.path(): "",
		"docs/design/evidence/blobs/ff/stray.png": "",
	}
	res, err := Scope(listing)
	require.NoError(t, err)
	assert.Equal(t, []string{a.path(), b.path()}, res.Heads, "the manifest's blobs that are present, sorted")
	assert.Equal(t, []string{evManifest, "gantry.yaml"}, res.Read, "Read never holds a blob")
}

func TestScopeHeadsEmpty(t *testing.T) {
	for name, listing := range map[string]Files{
		"no manifest":       {"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n"},
		"broken manifest":   {"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n", evManifest: "frames: [\n"},
		"broken config":     {"gantry.yaml": "version: [\n", evManifest: "frames: []\n"},
		"invalid content":   {"gantry.yaml": "version: 1\ncontent: ../x\nplatforms:\n  web: {}\n"},
		"manifest unlisted": {"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n", "docs/design/evidence/blobs/ab/x.png": ""},
	} {
		res, err := Scope(listing)
		require.NoError(t, err, name)
		assert.NotNil(t, res.Heads, name)
		assert.Empty(t, res.Heads, name)
	}
}

func TestScopeHeadsSharedBlob(t *testing.T) {
	a := pointerBlob("a", 0, 10)
	listing := withEvidence(Files{"gantry.yaml": "version: 1\nplatforms:\n  web: {}\n"}, a, evBlob{id: "a-again", sha: a.sha, size: 10})
	res, err := Scope(listing)
	require.NoError(t, err)
	assert.Equal(t, []string{a.path()}, res.Heads, "two labels of one image share one blob")
}

func TestModelFrameState(t *testing.T) {
	f := withEvidence(minimalFiles(t),
		realBlob(t, "f-pulled", pngOf(t, 1, 1)),
		pointerBlob("f-pointer", 0, 99),
		evBlob{id: "f-missing", sha: strings.Repeat("ab", 32), size: 3})
	m, err := Model(f)
	require.NoError(t, err)
	states := map[string]string{}
	for _, fr := range m.Frames {
		states[fr.ID] = fr.State
	}
	assert.Equal(t, map[string]string{"f-pulled": "pulled", "f-pointer": "pointer", "f-missing": "missing"}, states)
}

// TestEvidenceMatchesCLI writes a project with frames in every state to
// disk and checks core, given only what a host reads (Scope's Read plus
// each Heads file cut to evidence.HeadSize bytes), finds what
// `gantry lint --json` finds on the evidence rung, and that Model gives
// each frame the state written.
func TestEvidenceMatchesCLI(t *testing.T) {
	big := pngOf(t, 64, 64)
	require.Greater(t, len(big), evidence.HeadSize, "the large frame is cut, so the test proves a head is enough")
	swapped := pointerBlob("f-swapped", 5, 99)
	swapped.file = strings.Replace(swapped.file, swapped.sha, strings.Repeat("e", 64), 1)
	tagged := pointerBlob("f-tagged", 6, 50)
	tagged.pass = "001"
	f := withEvidence(readTree(t, filepath.Join("..", "examples", "minimal")),
		realBlob(t, "f-big", big),
		realBlob(t, "f-tiny", pngOf(t, 1, 1)),
		pointerBlob("f-pointer", 0, 12345),
		swapped,
		tagged,
		evBlob{id: "f-missing", sha: strings.Repeat("ab", 32), size: 3})
	dir := writeTree(t, f)

	_, out := gantry(t, "--dir", dir, "lint", "--json")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)
	in := scoped(t, dir)
	assert.Len(t, in[realBlob(t, "f-big", big).path()], evidence.HeadSize, "the host passed a head")
	got, err := Lint(in, LintOptions{})
	require.NoError(t, err)

	evidenceRung := func(ds []diag.Diagnostic) []diag.Diagnostic {
		out := []diag.Diagnostic{}
		for _, d := range ds {
			if strings.HasPrefix(d.Rule, "evidence-") {
				out = append(out, d)
			}
		}
		return out
	}
	wantDs := evidenceRung(append(append(want.Errors, want.Warnings...), want.Infos...))
	diag.Sort(wantDs)
	gotDs := evidenceRung(got.Diagnostics)
	assert.Equal(t, wantDs, gotDs)
	rules := map[string]int{}
	for _, d := range gotDs {
		rules[d.Rule]++
	}
	assert.Equal(t, map[string]int{
		"evidence-blob-missing": 1, "evidence-hash-mismatch": 1, "evidence-unreferenced": 5, "evidence-not-pulled": 1,
	}, rules, "not vacuous")

	var wantRows, gotRows []diag.TallyRow
	for _, r := range want.Tally {
		if r.Rung == diag.RungEvidence {
			wantRows = append(wantRows, r)
		}
	}
	for _, r := range got.Tally {
		if r.Rung == diag.RungEvidence {
			gotRows = append(gotRows, r)
		}
	}
	assert.Len(t, gotRows, 5)
	assert.Equal(t, wantRows, gotRows)

	m, err := Model(in)
	require.NoError(t, err)
	states := map[string]string{}
	for _, fr := range m.Frames {
		states[fr.ID] = fr.State
	}
	assert.Equal(t, map[string]string{
		"f-big": "pulled", "f-tiny": "pulled", "f-pointer": "pointer", "f-swapped": "pointer", "f-tagged": "pointer", "f-missing": "missing",
	}, states)
}

// TestEvidenceTwoStepScopeOtherContent follows the documented two-step
// scope on a project whose content directory is not docs/design: the host
// learns where the manifest is from the first call, so core still finds
// what the CLI finds.
func TestEvidenceTwoStepScopeOtherContent(t *testing.T) {
	ptr := pointerBlob("f-pointer", 0, 99)
	gone := pointerBlob("f-gone", 1, 99)
	kb := func(b evBlob) string {
		return evidence.BlobPath("kb", records.Frame{SHA256: b.sha, MIME: "image/png"})
	}
	f := Files{
		"gantry.yaml":    "version: 1\ncontent: kb\nplatforms:\n  web: {}\n",
		".gitattributes": "kb/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n",
		"kb/evidence/manifest.yaml": fmt.Sprintf("frames:\n  - {id: f-gone, sha256: %q, bytes: 99, mime: image/png}\n"+
			"  - {id: f-pointer, sha256: %q, bytes: 99, mime: image/png}\n", gone.sha, ptr.sha),
		kb(ptr): ptr.file,
	}
	dir := writeTree(t, f)
	_, out := gantry(t, "--dir", dir, "lint", "--json")
	var want cliReport
	require.NoError(t, json.Unmarshal([]byte(out), &want), out)

	in := scoped(t, dir)
	assert.Contains(t, in, kb(ptr), "the second scope named the pointer's blob")
	got, err := Lint(in, LintOptions{})
	require.NoError(t, err)
	var wantRules, gotRules []string
	for _, d := range append(append(want.Errors, want.Warnings...), want.Infos...) {
		if strings.HasPrefix(d.Rule, "evidence-") {
			wantRules = append(wantRules, d.Rule+" "+d.Message)
		}
	}
	for _, d := range got.Diagnostics {
		if strings.HasPrefix(d.Rule, "evidence-") {
			gotRules = append(gotRules, d.Rule+" "+d.Message)
		}
	}
	assert.ElementsMatch(t, wantRules, gotRules)
	assert.Len(t, gotRules, 4, "blob-missing, not-pulled and two unreferenced")
}
