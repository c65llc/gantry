// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const (
	manifestFile = "docs/design/evidence/manifest.yaml"
	lfsLine      = "docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n"
)

// tinyPNG is a real 1x1 PNG, small enough that only its content says it is
// no pointer.
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	return buf.Bytes()
}

// shaOf is the hex SHA-256 of b.
func shaOf(t *testing.T, b []byte) string {
	t.Helper()
	sha, _, err := evidence.Hash(bytes.NewReader(b))
	require.NoError(t, err)
	return sha
}

// pointerFor is the LFS pointer text of an object with oid and size.
func pointerFor(oid string, size int64) []byte {
	return fmt.Appendf(nil, "version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", oid, size)
}

// evFrame is one manifest entry and the blob to write for it; a nil blob
// writes none.
type evFrame struct {
	id, sha, pass string
	mime          string // "" is image/png
	bytes         int64
	blob          []byte
}

// blobPath is where f's blob lives in the docs/design content directory.
func (f evFrame) blobPath() string {
	return evidence.BlobPath("docs/design", records.Frame{SHA256: f.sha, MIME: f.mimeOrPNG()})
}

func (f evFrame) mimeOrPNG() string {
	if f.mime == "" {
		return "image/png"
	}
	return f.mime
}

// evFS is the clean project with a manifest of frames, each frame's blob,
// and a .gitattributes of attrs ("" writes none). Every frame is cited by
// defect D-1 unless its pass is set or its id starts with "loose".
func evFS(attrs string, frames ...evFrame) project.MemFS {
	m := clean()
	var manifest strings.Builder
	manifest.WriteString("frames:\n")
	var cited []string
	for _, f := range frames {
		fmt.Fprintf(&manifest, "  - {id: %s, sha256: \"%s\", bytes: %d, mime: %s", f.id, f.sha, f.bytes, f.mimeOrPNG())
		if f.pass != "" {
			fmt.Fprintf(&manifest, ", pass: %q", f.pass)
		}
		manifest.WriteString("}\n")
		if f.blob != nil {
			m[f.blobPath()] = f.blob
		}
		if f.pass == "" && !strings.HasPrefix(f.id, "loose") {
			cited = append(cited, f.id)
		}
	}
	m[manifestFile] = []byte(manifest.String())
	if len(cited) > 0 {
		m["docs/design/defects/D-1.md"] = []byte("---\nid: D-1\ntitle: T\nclass: unseen\nstatus: open\nrulings: [tab-bar]\nframes: [" +
			strings.Join(cited, ", ") + "]\n---\n")
	}
	if attrs != "" {
		m[".gitattributes"] = []byte(attrs)
	}
	return m
}

// pulled is a frame whose blob is the real file.
func pulled(t *testing.T, id string) evFrame {
	b := tinyPNG(t)
	return evFrame{id: id, sha: shaOf(t, b), bytes: int64(len(b)), blob: b}
}

// pointer is a frame whose blob is a well-formed LFS pointer to it.
func pointer(id string, n int) evFrame {
	sha := fmt.Sprintf("%064x", n+1)
	return evFrame{id: id, sha: sha, bytes: 99, blob: pointerFor(sha, 99)}
}

func TestEvidenceCleanFrames(t *testing.T) {
	res := lintFS(t, evFS(lfsLine, pulled(t, "f-pulled"), pointer("f-pointer", 0)))
	for _, id := range []string{"evidence-blob-missing", "evidence-hash-mismatch", "evidence-not-lfs", "evidence-unreferenced"} {
		assert.Empty(t, only(res, id), id)
		assert.Empty(t, row(t, res, id).Skipped, id)
	}
}

