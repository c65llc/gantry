// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFind(t *testing.T) {
	text := "see @screen:trip.timeline#add and D-42, not `@ruling:x`"
	got := Find([]byte(text), "D-")
	assert.Equal(t, []Ref{
		{Kind: "screen", ID: "trip.timeline", Fragment: "add", Offset: 4},
		{Kind: "defect", ID: "D-42", Offset: 34},
	}, got)
	assert.Equal(t, "@screen", text[got[0].Offset:got[0].Offset+7])
	assert.Equal(t, "D-42", text[got[1].Offset:got[1].Offset+4])
}

func TestFindKinds(t *testing.T) {
	text := "@ruling:a @defect:D-0042 @pass:037 @evidence:037-ios-01 @widget:price-card @component:tab-bar @token:accent-ink @nope:x @ruling:"
	var kinds []string
	for _, r := range Find([]byte(text), "D-") {
		kinds = append(kinds, r.Kind+"="+r.ID)
	}
	assert.Equal(t, []string{
		"ruling=a", "defect=D-0042", "pass=037", "evidence=037-ios-01", "widget=price-card", "component=tab-bar", "token=accent-ink",
	}, kinds)
}

func TestFindTrimsSentencePunctuation(t *testing.T) {
	got := Find([]byte("See @ruling:mobile-tab-bar. Or (@defect:D-7), @pass:12b#top."), "D-")
	assert.Equal(t, "mobile-tab-bar", got[0].ID)
	assert.Equal(t, "D-7", got[1].ID)
	assert.Equal(t, "12b", got[2].ID)
	assert.Equal(t, "top", got[2].Fragment)
}

func TestFindBareDefects(t *testing.T) {
	text := "D-10 D-0042 D-249b D-249a xD-5 D-7. (D-8) D-9bc D-"
	var ids []string
	for _, r := range Find([]byte(text), "D-") {
		ids = append(ids, r.ID)
	}
	assert.Equal(t, []string{"D-10", "D-0042", "D-249b", "D-7", "D-8"}, ids)
}

func TestFindHonoursThePrefix(t *testing.T) {
	got := Find([]byte("DEF-12 and D-12"), "DEF-")
	assert.Equal(t, []Ref{{Kind: "defect", ID: "DEF-12"}}, got)
}

func TestFindIgnoresCode(t *testing.T) {
	text := "a `@ruling:one` b ``@ruling:two ` still`` c @ruling:three\n" +
		"```swift\n@ruling:four D-4\n```\n" +
		"~~~\n@ruling:five\n~~~\n" +
		"  ````\n@ruling:six\n```\nstill fenced @ruling:seven\n````\n" +
		"after @ruling:eight\n" +
		"an `unclosed span @ruling:nine\n\n" +
		"new paragraph @ruling:ten `x` D-11 `D-12`\n"
	var ids []string
	for _, r := range Find([]byte(text), "D-") {
		ids = append(ids, r.ID)
	}
	assert.Equal(t, []string{"three", "eight", "nine", "ten", "D-11"}, ids)
}

func TestFindUnclosedFenceRunsToTheEnd(t *testing.T) {
	assert.Empty(t, Find([]byte("```\n@ruling:a\n@ruling:b\n"), "D-"))
}

func TestFindOffsetsSurviveMasking(t *testing.T) {
	text := "`code` @ruling:a"
	got := Find([]byte(text), "D-")
	assert.Equal(t, 7, got[0].Offset)
}

func TestFindEmpty(t *testing.T) {
	assert.Empty(t, Find(nil, "D-"))
}

func TestFindInSkipsMaskingOutsideMarkdown(t *testing.T) {
	text := "// guards `@ruling:tabs` and D-7\n```\n@defect:D-8\n```\n"
	var md, code []string
	for _, r := range FindIn([]byte(text), "D-", true) {
		md = append(md, r.ID)
	}
	for _, r := range FindIn([]byte(text), "D-", false) {
		code = append(code, r.ID)
	}
	assert.Equal(t, []string{"D-7"}, md)
	assert.Equal(t, []string{"tabs", "D-7", "D-8"}, code)
}

func TestFindInEmptyPrefixFindsNoBareIDs(t *testing.T) {
	got := FindIn([]byte("@defect:D-1 and 42"), "", false)
	assert.Equal(t, []Ref{{Kind: "defect", ID: "D-1", Offset: 0}}, got)
}

func TestFindReadsAScreenState(t *testing.T) {
	got := Find([]byte("@screen:cart.main~empty, @screen:cart.main~two-up#items and @screen:a~Bad"), "")
	require.Len(t, got, 3)
	assert.Equal(t, Ref{Kind: "screen", ID: "cart.main", State: "empty", Offset: 0}, got[0])
	assert.Equal(t, Ref{Kind: "screen", ID: "cart.main", State: "two-up", Fragment: "items", Offset: 25}, got[1])
	assert.Equal(t, Ref{Kind: "screen", ID: "a", Offset: 60}, got[2], "a state is lowercase; ~Bad is prose")
}

func TestFindFigmaAddressesAndMalformedCitations(t *testing.T) {
	text := "See @figma:ExampleKey/1:2, @screen:home and @figma:other/03:004. " +
		"`@figma:masked/1:2` @figma:bad/abc @figma:Key/1:2#bad @figma: @figma:D-7/1:2 D-8"
	got := Find([]byte(text), "D-")
	var refs []string
	for _, r := range got {
		refs = append(refs, r.Kind+"="+r.ID)
		if r.Kind == "figma" {
			assert.Equal(t, "@figma:"+r.ID, text[r.Offset:r.Offset+len("@figma:")+len(r.ID)])
			assert.Empty(t, r.Fragment)
			assert.Empty(t, r.State)
		}
	}
	assert.Equal(t, []string{"figma=ExampleKey/1:2", "screen=home", "figma=other/03:004", "figma=bad/abc", "figma=Key/1:2#bad", "figma=", "figma=D-7/1:2", "defect=D-8"}, refs)
}

func TestFindFigmaMarkdownEmphasis(t *testing.T) {
	text := "**@figma:Key/1:2**. *@figma:Key/2:3* _@figma:Key/3:4_ ~~@figma:Key/4:5~~ " +
		"**see @figma:Key/5:6** @figma:Key/6:7*bad @figma:Key/7:8_"
	var ids []string
	for _, ref := range Find([]byte(text), "") {
		ids = append(ids, ref.ID)
		assert.Equal(t, "@figma:"+ref.ID, text[ref.Offset:ref.Offset+len("@figma:")+len(ref.ID)])
	}
	assert.Equal(t, []string{"Key/1:2", "Key/2:3", "Key/3:4", "Key/4:5", "Key/5:6", "Key/6:7*bad", "Key/7:8_"}, ids)
	assert.Equal(t, "Key/1:2**", FindIn([]byte("**@figma:Key/1:2**"), "", false)[0].ID)
}
