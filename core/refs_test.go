// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"encoding/json"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// units is s as UTF-16 code units, as JavaScript holds it.
func units(s string) []uint16 { return utf16.Encode([]rune(s)) }

func TestRefsUTF16Offsets(t *testing.T) {
	// 🚀 is 4 bytes in UTF-8 and 2 code units in UTF-16; é is 2 bytes, 1 unit.
	text := "🚀 é @ruling:tabs#top, then D-42."
	got := Refs(text, "D-", true)
	require.Len(t, got, 2)
	assert.Equal(t, Ref{Kind: "ruling", ID: "tabs", Fragment: "top", Offset: 5, Length: 16}, got[0])
	assert.Equal(t, Ref{Kind: "defect", ID: "D-42", Offset: 28, Length: 4}, got[1])
	u := units(text)
	for _, r := range got {
		assert.Contains(t, string(utf16.Decode(u[r.Offset:r.Offset+r.Length])), r.ID)
	}
	assert.Equal(t, "@ruling:tabs#top", string(utf16.Decode(u[got[0].Offset:got[0].Offset+got[0].Length])))
}

func TestRefsMarkdownMasksCodeOnlyWhenAsked(t *testing.T) {
	text := "// guards `@ruling:tabs` (D-7)\n```\n@defect:D-8\n```\n"
	ids := func(rs []Ref) []string {
		out := []string{}
		for _, r := range rs {
			out = append(out, r.ID)
		}
		return out
	}
	assert.Equal(t, []string{"D-7"}, ids(Refs(text, "D-", true)))
	assert.Equal(t, []string{"tabs", "D-7", "D-8"}, ids(Refs(text, "D-", false)))
	typed := Refs(text, "D-", false)[2]
	assert.Equal(t, Ref{Kind: "defect", ID: "D-8", Offset: 35, Length: len("@defect:D-8")}, typed)
}

func TestRefsEmpty(t *testing.T) {
	got := Refs("nothing here, 42", "", false)
	assert.Equal(t, []Ref{}, got)
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(b))
	b, err = json.Marshal(Refs("D-1", "D-", false))
	require.NoError(t, err)
	assert.JSONEq(t, `[{"kind":"defect","id":"D-1","state":"","fragment":"","offset":0,"length":3}]`, string(b))
}

func TestRefsInvalidUTF8CountsOneUnitPerBadByte(t *testing.T) {
	got := Refs("\xff\xfe D-3", "D-", false)
	require.Len(t, got, 1)
	assert.Equal(t, 3, got[0].Offset)
}

func TestRefsCRLF(t *testing.T) {
	// Each \r is a code unit an editor counts, and a CRLF fence still masks.
	text := "see D-1\r\n```\r\n@ruling:hidden\r\n```\r\n@pass:037 ok\r\n"
	got := Refs(text, "D-", true)
	require.Len(t, got, 2)
	assert.Equal(t, Ref{Kind: "defect", ID: "D-1", Offset: 4, Length: 3}, got[0])
	assert.Equal(t, Ref{Kind: "pass", ID: "037", Offset: 35, Length: 9}, got[1])
	assert.Equal(t, "@pass:037", text[35:44])
	assert.Len(t, Refs(text, "D-", false), 3)
}

func TestRefsShouldCountAScreenStateInTheLength(t *testing.T) {
	text := "see @screen:cart.main~empty#items."
	got := Refs(text, "", true)
	require.Len(t, got, 1)
	assert.Equal(t, Ref{Kind: "screen", ID: "cart.main", State: "empty", Fragment: "items", Offset: 4, Length: len("@screen:cart.main~empty#items")}, got[0])
}

func TestRefsFigmaAddressOffsets(t *testing.T) {
	text := "🚀 @figma:Key/01:002, @figma:bad/invalid#part."
	got := Refs(text, "", true)
	require.Len(t, got, 2)
	u := units(text)
	assert.Equal(t, "@figma:Key/01:002", string(utf16.Decode(u[got[0].Offset:got[0].Offset+got[0].Length])))
	assert.Equal(t, "@figma:bad/invalid#part", string(utf16.Decode(u[got[1].Offset:got[1].Offset+got[1].Length])))
}
