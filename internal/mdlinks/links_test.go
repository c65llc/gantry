// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package mdlinks

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRebaseMarkdownDestinations(t *testing.T) {
	const from = "docs/design/rulings/rule.md"
	const to = "docs/design/generated/platforms/ios.md"
	src := "[guide](../../adr/a.md#section) ![frame](<images/some frame.png> \"A frame\")\n" +
		"[nested label [one]](doc(a).md?q=one#two) [escaped](a\\(b\\).md 'title') [dir](./images/)\n" +
		"[ref]: <../references.md>\n\n" +
		"[outside](https://example.com) [root](/root.md) [anchor](#intro) [query](?mode=all)\n" +
		"`[literal](do-not-check)` \\[literal](do-not-check)\n" +
		"~~~md\n[literal](do-not-check)\n~~~\n"
	want := "[guide](../../../adr/a.md#section) ![frame](<../../rulings/images/some frame.png> \"A frame\")\n" +
		"[nested label [one]](../../rulings/doc(a).md?q=one#two) [escaped](../../rulings/a\\(b\\).md 'title') [dir](../../rulings/images/)\n" +
		"[ref]: <../../references.md>\n\n" +
		"[outside](https://example.com) [root](/root.md) [anchor](#intro) [query](?mode=all)\n" +
		"`[literal](do-not-check)` \\[literal](do-not-check)\n" +
		"~~~md\n[literal](do-not-check)\n~~~\n"
	assert.Equal(t, want, Rebase(src, from, to))
	assert.Equal(t, src, Rebase(src, from, "docs/design/rulings/other.md"))
}

func TestResolveRelativePath(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"../guide/a%20b.md?v=1#heading", "docs/guide/a b.md"},
		{"a\\(b\\).md", "docs/rulings/a(b).md"},
		{"a\\#b.md", "docs/rulings/a#b.md"},
		{"percent%.md", "docs/rulings/percent%.md"},
		{"./", "docs/rulings"},
	} {
		path, ok := Resolve(tc.raw, "docs/rulings/rule.md")
		assert.True(t, ok, tc.raw)
		assert.Equal(t, tc.want, path, tc.raw)
	}
	for _, raw := range []string{"/root", "//external/a", "https://external/a", "mailto:docs@external", "#heading", "?v=1", ""} {
		_, ok := Resolve(raw, "docs/rulings/rule.md")
		assert.False(t, ok, raw)
	}
}

func TestFindMalformedAndTitles(t *testing.T) {
	for _, text := range []string{
		"plain text", "[", "[name]", "[name](", "[name](<bad\n> )", "[name](broken target)",
		"[name](<bad<target>)", "[name](broken(target )", "[name](name.md \"unterminated",
		"[name](name.md \"quoted\" extra)", "[name](<name.md>\"title\")", "][name]: x(",
	} {
		assert.Empty(t, Find(text), text)
	}
	text := "[name](first.md (title)) [name](second.md \"[not a link](third.md)\")"
	var paths []string
	for _, d := range Find(text) {
		paths = append(paths, text[d.Start:d.End])
	}
	assert.Equal(t, []string{"first.md", "second.md"}, paths)
}

func TestRelativeDirectoryAndColon(t *testing.T) {
	assert.Equal(t, ".", Relative("a/b.md", "a"))
	assert.Equal(t, "[item](./x:y.md)", Rebase("[item](../out/x:y.md)", "in/one.md", "out/two.md"))
}

func TestFindSkipsIndentedCode(t *testing.T) {
	text := "paragraph\n\n    [code](first.md)\n\t[code](second.md)\n\n" +
		"1. [first](real.md)\n\n   [wrapped](continuation.md)\n\n" +
		"       [nested code](fake.md)\n\n- [last](list.md)"
	var got []string
	for _, d := range Find(text) {
		got = append(got, text[d.Start:d.End])
	}
	assert.Equal(t, []string{"real.md", "continuation.md", "list.md"}, got)
}

func TestReferenceDefinitionNeedsAValidTail(t *testing.T) {
	text := "[note]: this is ordinary prose\n[r]: <a path.md> 'title'\n[end]: last.md"
	var got []string
	for _, d := range Find(text) {
		got = append(got, text[d.Start:d.End])
	}
	assert.Equal(t, []string{"a path.md", "last.md"}, got)
}

func TestLinkFigmaCitationsPreservesMarkdownLinksAndCode(t *testing.T) {
	input := "See @figma:Key/1:2, `@figma:Code/3:4`, [@figma:Linked/5:6](https://example.com), [@figma:Reference/7:8][id] and @figma:Malformed/bad."
	want := "See [@figma:Key/1:2](https://www.figma.com/design/Key?node-id=1-2), `@figma:Code/3:4`, [@figma:Linked/5:6](https://example.com), [@figma:Reference/7:8][id] and @figma:Malformed/bad."
	assert.Equal(t, want, LinkDesign(input, ""))
	assert.Equal(t, want, LinkDesign(want, ""))
}

func TestLinkFigmaKeepsEmphasisAndNormalizesURL(t *testing.T) {
	assert.Equal(t, "**[@figma:Key/1:2](https://www.figma.com/design/Key?node-id=1-2)**", LinkDesign("**@figma:Key/1:2**", ""))
	assert.Equal(t, "[@figma:Key/1:2](https://www.figma.com/design/Key?node-id=1-2)", LinkDesign("https://figma.com/file/Key?node-id=1-2", ""))
	assert.Equal(t, "https://figma.com/file/Key?node-id=bad", LinkDesign("https://figma.com/file/Key?node-id=bad", ""))
}

func TestSketchDesignLabelsPreserveMarkdownAndEncodedFrameText(t *testing.T) {
	actual := LinkDesign("See @sketch:design/file.sketch#Name%20%60%60%20one. `@sketch:design/file.sketch#ignore`", "")
	assert.Equal(t, "See Sketch frame ``` Name `` one ``` in ` design/file.sketch `. `@sketch:design/file.sketch#ignore`", actual)
	assert.Equal(t, "Sketch frame ` Probe Frame ` in ` design/file.sketch `", LinkDesign("@sketch:design/file.sketch#Probe%20Frame", ""))
}
