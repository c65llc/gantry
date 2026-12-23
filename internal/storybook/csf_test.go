// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package storybook

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCSFMatchesRecordedStorybookIndexes(t *testing.T) {
	base := os.DirFS(filepath.Join("..", "..", "docs", "specs", "fixtures", "storybook-10.6.10"))
	for _, framework := range []string{"react", "web-components"} {
		t.Run(framework, func(t *testing.T) {
			indexBytes, err := fs.ReadFile(base, framework+"-index.json")
			require.NoError(t, err)
			var index struct {
				Entries map[string]struct {
					Type, ID, Title, ImportPath, ExportName string
					Tags                                    []string
				}
			}
			require.NoError(t, json.Unmarshal(indexBytes, &index))
			expected := map[string]map[string]Story{}
			for _, item := range index.Entries {
				if item.Type != "story" {
					continue
				}
				file := strings.TrimPrefix(item.ImportPath, "./")
				if expected[file] == nil {
					expected[file] = map[string]Story{}
				}
				expected[file][item.ID] = Story{ID: item.ID, Title: item.Title, Export: item.ExportName, HasPlay: slices.Contains(item.Tags, "play-fn")}
			}
			for file, want := range expected {
				t.Run(file, func(t *testing.T) {
					require.True(t, fs.ValidPath(file), file)
					src, err := fs.ReadFile(base, path.Join("source", file))
					require.NoError(t, err)
					stories, err := ParseCSF(file, framework, src)
					require.NoError(t, err)
					got := map[string]Story{}
					for _, story := range stories {
						got[story.ID] = story
					}
					assert.Equal(t, want, got)
				})
			}
		})
	}
}

func TestParseCSFStaticMetaAndExportIdentity(t *testing.T) {
	source := []byte(`// export const FalsePositive = {};
const note = "export const AlsoFalse = {}";
export default {
  title: "Design System/Text + Icon",
  excludeStories: ['Ignored'],
  play: async () => { console.log("ready"); }
};
export const HTTP2Button = { name: "Friendly title", args: { name: "Nested" } };
export const loadingState: Story = { play: async () => {} };
export const Ignored = 42;
export type TypeOnly = string;
`)
	stories, err := ParseCSF("stories/Button.stories.tsx", "stories", source)
	require.NoError(t, err)
	assert.Equal(t, []Story{
		{ID: "design-system-text-icon--http-2-button", Title: "Design System/Text + Icon", Export: "HTTP2Button", HasPlay: true},
		{ID: "design-system-text-icon--loading-state", Title: "Design System/Text + Icon", Export: "loadingState", HasPlay: true},
	}, stories)
}