func TestEvidenceBlobMissing(t *testing.T) {
	gone := pointer("f-gone", 3)
	gone.blob = nil
	res := lintFS(t, evFS(lfsLine, pulled(t, "f-pulled"), gone))
	got := only(res, "evidence-blob-missing")
	require.Len(t, got, 1)
	assert.Equal(t, manifestFile, got[0].File)
	assert.Equal(t, "frames[1]", got[0].Path)
	assert.Equal(t, 3, got[0].Line)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Contains(t, got[0].Message, "f-gone")
	assert.Contains(t, got[0].Message, gone.blobPath())
	assert.Empty(t, only(res, "evidence-hash-mismatch"), "a missing blob has no pointer to compare")
	assert.Empty(t, only(res, "evidence-not-pulled"), "missing is not pointer")
}

func TestEvidenceHashMismatchOID(t *testing.T) {
	f := pointer("f-swapped", 0)
	other := strings.Repeat("e", 64)
	f.blob = pointerFor(other, 99)
	res := lintFS(t, evFS(lfsLine, f))
	got := only(res, "evidence-hash-mismatch")
	require.Len(t, got, 1)
	assert.Equal(t, manifestFile, got[0].File)
	assert.Equal(t, "frames[0]", got[0].Path)
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Contains(t, got[0].Message, "f-swapped")
	assert.Contains(t, got[0].Message, other)
	assert.Contains(t, got[0].Message, f.sha)
	assert.Empty(t, only(res, "evidence-blob-missing"))
	assert.Len(t, only(res, "evidence-not-pulled"), 1, "its state is still pointer")
}

func TestEvidenceHashMismatchSize(t *testing.T) {
	f := pointer("f-resized", 0)
	f.blob = pointerFor(f.sha, 1234)
	res := lintFS(t, evFS(lfsLine, f))
	got := only(res, "evidence-hash-mismatch")
	require.Len(t, got, 1)
	assert.Equal(t, "frames[0]", got[0].Path)
	assert.Contains(t, got[0].Message, "f-resized")
	assert.Contains(t, got[0].Message, "1234")
	assert.Contains(t, got[0].Message, "99")
	assert.NotContains(t, got[0].Message, "oid", "the oid matches")
}

func TestEvidenceHashMismatchBoth(t *testing.T) {
	f := pointer("f-both", 0)
	other := strings.Repeat("e", 64)
	f.blob = pointerFor(other, 1234)
	got := only(lintFS(t, evFS(lfsLine, f)), "evidence-hash-mismatch")
	require.Len(t, got, 1, "one finding per frame")
	assert.Contains(t, got[0].Message, other)
	assert.Contains(t, got[0].Message, "1234")
}

func TestEvidencePulledFileIsNotHashed(t *testing.T) {
	f := pulled(t, "f-pulled")
	f.sha = strings.Repeat("d", 64) // the real file's hash differs; only evidence verify sees that
	res := lintFS(t, evFS(lfsLine, f))
	assert.Empty(t, only(res, "evidence-hash-mismatch"))
	assert.Zero(t, row(t, res, "evidence-hash-mismatch").Examined, "no pointer was compared")
}

func TestEvidenceNotLFSWithoutGitattributes(t *testing.T) {
	res := lintFS(t, evFS("", pointer("f-1", 0)))
	got := only(res, "evidence-not-lfs")
	require.Len(t, got, 1)
	assert.Equal(t, manifestFile, got[0].File)
	assert.Empty(t, got[0].Path, "the finding is about the project, not one frame")
	assert.Equal(t, diag.Error, got[0].Severity)
	assert.Contains(t, got[0].Message, ".gitattributes")
	assert.Contains(t, got[0].Message, "git lfs track \"docs/design/evidence/blobs/**\"")
	assert.Contains(t, got[0].Message, "from the project directory")
}

// A project that commits its blobs as regular git objects says so with
// evidence.store.backend: git, and evidence-not-lfs examines nothing.
func TestEvidenceNotLFSSkipsTheGitBackend(t *testing.T) {
	fsys := evFS("", pointer("f-1", 0))
	fsys["gantry.yaml"] = []byte(cleanConfig + "evidence:\n  store:\n    backend: git\n")
	res := lintFS(t, fsys)
	assert.Empty(t, only(res, "evidence-not-lfs"))
	assert.Zero(t, row(t, res, "evidence-not-lfs").Examined)
	assert.Empty(t, only(res, "config-invalid"))
}

