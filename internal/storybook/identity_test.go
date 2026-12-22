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
	tokens, err := lex("Button.stories.tsx", "/* ignore { */\nexport default {title:'Don\\'s button', play: () => `text ${x}`}; // EOF")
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
	_, err = lex("Button.stories.tsx", "// end\n[1, (2)]")
	require.NoError(t, err)
	_, err = lex("Button.stories.tsx", "`multi\nline` ...rest")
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
		_, err := lex("Button.stories.tsx", tc.source)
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
		tokens, err := lex("Button.stories.tsx", "const body = "+template+"; export const Primary = {};")
		require.NoError(t, err, template)
		require.Equal(t, template, tokens[3].text)
		require.Equal(t, ";", tokens[4].text)
	}
	for _, source := range []string{"`outer ${unfinished", "`outer ${/* missing", "`outer ${'`", "`outer ${// unfinished", strings.Repeat("`x ${", maxNesting+1) + "0" + strings.Repeat("}`", maxNesting+1), "`x ${" + strings.Repeat("{", maxNesting+1) + "0" + strings.Repeat("}", maxNesting+1) + "}`"} {
		_, err := lex("Button.stories.tsx", source)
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
	_, err := lex("Button.stories.tsx", "'first\\\r\nsecond'")
	require.NoError(t, err)
}

func TestCSFLexTreatsRegexLiteralsAsOpaqueExpressions(t *testing.T) {
	for _, pattern := range []string{`/[}]/`, `/[\]/{}]+/gi`, `/a\/b[\]]/`, `/['"` + "`" + `]/`} {
		source := `export const Primary = { play: () => { const pattern = ` + pattern + `; const ratio = 12 / 3; } };`
		tokens, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, pattern)
		found := false
		for _, item := range tokens {
			if item.text == pattern {
				found = true
			}
		}
		require.True(t, found, "regex must be one token: %s", pattern)
	}
	for _, source := range []string{
		`export const Primary = { play: () => { if (true) /[}]/.test('}'); } };`,
		"const text = `outer ${/[}]/.test('}')} tail`; export const Primary = {};",
		`const ratio = (20 + 4) / 3; const counter = 2; counter++ / 3;`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
	for _, source := range []string{"const pattern = /unfinished", "const pattern = /[unfinished/", "const pattern = /one\ntwo/", "const pattern = /one\\\ntwo/", "const pattern = /one\\"} {
		_, err := lex("Button.stories.tsx", source)
		require.ErrorContains(t, err, "regular-expression")
	}
}

func TestCSFLexTreatsJSXTextAndNestedExpressionsAsOpaque(t *testing.T) {
	for _, jsx := range []string{
		`<button>Don't click</button>`,
		`<><Card heading="Don't click > now" data-id={'a'}><span>It's here</span>{/[}]/.test('}') ? <Text /> : null}</Card></>`,
		`<UI.Button {...props} aria-label="a > b" />`,
		`<div>{/* Don't misread */ ` + "`x ${/[}]/.test('}')}`" + `}</div>`,
	} {
		tokens, err := lex("Button.stories.tsx", `export const Primary = { render: () => `+jsx+` }; export const Secondary = {};`)
		require.NoError(t, err, jsx)
		found := false
		for _, item := range tokens {
			if item.text == jsx {
				found = true
			}
		}
		require.True(t, found, "JSX must be one token: %s", jsx)
	}
	_, err := lex("Button.stories.tsx", `const less = 2 < 3; const identity = <T,>(x: T) => x;`)
	require.NoError(t, err)
	for _, source := range []string{`const node = <button>Don't click`, `const node = <div><span></div>`, `const node = <div title="unfinished>`, `const node = <div>{(bad]}</div>`, `const node = <div attr={(bad]}/>`, `const node = <div attr=<span>`, `const node = <div attr`, `const node = <div>< 3</div>`, strings.Repeat("<div>", maxNesting+1) + strings.Repeat("</div>", maxNesting+1)} {
		_, err := lex("Button.stories.tsx", source)
		require.Error(t, err, source)
	}
}

