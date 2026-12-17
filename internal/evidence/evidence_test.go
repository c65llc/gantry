// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package evidence

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/records"
)

const goodOID = "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"

func pointerText(oid string, size string) string {
	return "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize " + size + "\n"
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtForMIME(t *testing.T) {
	for mime, want := range map[string]string{
		"image/png":  "png",
		"image/jpeg": "jpg",
		"image/gif":  "gif",
		"image/webp": "webp",
		"video/mp4":  "mp4",
		"text/plain": "bin",
		"":           "bin",
	} {
		if got := ExtForMIME(mime); got != want {
			t.Errorf("ExtForMIME(%q) = %q, want %q", mime, got, want)
		}
	}
}

func TestBlobPath(t *testing.T) {
	f := records.Frame{SHA256: goodOID, MIME: "image/png"}
	want := "docs/design/evidence/blobs/ab/" + goodOID + ".png"
	if got := BlobPath("docs/design", f); got != want {
		t.Errorf("BlobPath = %q, want %q", got, want)
	}
}

func TestBlobPathUnknownMIME(t *testing.T) {
	f := records.Frame{SHA256: goodOID, MIME: "application/x-weird"}
	want := "c/evidence/blobs/ab/" + goodOID + ".bin"
	if got := BlobPath("c", f); got != want {
		t.Errorf("BlobPath = %q, want %q", got, want)
	}
}

func TestParsePointer(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"valid", pointerText(goodOID, "1234"), true},
		{"uppercase hex", pointerText(strings.ToUpper(goodOID), "1234"), false},
		{"63 hex", pointerText(goodOID[:63], "1234"), false},
		{"non-hex", pointerText(strings.Repeat("g", 64), "1234"), false},
		{"missing size", "version https://git-lfs.github.com/spec/v1\noid sha256:" + goodOID + "\n", false},
		{"non-numeric size", pointerText(goodOID, "big"), false},
		{"wrong version", "version https://git-lfs.github.com/spec/v2\noid sha256:" + goodOID + "\nsize 1\n", false},
		{"missing oid", "version https://git-lfs.github.com/spec/v1\nsize 1\n", false},
		{"over 1024 bytes", pointerText(goodOID, "1234") + strings.Repeat("x", HeadSize), false},
		{"empty", "", false},
		{"ext line", "version https://git-lfs.github.com/spec/v1\next-0-foo sha256:" + strings.Repeat("c", 64) + "\noid sha256:" + goodOID + "\nsize 1234\n", true},
		{"size before oid", "version https://git-lfs.github.com/spec/v1\nsize 1234\noid sha256:" + goodOID + "\n", true},
		{"no trailing newline", strings.TrimSuffix(pointerText(goodOID, "1234"), "\n"), true},
		{"CRLF", strings.ReplaceAll(pointerText(goodOID, "1234"), "\n", "\r\n"), true},
		{"second oid", pointerText(goodOID, "1234") + "oid sha256:" + goodOID + "\n", false},
		{"second size", pointerText(goodOID, "1234") + "size 1234\n", false},
		{"plus sign on size", pointerText(goodOID, "+1234"), false},
		{"negative size", pointerText(goodOID, "-1"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := ParsePointer([]byte(tc.in))
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if ok && (p.OID != goodOID || p.Size != 1234) {
				t.Errorf("pointer = %+v", p)
			}
		})
	}
}

func TestInspect(t *testing.T) {
	fsys := project.MemFS{
		"ptr.png":  []byte(pointerText(goodOID, "99")),
		"real.png": tinyPNG(t),
	}
	st, p, err := Inspect(fsys, "gone.png")
	if err != nil || st != Missing {
		t.Errorf("missing: %v %v", st, err)
	}
	st, p, err = Inspect(fsys, "ptr.png")
	if err != nil || st != NotPulled || p.OID != goodOID || p.Size != 99 {
		t.Errorf("pointer: %v %+v %v", st, p, err)
	}
	st, _, err = Inspect(fsys, "real.png")
	if err != nil || st != Pulled {
		t.Errorf("pulled: %v %v", st, err)
	}
}

