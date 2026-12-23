// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"io/fs"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var sketchFrameID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

// SketchAddress identifies a project-relative committed .sketch document
// and a frame name or normalized native UUID.
type SketchAddress struct{ Document, Frame string }

// InvalidSketchAddressError gives a fixed recovery reason without echoing
// a malformed document path or frame selector.
type InvalidSketchAddressError struct{ Reason string }

func (e *InvalidSketchAddressError) Error() string {
	return e.Reason + ". Use @sketch:<project-relative .sketch document>#<frame name or UUID>, percent-encoding spaces and punctuation"
}

// ParseSketchAddress validates an offline Sketch citation without reading the
// document. Names are case-sensitive; UUIDs are case-normalized.
func ParseSketchAddress(address string) (SketchAddress, error) {
	invalid := func(reason string) (SketchAddress, error) { return SketchAddress{}, &InvalidSketchAddressError{reason} }
	if len(address) > 4096 || strings.ContainsFunc(address, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return invalid("The Sketch citation is oversized or contains unencoded whitespace or control characters")
	}
	rest, ok := strings.CutPrefix(address, "@sketch:")
	if !ok {
		return invalid("The reference must start with @sketch:")
	}
	documentText, frameText, ok := strings.Cut(rest, "#")
	if !ok || strings.Contains(frameText, "#") {
		return invalid("The Sketch reference must contain one frame selector")
	}
	document, err := url.PathUnescape(documentText)
	if err != nil || !utf8.ValidString(document) || strings.ContainsAny(document, "\\:") || strings.ContainsFunc(document, unicode.IsControl) || !fs.ValidPath(document) || !strings.HasSuffix(strings.ToLower(document), ".sketch") {
		return invalid("The Sketch document must be a valid path under the project root with a .sketch extension")
	}
	frame, err := url.PathUnescape(frameText)
	if err != nil || !utf8.ValidString(frame) || strings.TrimSpace(frame) == "" || strings.ContainsFunc(frame, unicode.IsControl) {
		return invalid("The Sketch frame selector is empty or malformed")
	}
	if sketchFrameID.MatchString(frame) {
		frame = strings.ToUpper(frame)
	}
	return SketchAddress{Document: document, Frame: frame}, nil
}

// Ref returns the canonical typed citation with escaped path segments and
// frame punctuation, so names containing spaces stay one prose reference.
func (a SketchAddress) Ref() string {
	segments := strings.Split(a.Document, "/")
	for index, segment := range segments {
		segments[index] = escapeSketchSegment(segment)
	}
	return "@sketch:" + strings.Join(segments, "/") + "#" + escapeSketchSegment(a.Frame)
}

// The reference scanner discards trailing sentence punctuation and Markdown
// emphasis, so encode even the trailing dots and underscores that QueryEscape
// otherwise preserves.
func escapeSketchSegment(value string) string {
	prefix := strings.TrimRight(value, "._")
	escaped := strings.ReplaceAll(url.QueryEscape(prefix), "+", "%20")
	for _, suffix := range value[len(prefix):] {
		if suffix == '.' {
			escaped += "%2E"
		} else {
			escaped += "%5F"
		}
	}
	return escaped
}
