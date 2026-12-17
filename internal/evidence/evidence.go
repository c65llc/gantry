// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package evidence holds the pure logic for evidence frames: where a blob
// lives, whether a file on disk is a real blob or a Git LFS pointer, and how
// to hash one. It reads through fs.FS and never touches the OS.
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/c65llc/gantry/internal/records"
)

// The ways a work tree has no HEAD commit to record a frame at. A host's
// head function returns them (internal/hostexec's Head does), and capture
// leaves the frames without a commit, with a warning. They live here, not in
// hostexec, so the pure capture package can match them without the OS.
var (
	// ErrNotWorkTree: the project is not inside a git work tree.
	ErrNotWorkTree = errors.New("not a git work tree")
	// ErrNoCommits: the work tree's HEAD names no commit yet.
	ErrNoCommits = errors.New("no commits yet")
)

// HeadSize is the most bytes lint reads from a blob. A Git LFS pointer is
// pointer-shaped only if it is smaller than this.
const HeadSize = 1024

const (
	pointerVersion = "version https://git-lfs.github.com/spec/v1"
	oidPrefix      = "oid sha256:"
	sizePrefix     = "size "
)

// ExtForMIME maps a frame's MIME type to its blob file extension. Anything
// outside the table is "bin".
func ExtForMIME(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "video/mp4":
		return "mp4"
	case "application/json":
		return "json"
	}
	return "bin"
}

// The kinds of evidence a manifest entry can be. An entry with no kind is
// a frame.
const (
	KindFrame = "frame" // a screenshot
	KindClip  = "clip"  // a recording of a transition, for people to watch
	KindTrace = "trace" // measured animation timings, for the motion gate
)

// Kinds are the evidence kinds, in the order help lists them.
var Kinds = []string{KindFrame, KindClip, KindTrace}

// KindOf is f's kind: its Kind, or frame when it has none.
func KindOf(f records.Frame) string {
	if f.Kind == "" {
		return KindFrame
	}
	return f.Kind
}

// ClipMIMEs are the media types a clip may be.
var ClipMIMEs = []string{"video/webm", "video/mp4", "image/gif"}

// blobExt is the extension of f's blob. A clip stores WebM as .webm; a
// frame that is WebM keeps the .bin it always had, so no manifest written
// before clips existed moves its blobs.
func blobExt(f records.Frame) string {
	if f.Kind == KindClip && f.MIME == "video/webm" {
		return "webm"
	}
	return ExtForMIME(f.MIME)
}

// BlobPath is the slash path of a frame's blob under the content directory,
// whatever its kind.
// Writers and readers both use it.
func BlobPath(content string, f records.Frame) string {
	sha := f.SHA256
	prefix := sha
	if len(prefix) > 2 {
		prefix = prefix[:2]
	}
	return path.Join(content, "evidence/blobs", prefix, sha+"."+blobExt(f))
}

// Pointer is the oid and size recorded in a Git LFS pointer file.
type Pointer struct {
	OID  string
	Size int64
}