func TestEvidenceBackendIsLFSOrGit(t *testing.T) {
	fsys := clean()
	fsys["gantry.yaml"] = []byte(cleanConfig + "evidence:\n  store:\n    backend: s3\n")
	assert.NotEmpty(t, only(lintFS(t, fsys), "config-invalid"))
}

func TestEvidenceNotLFSLineDoesNotMatch(t *testing.T) {
	for name, attrs := range map[string]string{
		"other directory":  "assets/** filter=lfs diff=lfs merge=lfs -text\n",
		"no filter":        "docs/design/evidence/blobs/** -text\n",
		"another filter":   "docs/design/evidence/blobs/** filter=crypt\n",
		"unset afterwards": lfsLine + "docs/design/evidence/** -filter\n",
		"comment":          "# " + lfsLine,
		"bare filter":      lfsLine + "docs/design/evidence/blobs/** filter\n",
		"reset":            lfsLine + "docs/design/evidence/blobs/** !filter\n",
		"macro use":        "[attr]lfs filter=lfs diff=lfs merge=lfs -text\ndocs/design/evidence/blobs/** lfs\n",
	} {
		t.Run(name, func(t *testing.T) {
			got := only(lintFS(t, evFS(attrs, pointer("f-1", 0), pointer("f-2", 1))), "evidence-not-lfs")
			require.Len(t, got, 1, "one finding per project")
			assert.Equal(t, ".gitattributes", got[0].File)
			assert.Empty(t, got[0].Path)
			assert.Contains(t, got[0].Message, "docs/design/evidence/blobs")
		})
	}
}

func TestEvidenceNotLFSNamesTheFirstUntrackedBlob(t *testing.T) {
	png, jpg, mp4 := pointer("f-1", 0), pointer("f-2", 1), pointer("f-3", 2)
	jpg.mime, mp4.mime = "image/jpeg", "video/mp4"
	got := only(lintFS(t, evFS("*.png filter=lfs diff=lfs merge=lfs -text\n", png, jpg, mp4)), "evidence-not-lfs")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, jpg.blobPath(), "the first untracked blob, by name")
	assert.Contains(t, got[0].Message, "and 1 more")
	assert.NotContains(t, got[0].Message, png.blobPath())

	got = only(lintFS(t, evFS("*.png filter=lfs\n", png, jpg)), "evidence-not-lfs")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, jpg.blobPath())
	assert.NotContains(t, got[0].Message, "more")
}

func TestEvidenceNotLFSHexPatternPasses(t *testing.T) {
	jpg := pointer("f-1", 0)
	jpg.mime = "image/jpeg"
	attrs := "docs/design/evidence/blobs/[0-9a-f][0-9a-f]/** filter=lfs diff=lfs merge=lfs -text\n"
	assert.Empty(t, only(lintFS(t, evFS(attrs, jpg, pointer("f-2", 1))), "evidence-not-lfs"))
}

func TestEvidenceNotLFSLineMatches(t *testing.T) {
	for name, attrs := range map[string]string{
		"blob directory": "*.md text\n" + lfsLine,
		"leading slash":  "/docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n",
		"by extension":   "*.png filter=lfs diff=lfs merge=lfs -text\n",
		"whole tree":     "**/evidence/blobs/**/*.png filter=lfs\n",
		"CRLF":           strings.ReplaceAll(lfsLine, "\n", "\r\n"),
		"blank lines":    "\n   \n" + lfsLine,
	} {
		t.Run(name, func(t *testing.T) {
			res := lintFS(t, evFS(attrs, pointer("f-1", 0)))
			assert.Empty(t, only(res, "evidence-not-lfs"))
			assert.Equal(t, 1, row(t, res, "evidence-not-lfs").Examined)
		})
	}
}

