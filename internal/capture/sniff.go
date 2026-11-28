// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package capture

import "bytes"

// signature is a file type told by its first bytes: data must start with
// magic. A \xff in wild, at a position of magic, makes that byte match
// anything (the size field of a RIFF header).
type signature struct {
	magic string
	wild  string
	mime  string
}

// sniffTable is what a capture can be, in the order they are tried. It is
// the part of net/http.DetectContentType's table that frames are made of
// (images, PDF, video, archives and fonts); a test holds it to the standard
// library's answers. The standard library itself is not imported: it pulls
// net/http into gantry.wasm, about two megabytes the web bundle does not
// need. It differs from the standard library on purpose in two places: an
// HTML or XML document is text/plain, and audio (RIFF/WAVE, and the like)
// is application/octet-stream, so the extension decides its type.
var sniffTable = []signature{
	{"\x89PNG\r\n\x1a\n", "", "image/png"},
	{"\xff\xd8\xff", "", "image/jpeg"},
	{"GIF87a", "", "image/gif"},
	{"GIF89a", "", "image/gif"},
	{"RIFF\x00\x00\x00\x00WEBPVP", "\x00\x00\x00\x00\xff\xff\xff\xff\x00\x00\x00\x00\x00\x00", "image/webp"},
	{"BM", "", "image/bmp"},
	{"\x00\x00\x01\x00", "", "image/x-icon"},
	{"\x00\x00\x02\x00", "", "image/x-icon"},
	{"%PDF-", "", "application/pdf"},
	{"%!PS-Adobe-", "", "application/postscript"},
	{"\x1a\x45\xdf\xa3", "", "video/webm"},
	{"PK\x03\x04", "", "application/zip"},
	{"\x1f\x8b\x08", "", "application/x-gzip"},
	{"Rar!\x1a\x07\x00", "", "application/x-rar-compressed"},
	{"Rar!\x1a\x07\x01\x00", "", "application/x-rar-compressed"},
	{"\x00asm", "", "application/wasm"},
	{"wOFF", "", "font/woff"},
	{"wOF2", "", "font/woff2"},
	{"OTTO", "", "font/otf"},
	{"\x00\x01\x00\x00", "", "font/ttf"},
}

// sniff is the media type of the first bytes of data: from sniffTable, an
// ISO base media file whose brands name MP4 as video/mp4, and otherwise
// text/plain for text and application/octet-stream for anything with a
// binary byte, as net/http.DetectContentType has it.
func sniff(data []byte) string {
	for _, s := range sniffTable {
		if matches(data, s) {
			return s.mime
		}
	}
	if isMP4(data) {
		return "video/mp4"
	}
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) || bytes.HasPrefix(data, []byte("\xfe\xff")) || bytes.HasPrefix(data, []byte("\xff\xfe")) {
		return "text/plain"
	}
	for _, b := range data {
		if b <= 0x08 || b == 0x0b || (b >= 0x0e && b <= 0x1a) || (b >= 0x1c && b <= 0x1f) {
			return "application/octet-stream"
		}
	}
	return "text/plain"
}

func matches(data []byte, s signature) bool {
	if len(data) < len(s.magic) {
		return false
	}
	for i := range len(s.magic) {
		if s.wild != "" && s.wild[i] == 0xff {
			continue
		}
		if data[i] != s.magic[i] {
			return false
		}
	}
	return true
}

// isMP4 reports whether data starts with an ftyp box, of at most the bytes
// given and a multiple of four, whose major or compatible brands include
// one starting "mp4".
func isMP4(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	size := int(uint32(data[0])<<24 | uint32(data[1])<<16 | uint32(data[2])<<8 | uint32(data[3])) //nolint:gosec // G115: four bytes into an int
	if len(data) < size || size%4 != 0 || string(data[4:8]) != "ftyp" {
		return false
	}
	for st := 8; st < size; st += 4 {
		if st == 12 {
			continue // the minor version, not a brand
		}
		if st+3 <= len(data) && string(data[st:st+3]) == "mp4" {
			return true
		}
	}
	return false
}