func TestStateTinyRealFileIsPulled(t *testing.T) {
	b := tinyPNG(t)
	if len(b) != 75 {
		t.Fatalf("tiny PNG is %d bytes, want 75", len(b))
	}
	st, _, err := Inspect(project.MemFS{"t.png": b}, "t.png")
	if err != nil || st != Pulled {
		t.Errorf("state = %v, err = %v", st, err)
	}
}

type errFS struct{ err error }

func (e errFS) Open(string) (fs.File, error) { return nil, e.err }

func TestInspectError(t *testing.T) {
	boom := errors.New("boom")
	if _, _, err := Inspect(errFS{boom}, "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestInspectReadError(t *testing.T) {
	boom := errors.New("read boom")
	fsys := fstest.MapFS{"x": &fstest.MapFile{Data: []byte("data")}}
	if _, _, err := Inspect(readErrFS{fsys, boom}, "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

type readErrFS struct {
	fs.FS
	err error
}

func (r readErrFS) Open(name string) (fs.File, error) {
	f, err := r.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return badFile{f, r.err}, nil
}

type badFile struct {
	fs.File
	err error
}

func (b badFile) Read([]byte) (int, error) { return 0, b.err }

func TestHash(t *testing.T) {
	sha, n, err := Hash(strings.NewReader("abc"))
	if err != nil || n != 3 || sha != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("Hash = %q %d %v", sha, n, err)
	}
}

func TestHashError(t *testing.T) {
	boom := errors.New("boom")
	if _, _, err := Hash(badFile{err: boom}); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestPointerMismatches(t *testing.T) {
	p := Pointer{OID: "aa", Size: 3}
	if got := p.Mismatches("aa", 3); len(got) != 0 {
		t.Errorf("agreeing pointer: %v", got)
	}
	if got := p.Mismatches("bb", 4); len(got) != 2 {
		t.Errorf("both differ: %v", got)
	}
	if got := p.Mismatches("bb", 3); len(got) != 1 || !strings.Contains(got[0], "oid aa") {
		t.Errorf("oid differs: %v", got)
	}
	if got := p.Mismatches("aa", 4); len(got) != 1 || !strings.Contains(got[0], "size 3") {
		t.Errorf("size differs: %v", got)
	}
}

func TestNotPulledMessage(t *testing.T) {
	if got, want := NotPulledMessage([]string{"a"}), "1 frame not pulled: a; run gantry evidence pull"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	var ids []string
	for _, c := range "abcdefghijkl" {
		ids = append(ids, string(c))
	}
	want := "12 frames not pulled: a, b, c, d, e, f, g, h, i, j, …and 2 more; run gantry evidence pull"
	if got := NotPulledMessage(ids); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLFSTracked(t *testing.T) {
	const blob = "docs/design/evidence/blobs/ab/abcd.jpg"
	lfs := "docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text\n"
	for name, tc := range map[string]struct {
		attrs string
		want  bool
	}{
		"directory":      {lfs, true},
		"base name":      {"*.jpg filter=lfs\n", true},
		"wrong ext":      {"*.png filter=lfs\n", false},
		"hex":            {"docs/design/evidence/blobs/[0-9a-f][0-9a-f]/** filter=lfs\n", true},
		"anchored":       {"/docs/design/evidence/blobs/** filter=lfs\n", true},
		"unset":          {lfs + "*.jpg -filter\n", false},
		"reset":          {lfs + "*.jpg !filter\n", false},
		"bare filter":    {lfs + "*.jpg filter\n", false},
		"other filter":   {lfs + "*.jpg filter=crypt\n", false},
		"set again":      {lfs + "*.jpg filter\n*.jpg filter=lfs\n", true},
		"macro use":      {"[attr]lfs filter=lfs\n" + "docs/** lfs\n", false},
		"comment, blank": {"# x\n\n" + lfs, true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := LFSTracked(tc.attrs, blob); got != tc.want {
				t.Errorf("LFSTracked = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBlobMissingMessage(t *testing.T) {
	if got, want := BlobMissingMessage("a", "p/x.png"), "frame a has no file, real or LFS pointer, at p/x.png"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKindOfShouldDefaultToFrame(t *testing.T) {
	if got := KindOf(records.Frame{}); got != KindFrame {
		t.Errorf("KindOf(no kind) = %q, want frame", got)
	}
	if got := KindOf(records.Frame{Kind: KindTrace}); got != KindTrace {
		t.Errorf("KindOf(trace) = %q", got)
	}
}