func TestParseCSFRejectsUnsupportedOrAmbiguousIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, input, reason string
	}{
		{"unknown default", "export default buildMeta(); export const Demo = {};", "static"},
		{"dynamic title", "export default { title: makeTitle() }; export const Demo = {};", "title"},
		{"dynamic ID", "export default { id: id }; export const Demo = {};", "id"},
		{"dynamic include", "export default { includeStories: /Demo/ }; export const Demo = {};", "includeStories"},
		{"dynamic exclude", "export default { excludeStories: names }; export const Demo = {};", "excludeStories"},
		{"spread", "export default { ...other, title: 'Name' }; export const Demo = {};", "spread"},
		{"reexport", "export default { title: 'Name' }; export { Demo } from './other';", "export"},
		{"unknown story", "export default { title: 'Name' }; export const Demo = makeStory();", "static"},
		{"invalid delimiters", "export default { title: 'Name' ];", "delimiter"},
		{"duplicate metadata", "export default { title: 'One', title: 'Two' }; export const Demo = {};", "repeated"},
		{"duplicate ID", "export default { title: 'Name' }; export const FooBar = {}; export const Foo_Bar = {};", "duplicate story ID"},
		{"mutation", "const meta = {title:'Name'}; export default meta; meta.title='New'; export const Demo = {};", "mutation"},
		{"binding mutation", "const meta = {title:'Name'}; export default meta; meta=other; export const Demo = {};", "mutation"},
		{"destructured export", "export default {}; export const {Demo} = {};", "unsupported const binding"},
		{"computed mutation", "const meta = {title:'Name'}; export default meta; meta['title']='New'; export const Demo = {};", "mutation"},
		{"assign mutation", "const meta = {title:'Name'}; export default meta; Object.assign(meta, {title:'New'}); export const Demo = {};", "mutation"},
		{"compound mutation", "const meta={title:'Old'}; export default meta; meta.title += 'New'; export const Demo={};", "mutation"},
		{"delete mutation", "const meta={title:'Old'}; export default meta; delete meta.title; export const Demo={};", "mutation"},
		{"computed compound mutation", "const meta={title:'Old'}; export default meta; meta['title'] ||= 'New'; export const Demo={};", "mutation"},
		{"nested mutation", "const meta={title:'Old',includeStories:['Demo']}; export default meta; meta.includeStories[0]='Other'; export const Demo={};", "mutation"},
		{"initializer mutation", "const meta={title:'Old'}; export default meta; const changed=Object.assign(meta,{title:'New'}); export const Demo={};", "mutation"},
		{"eager story property mutation", "const meta={title:'Old'}; export default meta; export const Demo={args:{x:(meta.title='New')}};", "mutation"},
		{"mutating receiver", "const meta={title:'Old',includeStories:['Demo']}; export default meta; meta.includeStories.push('Extra'); export const Demo={};", "mutation"},
		{"initializer call escape", "const meta={title:'Old'}; export default meta; const changed=update(meta); export const Demo={};", "mutation"},
		{"right shift mutation", "const meta={title:'Old'}; export default meta; meta.title >>= 1; export const Demo={};", "mutation"},
		{"prefix mutation", "const meta={title:'Old'}; export default meta; ++meta.title; export const Demo={};", "mutation"},
		{"alias mutation", "const meta={title:'Old'}; export default meta; const alias=meta; alias.title='New'; export const Demo={};", "mutation"},
		{"story alias mutation", "export default {}; export const Demo={play:()=>{}}; const alias=Demo; alias.play=undefined;", "mutation"},
		{"nested alias mutation", "const meta={title:'Old',includeStories:['Demo']}; export default meta; const alias=meta.includeStories; alias[0]='Other'; export const Demo={};", "mutation"},
		{"template interpolation mutation", "const meta={title:'Old'}; export default meta; const changed=`${meta.title='New'}`; export const Demo={};", "mutation"},
		{"runtime instanceof", "export default {title:'Name'} as any instanceof Object; export const Demo={};", "static"},
		{"runtime in", "export default {title:'Name'} as any in Object; export const Demo={};", "static"},
		{"increment mutation", "export default {}; export const Demo={}; Demo.name++;", "mutation"},
		{"missing declaration", "export", "incomplete export"},
		{"repeat default export", "export default {}; export default {};", "repeated default"},
		{"incomplete const", "export const", "incomplete const"},
		{"uninitialized story", "export default {}; export const Story;", "initializer"},
		{"computed key", "export default { [key]: 'Name' }; export const Demo = {};", "computed"},
		{"nonliteral include", "export default {includeStories:[chosen]}; export const Demo = {};", "string array"},
		{"invalid array syntax", "export default {includeStories:['One' 'Two']}; export const Demo = {};", "string array"},
		{"invalid factory", "const meta=preview.meta({}); export default meta; export const Demo = other.story({});", "static story"},
		{"invalid factory argument", "const meta=preview.meta({}); export default meta; export const Demo = meta.story(other);", "static story"},
		{"story object spread", "export default {}; export const Demo = {...other};", "spread"},
		{"empty identity", "export default { id: '---' }; export const Demo = {};", "cannot form"},
		{"comma expression", "export default {}; export const Demo = {} as Story, other;", "static story"},
		{"type assertion call", "export default {}; export const Demo = {} as SomeType(other);", "static story"},
		{"invalid type assertion", "export default {}; export const Demo = {} as Story || other;", "static story"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCSF("stories/Example.stories.ts", "stories", []byte(tc.input))
			require.ErrorContains(t, err, tc.reason)
			assert.ErrorContains(t, err, "stories/Example.stories.ts")
		})
	}
}

