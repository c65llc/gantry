// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package capture

import (
	"mime"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSniffMatchesTheStandardLibrary holds sniff to net/http's answer, base
// type only, on a sample of every type in its table and of the text and
// binary fallbacks. The standard library is a test dependency only: the
// shipped code leaves it out to keep gantry.wasm small.
func TestSniffMatchesTheStandardLibrary(t *testing.T) {
	samples := map[string]string{
		"png":        "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"jpeg":       "\xff\xd8\xff\xe0\x00\x10JFIF",
		"gif87":      "GIF87a\x01\x00\x01\x00",
		"gif89":      "GIF89a\x01\x00\x01\x00",
		"webp":       "RIFF\x24\x00\x00\x00WEBPVP8 ",
		"bmp":        "BM\x36\x00\x00\x00\x00\x00",
		"ico":        "\x00\x00\x01\x00\x01\x00",
		"cur":        "\x00\x00\x02\x00\x01\x00",
		"pdf":        "%PDF-1.7\n",
		"ps":         "%!PS-Adobe-3.0\n",
		"webm":       "\x1a\x45\xdf\xa3\x01\x00",
		"zip":        "PK\x03\x04\x14\x00",
		"gzip":       "\x1f\x8b\x08\x00",
		"rar4":       "Rar!\x1a\x07\x00\xcf",
		"rar5":       "Rar!\x1a\x07\x01\x00\xcf",
		"wasm":       "\x00asm\x01\x00\x00\x00",
		"woff":       "wOFF\x00\x01\x00\x00",
		"woff2":      "wOF2\x00\x01\x00\x00",
		"otf":        "OTTO\x00\x0a\x00\x80",
		"ttf":        "\x00\x01\x00\x00\x00\x0a\x00\x80",
		"mp4":        "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom",
		"mp4 compat": "\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp41",
		"not mp4":    "\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A mp",
		"mp4 short":  "\x00\x00\x00\x18ftyp",
		"mp4 odd":    "\x00\x00\x00\x15ftypmp42\x00\x00\x00\x00mp42i",
		"mp4 long":   "\x00\x00\x01\x00ftypmp42\x00\x00\x00\x00",
		"text":       "hello, world\n",
		"empty":      "",
		"utf8 bom":   "\xef\xbb\xbfhello",
		"utf16 be":   "\xfe\xff\x00h",
		"utf16 le":   "\xff\xfeh\x00",
		"binary":     "\x00\x01\x02\x03",
		"binary mid": "abc\x0bdef",
		"control":    "abc\x1cdef",
		"tab":        "a\tb\r\n\x0c",
		"png short":  "\x89PNG",
	}
	for name, s := range samples {
		want, _, err := mime.ParseMediaType(http.DetectContentType([]byte(s)))
		require.NoError(t, err, name)
		assert.Equal(t, want, sniff([]byte(s)), name)
	}
}

// TestSniffDeviations pins where sniff differs from net/http on purpose.
func TestSniffDeviations(t *testing.T) {
	assert.Equal(t, "text/plain", sniff([]byte("<html><body>x</body></html>")))
	assert.Equal(t, "text/html", mustStd("<html><body>x</body></html>"))
	assert.Equal(t, "text/plain", sniff([]byte("<?xml version=\"1.0\"?><a/>")))
	assert.Equal(t, "application/octet-stream", sniff([]byte("RIFF\x24\x00\x00\x00WAVEfmt ")))
	assert.Equal(t, "audio/wave", mustStd("RIFF\x24\x00\x00\x00WAVEfmt "))
}

func mustStd(s string) string {
	t, _, _ := mime.ParseMediaType(http.DetectContentType([]byte(s)))
	return t
}

func TestMimeOfFallsBackToTheExtension(t *testing.T) {
	assert.Equal(t, "image/svg+xml", mimeOf("a.svg", []byte{0, 1}))
	assert.Equal(t, "application/octet-stream", mimeOf("a", []byte{0, 1}))
	assert.Equal(t, "image/png", mimeOf("a.txt", []byte("\x89PNG\r\n\x1a\n")))
}
