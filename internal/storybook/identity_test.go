// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package storybook

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStorybookIdentityNormalization(t *testing.T) {
	for _, tc := range []struct{ title, export, id string }{
		{"Fixture/Button", "Disabled", "fixture-button--disabled"},
		{"Fixture/FactoryButton", "Default", "fixture-factorybutton--default"},
		{"stable-button", "Primary", "stable-button--primary"},
		{"Design System/Text + Icon", "HTTP2Button", "design-system-text-icon--http-2-button"},
		{"A ’ B – C", "loading_state", "a-b-c--loading-state"},
		{"A", "one2three", "a--one-2-three"},
	} {
		assert.Equal(t, tc.id, sanitize(tc.title)+"--"+sanitize(storyName(tc.export)))
	}
}

func TestStorybookPlainRootAutoTitle(t *testing.T) {
	for file, title := range map[string]string{
		"stories/Auto.stories.tsx":                 "Auto",
		"stories/Widgets/Toggle/Toggle.stories.ts": "Widgets/Toggle",
		"stories/Widgets/Toggle/index.stories.ts":  "Widgets/Toggle",
		"stories/Widgets/Toggle/Other.stories.mjs": "Widgets/Toggle/Other",
	} {
		got, err := autoTitle(file, "stories")
		require.NoError(t, err)
		assert.Equal(t, title, got)
	}
	got, err := autoTitle("Button.stories.jsx", ".")
	require.NoError(t, err)
	assert.Equal(t, "Button", got)
	for file, reason := range map[string]string{
		"/Button.stories.ts":     "relative",
		"elsewhere/B.stories.ts": "root",
		"stories/Other.mdx":      "extension",
		"stories/Other.ts":       "named .stories",
	} {
		_, err := autoTitle(file, "stories")
		assert.ErrorContains(t, err, reason)
	}
}

func TestCSFLexPreservesStaticStringsAndBalancedObjectStructure(t *testing.T) {
	tokens, err := lex("/* ignore { */\nexport default {title:'Don\\'s button', play: () => `text ${x}`}; // EOF")
	require.NoError(t, err)
	require.Greater(t, len(tokens), 8)
	assert.Equal(t, "export", tokens[0].text)
	assert.Equal(t, "{", tokens[2].text)
	assert.Equal(t, "}", tokens[tokens[2].close].text)
	assert.Equal(t, tokens[2].close+1, next(tokens, 2))
	assert.Equal(t, 1, next(tokens, 0))
	value, valid := literal(tokens[5].text)
	assert.True(t, valid)
	assert.Equal(t, "Don's button", value)
	_, valid = literal("`dynamic`")
	assert.False(t, valid)
	value, valid = literal("'\\q'")
	assert.True(t, valid)
	assert.Equal(t, "q", value)
	_, err = lex("// end\n[1, (2)]")
	require.NoError(t, err)
	_, err = lex("`multi\nline` ...rest")
	require.NoError(t, err)
}

func TestCSFLexRefusesInvalidSource(t *testing.T) {
	for _, tc := range []struct{ source, reason string }{
		{string([]byte{0xff}), "UTF-8"},
		{strings.Repeat(" ", maxSourceBytes+1), "2 MiB"},
		{"/* missing", "block comment"},
		{"{]", "mismatched delimiter"},
		{"}", "closing delimiter"},
		{"{", "unclosed"},
		{strings.Repeat("(", maxNesting+1) + strings.Repeat(")", maxNesting+1), "nesting"},
		{"'bad\n'", "unterminated"},
		{"'bad", "unterminated"},
	} {
		_, err := lex(tc.source)
		assert.ErrorContains(t, err, tc.reason)
	}
}

func TestCSFLexKeepsNestedTemplateInterpolationsTogether(t *testing.T) {
	for _, template := range []string{
		"`outer ${\"`\"} tail`",
		"`outer ${`nested ${({ text: '}' }).text}`} tail`",
		"`outer ${/* } ` */ {a: 1}.a} tail`",
		"`outer ${// } `\n 1} tail`",
	} {
		tokens, err := lex("const body = " + template + "; export const Primary = {};")
		require.NoError(t, err, template)
		require.Equal(t, template, tokens[3].text)
		require.Equal(t, ";", tokens[4].text)
	}
	for _, source := range []string{"`outer ${unfinished", "`outer ${/* missing", "`outer ${'`", "`outer ${// unfinished", strings.Repeat("`x ${", maxNesting+1) + "0" + strings.Repeat("}`", maxNesting+1), "`x ${" + strings.Repeat("{", maxNesting+1) + "0" + strings.Repeat("}", maxNesting+1) + "}`"} {
		_, err := lex(source)
		require.Error(t, err)
	}
}

func TestCSFStaticLiteralUsesJavaScriptStringEscapes(t *testing.T) {
	for _, item := range []struct{ input, want string }{
		{`'\U00000041'`, "U00000041"},
		{`'UI\a'`, "UIa"},
		{`'\q'`, "q"},
		{`'\x41\u0042\u{1F600}'`, "AB😀"},
		{`'\uD83D\uDE00'`, "😀"},
		{`"\'\""`, "'\""},
		{"'first\\\r\nsecond'", "firstsecond"},
		{"'first\\ " + string(rune(0x2028)) + "second'", "first " + string(rune(0x2028)) + "second"},
		{"'first\\" + string(rune(0x2028)) + "second'", "firstsecond"},
		{`'\0\n\t\b\f\v\r'`, "\x00\n\t\b\f\v\r"},
	} {
		value, ok := literal(item.input)
		require.True(t, ok, "input %s", item.input)
		assert.Equal(t, item.want, value)
	}
	for _, input := range []string{`'\uXYZQ'`, `'\xZZ'`, `'\u{110000}'`, `'\uD83D'`, `'\uDE00'`, `'\01'`, `'\9'`, `'\u{}'`, `'\u{AB'`, `'\uD83D\u0041'`, "'dangling\\'", "'bad\nvalue'"} {
		_, ok := literal(input)
		assert.False(t, ok, input)
	}
	_, err := lex("'first\\\r\nsecond'")
	require.NoError(t, err)
}