func TestCSFLexSkipsSpaceBeforeJSXElementNames(t *testing.T) {
	for _, markup := range []string{
		`< Button>Don't</Button>`,
		`< /*hi*/ Button>Don't</ /*bye*/ Button>`,
		"<\n  Button icon=< Icon />>Don't</\n  Button>",
		`< >Don't</ >`,
	} {
		tokens, err := lex("Button.stories.tsx", `export const Primary = {render: () => `+markup+`};`)
		require.NoError(t, err, markup)
		assert.Contains(t, tokens, token{text: markup, close: -1})
	}
	for _, expression := range []string{`< T,>(x: T) => x`, `< T extends {}>(x: T) => x`, `< const T,>(x: T) => x`} {
		assert.False(t, isJSXStart(expression, 0), expression)
	}
}

func TestCSFLexReadsElementsAsAttributeValues(t *testing.T) {
	for _, markup := range []string{
		`<Button icon=<Icon /> />`,
		`<Button icon= /* > */ <Icon>)}</Icon> size="large">Label</Button>`,
		`<Button icon=<Icon badge=<></> /> />`,
	} {
		tokens, err := lex("Button.stories.tsx", `export const Primary = {render: () => `+markup+`};`)
		require.NoError(t, err, markup)
		assert.Contains(t, tokens, token{text: markup, close: -1})
	}
	for source, message := range map[string]string{
		`<Button big <Icon /> />`:    "unsupported JSX attribute syntax",
		`<Button icon=<1 /> />`:      "unsupported JSX attribute syntax",
		`<Button icon=<Icon></B> />`: "mismatched JSX closing element",
		strings.Repeat(`<A b=`, 200): "nesting exceeds",
	} {
		_, err := lex("Button.stories.tsx", `const view = `+source)
		require.ErrorContains(t, err, message, source)
	}
}