func TestEvidenceNotLFSNoFrames(t *testing.T) {
	res := lintFS(t, clean())
	assert.Empty(t, only(res, "evidence-not-lfs"), "a project with no frames stores no blobs")
	assert.Zero(t, row(t, res, "evidence-not-lfs").Examined)
	assert.Empty(t, row(t, res, "evidence-not-lfs").Skipped)
}

// unreadableFS is fsys with every read of name failing.
type unreadableFS struct {
	project.MemFS
	name string
}

var errUnreadable = errors.New("permission denied")

func (u unreadableFS) Open(name string) (fs.File, error) {
	if name == u.name {
		return nil, errUnreadable
	}
	return u.MemFS.Open(name)
}

func TestEvidenceNotLFSUnreadableGitattributes(t *testing.T) {
	p, ds := load(t, evFS(lfsLine, pointer("f-1", 0)))
	p.FS = unreadableFS{p.FS.(project.MemFS), ".gitattributes"}
	got := only(Run(p, ds, Options{}), "evidence-not-lfs")
	require.Len(t, got, 1)
	assert.Equal(t, ".gitattributes", got[0].File)
	assert.Contains(t, got[0].Message, "permission denied")
}

func TestEvidenceBlobUnreadable(t *testing.T) {
	f := pointer("f-1", 0)
	p, ds := load(t, evFS(lfsLine, f))
	p.FS = unreadableFS{p.FS.(project.MemFS), f.blobPath()}
	got := only(Run(p, ds, Options{}), "evidence-blob-missing")
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "f-1")
	assert.Contains(t, got[0].Message, "permission denied")
}

func TestEvidenceUnreferenced(t *testing.T) {
	loose := pointer("loose-frame", 0)
	tagged := pointer("loose-but-tagged", 1)
	tagged.pass = "037"
	cited := pointer("f-cited", 2)
	res := lintFS(t, evFS(lfsLine, cited, tagged, loose))
	got := only(res, "evidence-unreferenced")
	require.Len(t, got, 1, "the cited and the tagged frame are referenced")
	assert.Equal(t, manifestFile, got[0].File)
	assert.Equal(t, "frames[2]", got[0].Path)
	assert.Equal(t, diag.Warn, got[0].Severity)
	assert.Contains(t, got[0].Message, "loose-frame")
	assert.Equal(t, 3, row(t, res, "evidence-unreferenced").Examined)
}

func TestEvidenceReferencedByAmendmentAndRef(t *testing.T) {
	fsys := evFS(lfsLine, pointer("loose-amended", 0), pointer("loose-mentioned", 1))
	fsys["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(cleanRuling, "---\nBody.",
		"amendments:\n  - {date: 2026-11-01, by: d, summary: s, change: none, replaces: none, evidence: [loose-amended]}\n---\nSee @evidence:loose-mentioned.", 1))
	res := lintFS(t, fsys)
	assert.Empty(t, only(res, "evidence-unreferenced"))
	assert.Empty(t, only(res, "frame-unresolved"))
	assert.Empty(t, only(res, "ref-unresolved"))
}

func TestEvidenceNotPulled(t *testing.T) {
	res := lintFS(t, evFS(lfsLine, pulled(t, "f-pulled"), pointer("f-pointer", 0)))
	got := only(res, "evidence-not-pulled")
	require.Len(t, got, 1)
	assert.Equal(t, manifestFile, got[0].File)
	assert.Equal(t, "frames", got[0].Path)
	assert.Equal(t, 1, got[0].Line)
	assert.Equal(t, diag.Info, got[0].Severity)
	assert.Equal(t, "1 frame not pulled: f-pointer; run gantry evidence pull", got[0].Message)
	assert.Equal(t, 1, res.Infos)
}