func TestParseCSFRequiresAStaticallyKnownPlayFunction(t *testing.T) {
	stories, err := ParseCSF("story/Group.stories.js", "story", []byte(`export default { play: importedPlay }; export const One = {}; export const Two = { play: async function () {} }; export const Three = { play() {} }; export const Four = { async play() {} }; export const Five = { play: flag ? () => {} : importedPlay };`))
	require.NoError(t, err)
	require.Len(t, stories, 5)
	assert.False(t, stories[0].HasPlay)
	assert.True(t, stories[1].HasPlay)
	assert.True(t, stories[2].HasPlay)
	assert.True(t, stories[3].HasPlay)
	assert.False(t, stories[4].HasPlay)
}

func TestParseCSFReadsPlayArrowsWithReturnTypes(t *testing.T) {
	for play, want := range map[string]bool{
		"async (): Promise<void> => {}":              true,
		"({ canvas }: Context): void => use(canvas)": true,
		"(): (() => void) => stop":                   true,
		"(ready) ? () => {} : importedPlay":          false,
		"(importedPlay)":                             false,
	} {
		stories, err := ParseCSF("story/Group.stories.ts", "story", []byte("export default { play: "+play+" }; export const One = {}; export const Two = { play: "+play+" };"))
		require.NoError(t, err, play)
		require.Len(t, stories, 2, play)
		assert.Equal(t, want, stories[0].HasPlay, play)
		assert.Equal(t, want, stories[1].HasPlay, play)
	}
}

func TestParseCSFAutoTitleRequiresThePlainGlobRoot(t *testing.T) {
	stories, err := ParseCSF("stories/widgets/Toggle.stories.mjs", "stories", []byte("export default {}; export const Disabled = {};"))
	require.NoError(t, err)
	assert.Equal(t, []Story{{ID: "widgets-toggle--disabled", Title: "widgets/Toggle", Export: "Disabled"}}, stories)
	_, err = ParseCSF("elsewhere/Toggle.stories.ts", "stories", []byte("export default {}; export const Disabled = {};"))
	assert.ErrorContains(t, err, "root")
}

func TestParseCSFSupportsPlainNestedAutoTitlesAndSemicolonFreeSources(t *testing.T) {
	source := []byte("const meta = {} as const\nexport default meta\nexport const Default = {}\n")
	for file, want := range map[string]string{
		"stories/Widgets/Toggle/Toggle.stories.ts": "Widgets/Toggle",
		"stories/Widgets/Toggle/index.stories.ts":  "Widgets/Toggle",
		"stories/Widgets/Toggle/Other.stories.ts":  "Widgets/Toggle/Other",
	} {
		stories, err := ParseCSF(file, "stories", source)
		require.NoError(t, err, file)
		require.Len(t, stories, 1, file)
		assert.Equal(t, want, stories[0].Title)
	}
	for _, file := range []string{"/Story.stories.ts", "stories/NotCSF.ts", "stories/Story.stories.mdx"} {
		_, err := ParseCSF(file, "stories", source)
		require.Error(t, err, file)
	}
}

func TestParseCSFLexicalBoundaries(t *testing.T) {
	source := []byte("/* export const Fake = {}; */\nexport default { 'title': 'Don\\'s Button' }; export const Default = {}; // EOF")
	stories, err := ParseCSF("stories/Button.stories.ts", "stories", source)
	require.NoError(t, err)
	require.Len(t, stories, 1)
	assert.Equal(t, "don-s-button--default", stories[0].ID)
	// JavaScript identity escapes are valid string literals.
	escaped, err := ParseCSF("stories/Button.stories.ts", "stories", []byte("export default { title: '\\q' }; export const Primary = {};"))
	require.NoError(t, err)
	require.Len(t, escaped, 1)
	assert.Equal(t, "q--primary", escaped[0].ID)
	for _, tc := range []struct {
		source []byte
		reason string
	}{
		{[]byte{0xff}, "UTF-8"},
		{make([]byte, maxSourceBytes+1), "2 MiB"},
		{[]byte("/* bad"), "block comment"},
		{[]byte("}"), "closing delimiter"},
		{[]byte("export default {"), "unclosed"},
		{[]byte(strings.Repeat("(", maxNesting+1) + strings.Repeat(")", maxNesting+1)), "nesting"},
		{[]byte("export default { title: 'bad\n' };"), "unterminated"},
		{[]byte("export default { title: 'bad"), "unterminated"},
		{[]byte("export default { title: '\\uZZZZ' };"), "title"},
	} {
		_, err := ParseCSF("stories/Button.stories.ts", "stories", tc.source)
		assert.ErrorContains(t, err, tc.reason)
	}
}