func TestCSFLexSkipsCommentsWithinJSXTags(t *testing.T) {
	for _, source := range []string{
		`export const Primary = {render: () => <Button /* Don't change this */ />};`,
		`export const Primary = {render: () => <Button /* a > b */ title="x" /* "{< */>text</Button /* > */>};`,
		"export const Primary = {render: () => <Button // isn't > this\n title='// kept' />};",
		`export const Primary = {render: () => <List /* items */ <string> />};`,
		`const identity = <T /* any */, >(x: T) => x;`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
	_, err := lex("Button.stories.tsx", `const node = <Button /* unfinished />`)
	require.Error(t, err)
}

func TestCSFLexReadsReservedWordsAsPropertyNames(t *testing.T) {
	for _, source := range []string{
		`const half = args.in / 2; export default {title:'UI/Button'};`,
		`const half = args?.of / 2; export default {title:'UI/Button'};`,
		`const half = args.if(true) / 2; export default {title:'UI/Button'};`,
		`const half = task.catch(stop) / 2; export default {title:'UI/Button'};`,
		`const found = 'x' in /[}']/; if (found) /[}']/.test('x');`,
		`const all = [...await /[}']/];`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
}

func TestCSFLexDividesAfterTypeArguments(t *testing.T) {
	const story = ` export default {title:'UI/Button'}; export const Primary = {};`
	for _, invalid := range []string{`?`, `: {}`, `case`, `{case`} {
		_, _ = lex("Button.stories.tsx", invalid) // must not panic
	}
	for _, statement := range []string{
		`const half = count as Readonly<number> / 2;`,
		`const mask = 1 << width; const wide = bits << /[}]/.exec(text).length; const next = 1 <<count;`,
		`const mask = 1 <<width; for (let index = 0; index <count; index++) {}`,
		`const half = count as Pick<Array<number>, 'length' | "size"> / 2;`,
		`const half = count as Of<A & B, {a: 1; b?: 2}, T extends U ? X : Y> / 2;`,
		`const half = count satisfies Box<() => void> / 2;`,
		`const both = low < high && high > /[}]/.exec(text).length;`,
		`const both = low < high || high > /[}]/.exec(text).length;`,
		`const both = low < high ?? high > /[}]/.exec(text).length;`,
		`const both = low < high ? high > /[}]/.exec(text).length : 0;`,
		`const less = low < high; const more = high > /[}]/.exec(text).length;`,
		"const less = low < high\nconst more = high > /[}]/.exec(text).length;",
		`const more = (low < high) > /[}]/.exec(text).length;`,
	} {
		tokens, err := lex("Button.stories.tsx", statement+story)
		require.NoError(t, err, statement)
		assert.Equal(t, "Primary", tokens[len(tokens)-5].text, statement)
	}
	for _, file := range []string{"Button.stories.js", "Button.stories.jsx", "Button.stories.mjs"} {
		for _, statement := range []string{
			`const match = low < high > /[}]/.test(text);`,
			"const match = `${low < high > /[}]/.test(text)}`;",
			`const view = <b title={low < high > /[}]/.test(text)}>{low < high > /[}]/.test(text)}</b>;`,
		} {
			tokens, err := lex(file, statement+story)
			require.NoError(t, err, statement)
			assert.Equal(t, "Primary", tokens[len(tokens)-5].text, statement)
		}
	}
	tokens, err := lex("Button.stories.ts", `const pattern = <RegExp>/[}]/;`+story)
	require.NoError(t, err)
	assert.Equal(t, "Primary", tokens[len(tokens)-5].text)
}

func TestJSXStartShouldDistinguishNonMarkupTokens(t *testing.T) {
	require.False(t, isJSXStart("<", 0))
	require.False(t, isJSXStart("<123>value", 0))
	require.False(t, isJSXStart("<T,>(x:T)=>x", 0))
	require.True(t, isJSXStart("<UI.Button />", 0))
}

func TestCSFLexAcceptsConstrainedGenericArrowsWithoutMisreadingMarkup(t *testing.T) {
	for _, source := range []string{
		`const identity = <T extends {}>(x: T) => x; export const Primary = {};`,
		`const identity = <T extends Record<string, unknown>, U = T>(x: T): T => x;`,
		`const identity = <T extends "a>b">(x: T) => x;`,
		`const identity = <T = string>(x: T) => x;`,
		`const view = <T extends active>(ordinary JSX text)</T>;`,
		`const view = <T extends={true} />;`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
	for _, expression := range []string{`<T extends {}>(x: T) => x`, `<T extends Record<string, unknown>>(x: T) => x`, `<T = string>(x: T) => x`} {
		assert.False(t, isJSXStart(expression, 0), expression)
	}
	for _, markup := range []string{`<T extends active>(ordinary JSX text)</T>`, `<T extends={true} />`, `<T extends />`} {
		assert.True(t, isJSXStart(markup, 0), markup)
	}
}

func TestCSFLexRestoresRegexContextOnlyAfterStatementBlocks(t *testing.T) {
	for _, source := range []string{
		`export const Primary = {play: () => { if (true) {} /[}]/.test('}'); }};`,
		`export const Primary = {play: () => { if (true) {} else {} /[}]/.test('}'); }};`,
		`export const Primary = {play: () => { try {} catch {} finally {} /[}]/.test('}'); }};`,
		`export const Primary = {play: () => { {} /[}]/.test('}'); }};`,
		`export const Primary = {play: async () => { for await (const item of items) /[}]/.test(item); }};`,
		`export const Primary = {play: async () => { for await (const item of items) {} /[}]/.test("}"); }};`,
		`export const Primary = {play: async () => { const half = await (count) / 2; await (count) / 2; }};`,
		`export const Primary = {play: () => { switch (value) { case 1: {} /[}]/.test(text); } }};`,
		`switch (value) { case wide ? a?.b ?? 1 : 2: { if (true) {} /[}]/.test(text); } default: {} /[}]/.test(text); }`,
		`outer: {} /[}]/.test(text); { inner: {} /[}]/.test(text); }`,
		`const names = {case: {} / 2, default: {} / 2, name: {} / 2, half: props.case ? {} / 2 : {} / 2};`,
		`switch (value) { case names[wide ? 1 : 2]: {} /[}]/.test(text); }`,
		`export const Primary = {play: () => { if (ready) {} { const n = 1; } /[}]/.test(text); }};`,
		"start()\n{ const n = 1; }\n/[}]/.test(text);",
		"start\n{ const n = 1; }\n/[}]/.test(text);",
		"const half = function ()\n{} / 2;",
		`interface Shape { width: number } /[}]/.test(text);`,
		`const half = value as {} / 2;`,
		"export const Primary = {play: () => { debugger\n/[}]/.test(text); }};",
		"outer: for (;;) { if (a) break\n/[}]/.test(text); if (b) continue outer\n/[}]/.test(text); }",
		`const half = keys.break / 2 + keys.debugger / 2;`,
		"let match\n/[}]/.test(text);",
		`class Helper { static { {} /[}]/.test(text); } }`,
		"\uFEFF/[}]/.test(text); export const Primary = <Button\uFEFFlabel=\"}\" />;",
		`switch (value) { default: outer: { if (ready) {} { break outer; } /[}]/.test(text); } }`,
		"start()\nouter: { {} /[}]/.test(text); }",
		`const parts = text.split(of / 2 + '/'.length); for (const name of /[}]/.exec(text)) {}`,
		"import {text} from './text'\n/[}]/.test(text);",
		`interface Shape<Name extends {id: string}> extends Base<Name> { id: Name } /[}]/.test(text);`,
		`interface Shape<Name = undefined, Size extends Base = Base> { id: Name } /[}]/.test(text);`,
		`const half = interface; const none = {} / 2;`,
		"const start = () => {}\n/[}]/.test(text);",
		"const half = keys.break\ncount / 2;",
		`const half = wide ? low : {} / 2; const size: {} = {};`,
		`class Helper {} /[}]/.test(text); export const Primary = {};`,
		`export default class extends mixin({}) { run() { if (true) {} /[}]/.test(text); } } /[}]/.test(text);`,
		`abstract class Helper<T extends {a: 1}, U = {}> implements Base<{b: 2}> {} /[}]/.test(text);`,
		"start()\nclass Helper {} /[}]/.test(text); export const Primary = {};",
		"start()\nfunction helper() {} /[}]/.test(text); export const Primary = {};",
		`const ratio = class {} / 2; const other = class extends class {} {} / 2; export const Primary = {};`,
		`type Names = {class}; if (true) {} /[}]/.test(text);`,
		`const names = {class: 1, run() { if (true) {} /[}]/.test(text); }, other: props.class}; if (true) {} /[}]/.test(text);`,
		`function helper(): void {} /[}]/.test(text); export const Primary = {};`,
		`function helper(): Promise<{a: 1}> { if (true) {} /[}]/.test(text); } /[}]/.test(text);`,
		`function helper(): {a: 1; b(): void} {} /[}]/.test(text); export const Primary = {};`,
		`function helper<T extends Record<string, T>>(value: T): T | {} {} /[}]/.test(text);`,
		`function helper<T>(value: T) {} /[}]/.test(text); export const Primary = {};`,
		`const ratio = function (): number {} / 2; export const Primary = {};`,
		`export const Primary = {play(): void { if (true) {} /[}]/.test(text); }};`,
		`const pick = wide ? (first) : {second: 1}; const next = wide ? (first) : second; export const Primary = {};`,
		`const pick = wide ? (first) : low ? (first) : {} / 2;`,
		`const pick = wide ? (first) : second; function helper() {} /[}]/.test(text);`,
		"const pick = wide ? (first) : second\ntry {} finally {} /[}]/.test(text);",
		`const loose = first > (second) {} / 2;`,
		`const ratio = ({ value: {} }) / 2; export const Primary = {};`,
		`const ratio = { value: 4 } / 2; export const Primary = {};`,
		`const ratio = (() => {}) / 2; export const Primary = {};`,
		`function declared(value = {}) {} /[}]/.test("}"); export const Primary = {};`,
		`const value = 1; {} /[}]/.test("}");`,
		`export async function* declared() {} /[}]/.test("}");`,
		`const ratio = function named() {} / 2;`,
		`const ratio = function* () {} / 2;`,
		`class Example { method() {} }`,
		`export const Primary = {play: () => { if (true) { function nested() {} /[}]/.test("}"); } }};`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
}

func TestGenericArrowLookaheadHandlesCommentsQuotesAndNestedPairs(t *testing.T) {
	for _, expression := range []string{
		`<T extends /* > */ Record<string, unknown>>(x: T) => x`,
		"<T extends // a > comment\n { field: 'a>b' }>(x: T) => x",
		`<T extends (value: string) => string>(x: T) => x`,
		`<T extends "a\">b">(x: T) => x`,
		`<T extends Array<{value: string}>>(x: T): T => x`,
		`<const T,>(x: T) => x`,
		`<T extends {}>(x: T): { value: T; valid: boolean } => ({value:x,valid:true})`,
		`<T extends {}>(x: T): Array<{ value: T; of: () => T }> => [{value:x,of:()=>x}]`,
		`<T extends {}>(x: T): ";" | [T, 'a;b'] /* ; */ => ";"`,
		`<T extends {}>(x: T): ((y: T) => T) => (y) => y`,
		`<const T extends readonly unknown[]>(x: T): T => x`,
		`<const T, U = Array<T>>(x: T, y: U) => x`,
		`<T extends {}>(x: T = /[)]/) => x`,
		`<T extends {}>(x: T = /* ) */ /\)/g, y = 4 / 2) => x`,
		`<T extends {}>(x = () => /[)]/, y = "a" / 2, z = (4) / 2) => x`,
		`<T extends {}>(x = () => { return /[)]/ }, y = args.in / 2) => x`,
		`<T extends {}>(x = count as Of<T> / 2) => x`,
	} {
		require.True(t, genericArrow(expression, 0), expression)
		_, err := lex("Button.stories.tsx", "const identity = "+expression+";")
		require.NoError(t, err, expression)
	}
	for _, expression := range []string{
		`<T extends /* comment without end`,
		`<T extends // comment`,
		`<T extends "unterminated`,
		`<T extends (number>`,
		`<T extends number>`,
		`<T extends number>(unclosed`,
		`<T extends number>(x: T) + 1`,
		`<T extends number>(x: T): string; const later=()=>1`,
		`<T extends number>(x): text</T> => later`,
		`<T extends number>(x): don't</T>; const isn't = () => later`,
		`<T extends number>(x): {text</T> => later}`,
		`<T extends number>(x): {unclosed`,
		`<T extends number>(x) } => later`,
		`<T extends number>(x): text } => later`,
		`<T extends number>(x): text`,
		`<T extends number>(either = /or)</T>`,
		`<T extends number>(either = /[or)</T>`,
		`<T extends number>(<b></b>) + 1`,
	} {
		assert.False(t, genericArrow(expression, 0), expression)
	}
}

func TestCSFLexKeepsGenericJSXComponentTypeArgumentsOpaque(t *testing.T) {
	for _, markup := range []string{
		`<Table<Row> rows={[]} />`,
		`<UI.Table<Array<{ value: string }>> rows={[]}><Cell<Row>>text</Cell></UI.Table>`,
		`<Table<(row: Row) => string> rows={[]} />`,
		`<Grid<"a>b", /* > */ Row> data={[]} />`,
	} {
		tokens, err := lex("Button.stories.tsx", `export const Primary = {render: () => `+markup+`};`)
		require.NoError(t, err, markup)
		assert.Contains(t, tokens, token{text: markup, close: -1})
	}
	_, err := lex("Button.stories.tsx", `export const Primary = {render: () => <Table<Row`)
	require.ErrorContains(t, err, "type arguments")
}

func TestCSFLexPreservesPostfixNonNullAssertionAndPrefixNegationContexts(t *testing.T) {
	for _, source := range []string{
		`const value = count! / 2; export const Primary = {};`,
		`const value = (count!) / 2; export const Primary = {};`,
		`const value = record!.count! / 2; export const Primary = {};`,
		`const value = !/[}]/.test("}"); export const Primary = {};`,
		`const value = count !== /[}]/.test("}"); export const Primary = {};`,
	} {
		_, err := lex("Button.stories.tsx", source)
		require.NoError(t, err, source)
	}
}

func TestCSFLexRecognizesUnconstrainedTypeScriptGenericArrows(t *testing.T) {
	for _, expression := range []string{`<T>(x: T) => x`, `<Result>(x: Result): Result => x`, `<T>(x: T = value) => x`} {
		assert.False(t, isJSXStart(expression, 0), expression)
		_, err := lex("Button.stories.tsx", `const identity = `+expression+`; export default {title: "Fixture/Button"}; export const Primary = {};`)
		require.NoError(t, err, expression)
	}
	for _, markup := range []string{`<T>(ordinary JSX text)</T>`, `<T>(text without an arrow)</T>`, `<T>Label</T>`} {
		assert.True(t, isJSXStart(markup, 0), markup)
		_, err := lex("Button.stories.tsx", `const view = `+markup+`;`)
		require.NoError(t, err, markup)
	}
}

func TestStorybookIdentityMatchesJavaScriptUnicodeLowercasing(t *testing.T) {
	for _, item := range []struct{ input, want string }{
		{"UI/İstanbul", "ui-i\u0307stanbul"},
		{"ΟΣ", "ος"},
		{"Σ", "σ"},
		{"AΣ / ΣA", "aς-σa"},
		{"Straße", "straße"},
	} {
		assert.Equal(t, item.want, sanitize(item.input), item.input)
	}
}

func TestCSFLexEndsLineCommentsAtEveryJavaScriptLineTerminator(t *testing.T) {
	for _, terminator := range []string{"\n", "\r", "\r\n", "\u2028", "\u2029"} {
		tokens, err := lex("Button.stories.ts", "// comment"+terminator+"export default {title: 'UI/Button'}; export const Primary = {};")
		require.NoError(t, err)
		require.Len(t, tokens, 15, "%q", terminator)
		assert.Equal(t, "export", tokens[0].text)
		assert.True(t, tokens[0].lineBreakBefore, "%q", terminator)
		assert.True(t, genericArrow("<T extends // a > comment"+terminator+" {}>(x: T) => x", 0), "%q", terminator)
	}
}

func TestCSFLexReadsAngleBracketsBySourceLanguage(t *testing.T) {
	const story = `; export default {title: "UI/Button"}; export const Primary = {};`
	for _, expression := range []string{
		`<number>count / 2`,
		`<const>"it's"`,
		"`half ${<number>count / 2}`",
		`<Array<{size: number}>>rows`,
		`<T>(x: T) => x`,
		`<T extends {}>(x: T): T => x`,
	} {
		tokens, err := lex("Button.stories.ts", "const helper = "+expression+story)
		require.NoError(t, err, expression)
		assert.Equal(t, "Primary", tokens[len(tokens)-5].text, expression)
	}
	const markup = `<b>Don't</b>`
	for _, file := range []string{"Button.stories.tsx", "Button.stories.jsx", "Button.stories.js", "Button.stories.mjs"} {
		tokens, err := lex(file, "const view = "+markup+story)
		require.NoError(t, err, file)
		assert.Equal(t, markup, tokens[3].text, file)
	}
	_, err := lex("Button.stories.ts", "const view = "+markup+story)
	require.Error(t, err, "plain TypeScript has no markup")
}