func TestEvidenceNotPulledListsNames(t *testing.T) {
	var frames []evFrame
	for i := range 12 {
		frames = append(frames, pointer(fmt.Sprintf("f-%02d", i), i))
	}
	res := lintFS(t, evFS(lfsLine, frames...))
	got := only(res, "evidence-not-pulled")
	require.Len(t, got, 1)
	assert.Equal(t, diag.Info, got[0].Severity)
	assert.Equal(t, "12 frames not pulled: f-00, f-01, f-02, f-03, f-04, f-05, f-06, f-07, f-08, f-09, …and 2 more; run gantry evidence pull",
		got[0].Message)
	assert.NotContains(t, got[0].Message, "f-10")
}

func TestEvidenceNotPulledNone(t *testing.T) {
	res := lintFS(t, evFS(lfsLine, pulled(t, "f-pulled")))
	assert.Empty(t, only(res, "evidence-not-pulled"), "every frame is pulled")
	assert.Equal(t, 1, row(t, res, "evidence-not-pulled").Examined)
}

func TestEvidenceRungExamined(t *testing.T) {
	gone := pointer("f-gone", 5)
	gone.blob = nil
	res := lintFS(t, evFS(lfsLine, pulled(t, "f-pulled"), pointer("f-p1", 0), pointer("f-p2", 1), gone))
	for id, want := range map[string]int{
		"evidence-blob-missing":  4,
		"evidence-hash-mismatch": 2, // the pointers: a pulled file is not hashed, a missing one has nothing to compare
		"evidence-not-lfs":       1,
		"evidence-unreferenced":  4,
		"evidence-not-pulled":    4,
	} {
		r := row(t, res, id)
		assert.Equal(t, diag.RungEvidence, r.Rung, id)
		assert.Equal(t, want, r.Examined, id)
		assert.Empty(t, r.Skipped, id)
	}

	empty := lintFS(t, clean())
	for _, id := range []string{"evidence-blob-missing", "evidence-hash-mismatch", "evidence-not-lfs", "evidence-unreferenced", "evidence-not-pulled"} {
		assert.Zero(t, row(t, empty, id).Examined, id)
	}
}

func TestEvidenceRulesRegistered(t *testing.T) {
	kinds := map[string]bool{}
	for _, r := range Rules() {
		if r.Rung == diag.RungEvidence {
			kinds[r.ID] = r.Correctness
			assert.Empty(t, r.Skip, r.ID)
			assert.NotNil(t, r.Run, r.ID)
			assert.False(t, NeverBaselined(r.ID), r.ID)
		}
	}
	assert.Equal(t, map[string]bool{
		"evidence-blob-missing": true, "evidence-hash-mismatch": true, "evidence-not-lfs": true,
		"evidence-unreferenced": false, "evidence-not-pulled": false,
	}, kinds)
}

func TestEvidenceUnreferencedConfigurable(t *testing.T) {
	fsys := evFS(lfsLine, pointer("loose-frame", 0))
	fsys["gantry.yaml"] = []byte(cleanConfig + "lint:\n  rules:\n    evidence-unreferenced: off\n")
	res := lintFS(t, fsys)
	assert.Empty(t, only(res, "evidence-unreferenced"))
	assert.Equal(t, "off in lint.rules", row(t, res, "evidence-unreferenced").Skipped)
}

func TestFigmaEvidenceCanBeCitedWithoutCaptureDevice(t *testing.T) {
	files := evFS(lfsLine, pulled(t, "f-design"))
	files[manifestFile] = bytes.Replace(files[manifestFile], []byte("mime: image/png}"), []byte("mime: image/png, source: figma, figma: {file: ExampleKey, node: '1:2', version: '123', scale: 2}}"), 1)
	res := lintFS(t, files)
	assert.Empty(t, only(res, "schema-invalid"))
	assert.Empty(t, only(res, "frame-unresolved"))
	assert.Empty(t, only(res, "evidence-unreferenced"))
}