func TestParseCSFRejectsExecutableBlocksAndAccessors(t *testing.T) {
	for _, tc := range []struct{ source, reason string }{
		{"const meta={title:'Old'}; export default meta; if (true) {meta.title='New';} export const Demo={};", "executable"},
		{"export default {play:()=>{}}; export const Demo={}; {Demo.play=undefined;}", "executable"},
		{"export default {}; export const Demo={}; try { Demo.play=()=>{}; } catch (e) {}", "executable"},
		{"export default {play:()=>{}}; export const Demo={get play(){return undefined;}};", "accessor"},
		{"export default {get title(){return 'Computed';}}; export const Demo={};", "accessor"},
		{"export default {}; export const Demo={set ['play'](value){}};", "accessor"},
	} {
		result, err := ParseCSF("stories/Button.stories.tsx", "stories", []byte(tc.source))
		require.ErrorContains(t, err, tc.reason, tc.source)
		require.Nil(t, result)
	}
	stories, err := ParseCSF("stories/Button.stories.tsx", "stories", []byte("import { Marker } from './marker'; export default {title:'Static',get:Marker}; export const Demo={play(){}, get(){}};"))
	require.NoError(t, err)
	require.Equal(t, []Story{{ID: "static--demo", Title: "Static", Export: "Demo", HasPlay: true}}, stories)
}

func TestParseCSFDoesNotTreatComparisonsAsMutations(t *testing.T) {
	source := []byte("const meta={title:'Name'}; export default meta; const same=meta.title=='Name'; const fits=meta.title>='A'; export const Demo={};")
	stories, err := ParseCSF("stories/Example.stories.ts", "stories", source)
	require.NoError(t, err)
	require.Equal(t, []Story{{ID: "name--demo", Title: "Name", Export: "Demo"}}, stories)
}

func TestParseCSFRejectsOpaqueJSXSideEffects(t *testing.T) {
	source := []byte("const meta={title:'Old'}; export default meta; const changed=<div>{meta.title='New'}</div>; export const Demo={};")
	stories, err := ParseCSF("stories/Example.stories.tsx", "stories", source)
	require.ErrorContains(t, err, "mutation")
	assert.Nil(t, stories)
}

func TestParseCSFInspectsExpressionsThatStartLikeDeclarations(t *testing.T) {
	const setup = "const meta={title:'Old'}; export default meta; "
	for _, statement := range []string{
		"import(meta.title='New').catch(()=>{});",
		"import.meta.use(meta);",
		"type(meta.title='New');",
		"type in (meta.title='New');",
		"interface(meta.title='New');",
		"type\nmeta.title='New';",
		"import './side-effect'\nmeta.title='New';",
		"import data from './data.json' with {type:'json'}\nmeta.title='New';",
		"type Props = string\nmeta.title='New';",
		"type Props = {\na: string\n}\n(meta.title='New');",
		"interface Props { a: string }\nmeta.title='New';",
		"export type { Props } from './props'\nmeta.title='New';",
	} {
		stories, err := ParseCSF("stories/Example.stories.ts", "stories", []byte(setup+statement+" export const Demo={};"))
		require.ErrorContains(t, err, "mutation", statement)
		assert.Nil(t, stories, statement)
	}
}

func TestParseCSFSkipsDeclarationsAroundStaticStories(t *testing.T) {
	source := []byte(`import type { Meta, StoryObj } from '@storybook/react'
import data from './data.json' with { type: 'json' }
import './styles.css'
const meta = { title: 'Name' } satisfies Meta
export default meta
type Story = StoryObj<
  typeof meta
>
type Choice =
  | 'one'
  | Pick<Story, 'args'>
export interface Extra<T> extends Base<T> { value: T }
interface Plain { value: string }
export type { Props } from './props'
type
export const Demo = {}
`)
	stories, err := ParseCSF("stories/Example.stories.ts", "stories", source)
	require.NoError(t, err)
	require.Equal(t, []Story{{ID: "name--demo", Title: "Name", Export: "Demo"}}, stories)
}