// ParsePointer reports whether b is a well-formed Git LFS pointer smaller
// than HeadSize bytes, and returns its oid and size. The version line comes
// first; the other lines may come in any order, but oid and size each
// appear exactly once, and size is plain decimal digits. Lines may end in
// CRLF, as an editor on Windows writes them, and the last may lack its
// newline.
func ParsePointer(b []byte) (Pointer, bool) {
	if len(b) >= HeadSize {
		return Pointer{}, false
	}
	lines := strings.Split(string(b), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	if lines[0] != pointerVersion {
		return Pointer{}, false
	}
	var p Pointer
	var haveOID, haveSize bool
	for _, line := range lines[1:] {
		switch {
		case strings.HasPrefix(line, oidPrefix):
			oid := strings.TrimPrefix(line, oidPrefix)
			if haveOID || !isLowerHex64(oid) {
				return Pointer{}, false
			}
			p.OID, haveOID = oid, true
		case strings.HasPrefix(line, sizePrefix):
			digits := strings.TrimPrefix(line, sizePrefix)
			n, err := strconv.ParseInt(digits, 10, 64)
			if haveSize || err != nil || !isDigits(digits) {
				return Pointer{}, false
			}
			p.Size, haveSize = n, true
		}
	}
	return p, haveOID && haveSize
}

// isDigits reports whether s is one or more ASCII digits: no sign.
func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// State is where a frame's blob stands in the checkout.
type State string

const (
	// Pulled means the file is the real blob.
	Pulled State = "pulled"
	// NotPulled means the file is a Git LFS pointer.
	NotPulled State = "pointer"
	// Missing means there is no file.
	Missing State = "missing"
)

// Inspect classifies the file at name by reading at most HeadSize bytes. A
// missing file is Missing; one that parses as a pointer is NotPulled, with
// the pointer; any other file is Pulled. Other I/O errors are returned.
func Inspect(fsys fs.FS, name string) (State, Pointer, error) {
	f, err := fsys.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return Missing, Pointer{}, nil
	}
	if err != nil {
		return "", Pointer{}, err
	}
	defer func() { _ = f.Close() }()
	head, err := io.ReadAll(io.LimitReader(f, HeadSize))
	if err != nil {
		return "", Pointer{}, err
	}
	if p, ok := ParsePointer(head); ok {
		return NotPulled, p, nil
	}
	return Pulled, Pointer{}, nil
}

// Mismatches says, one phrase per difference, how the pointer p disagrees with
// a manifest frame's sha256 and bytes. Empty means it agrees.
func (p Pointer) Mismatches(sha string, bytes int64) []string {
	var why []string
	if p.OID != sha {
		why = append(why, fmt.Sprintf("its LFS pointer has oid %s, and the manifest sha256 %s", p.OID, sha))
	}
	if p.Size != bytes {
		why = append(why, fmt.Sprintf("its LFS pointer has size %d, and the manifest bytes %d", p.Size, bytes))
	}
	return why
}

// notPulledListed is how many frames NotPulledMessage names.
const notPulledListed = 10

// NotPulledMessage is the text of the evidence-not-pulled finding for the
// frames ids, which must not be empty: how many, the first ten by name, and
// what to run.
func NotPulledMessage(ids []string) string {
	noun := "frames"
	if len(ids) == 1 {
		noun = "frame"
	}
	list := strings.Join(ids[:min(len(ids), notPulledListed)], ", ")
	if more := len(ids) - notPulledListed; more > 0 {
		list += fmt.Sprintf(", …and %d more", more)
	}
	return fmt.Sprintf("%d %s not pulled: %s; run gantry evidence pull", len(ids), noun, list)
}

// Hash returns the hex SHA-256 of r and the number of bytes read.
func Hash(r io.Reader) (sha string, n int64, err error) {
	h := sha256.New()
	n, err = io.Copy(h, r)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// BlobMissingMessage is the text of the evidence-blob-missing finding for
// the frame id whose blob should be at blob.
func BlobMissingMessage(id, blob string) string {
	return fmt.Sprintf("frame %s has no file, real or LFS pointer, at %s", id, blob)
}

// LFSTracked reports whether the .gitattributes text attrs gives name the
// filter=lfs attribute. As in git, a pattern with no slash matches the
// file's base name at any depth, a leading slash anchors at the root, and
// the last line that matches and sets, unsets or resets filter wins. A bare
// filter (set with no value) names no filter, so it does not store through
// LFS. [attr] macro definitions are not expanded: a line that uses a macro
// does not count as LFS.
func LFSTracked(attrs, name string) bool {
	lfs := false
	for line := range strings.Lines(attrs) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") || strings.HasPrefix(fields[0], "[attr]") {
			continue
		}
		pattern, subject := fields[0], name
		if !strings.Contains(pattern, "/") {
			subject = path.Base(name)
		}
		if ok, _ := doublestar.Match(strings.TrimPrefix(pattern, "/"), subject); !ok {
			continue
		}
		for _, attr := range fields[1:] {
			switch {
			case attr == "filter=lfs":
				lfs = true
			case strings.HasPrefix(attr, "filter=") || attr == "filter" || attr == "-filter" || attr == "!filter":
				lfs = false
			}
		}
	}
	return lfs
}
