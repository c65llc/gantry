// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package format

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// leafAll lets every mapping go in flow style, so these tests exercise the
// formatter's comment and style handling with no record shape in the way.
func leafAll(root *yaml.Node, leaves leafSet) {
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			leaves[n] = true
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	for _, c := range root.Content {
		walk(c)
	}
}

func plainFormat(src string) ([]byte, error) {
	return formatYAML([]byte(src), "yaml", leafAll)
}

// mustSettle formats src twice and requires the second pass to change nothing.
func mustSettle(t *testing.T, name, src, want string) {
	t.Helper()
	got, err := plainFormat(src)
	require.NoError(t, err, name)
	assert.Equal(t, want, string(got), name)
	again, err := plainFormat(string(got))
	require.NoError(t, err, name)
	assert.Equal(t, want, string(again), name)
}

func TestFormatPreservesComments(t *testing.T) {
	src := `# document head

# head of the key
screens: # screens line
  # entry head
  a: # entry line
    area: x # area line
    layout:
      # item head
      - kind: header # kind line
        label: Day
        # item foot
      # flow head
      - {region: add, kind: primary-action} # flow line
  # entry foot, read as the next entry's head
  b:
    title: Week
# document foot
`
	got, err := plainFormat(src)
	require.NoError(t, err)
	for _, c := range []string{"# document head", "# head of the key", "# screens line", "# entry head",
		"# entry line", "# area line", "# item head", "# kind line", "# item foot", "# flow head",
		"# flow line", "# entry foot, read as the next entry's head", "# document foot"} {
		assert.Contains(t, string(got), c)
	}
	again, err := plainFormat(string(got))
	require.NoError(t, err)
	assert.Equal(t, string(got), string(again))
}

func TestFormatCommentPlacement(t *testing.T) {
	long := "[aaaaaaaaaa, bbbbbbbbbb, cccccccccc, dddddddddd, eeeeeeeeee, ffffffffff, gggggggggg, hhhhhhhhhh, iiiiiiiiii]"
	for name, tc := range map[string]struct{ src, want string }{
		"key foot under a list that goes block": {
			"a:\n  l: " + long + "\n  # foot\nz: 1\n",
			"a:\n  l:\n    - aaaaaaaaaa\n    - bbbbbbbbbb\n    - cccccccccc\n    - dddddddddd\n    - eeeeeeeeee\n" +
				"    - ffffffffff\n    - gggggggggg\n    - hhhhhhhhhh\n    - iiiiiiiiii\n    # foot\nz: 1\n",
		},
		"foot of a top-level flow mapping": {
			"{a: 1, b: [x]}\n# foot\n",
			"a: 1\nb: [x]\n\n# foot\n",
		},
		"foot of a flow mapping that goes block": {
			"l:\n  - {region: n, kind: nav, items: [{label: A}]}\n  # foot\n",
			"l:\n  - region: n\n    kind: nav\n    items:\n      - label: A\n        # foot\n",
		},
		"feet that meet": {
			"x:\n  l:\n    - a # c\n    # f1\n  # f2\n",
			"x:\n  l:\n    - a # c\n    # f1\n    # f2\n",
		},
		"line comment of a mapping whose first value is block": {
			"u:\n  - {path: {x: 1}} # c\n",
			"u:\n  - {path: {x: 1}} # c\n",
		},
		"line comment of nested lists": {
			"u:\n  - [[[a]]] # c\n",
			"u:\n  - - - [a] # c\n",
		},
		"line comment of a tagged block collection": {
			"a: !!seq [b: 1] # c\nd: !!map # e\n  f: 1\n",
			"a: !!seq\n  - b: 1 # c\nd: !!map\n  f: 1 # e\n",
		},
		"multi-line line comment": {
			"! #\n00\n\n0 #",
			"|- #\n  00\n  0\n\n#\n",
		},
		"paragraphs of a comment between entries": {
			"# one\n\n# two\na: 1\n\n# three\n\n# four\nb: 2\n",
			"# one\n\n# two\na: 1\n# three\n# four\nb: 2\n",
		},
		"trailing whitespace in comments": {
			"# head  \na: 1 # line\t\n",
			"# head\na: 1 # line\n",
		},
		"key comment on a flow value": {
			"a: # c\n  - b\n",
			"a: [b] # c\n",
		},
		"nulls": {
			"a:\n  -\n  - b\n",
			"a: [null, b]\n",
		},
	} {
		mustSettle(t, name, tc.src, tc.want)
	}
}

func TestFormatFlowStyleRules(t *testing.T) {
	wide := "{a: " + strings.Repeat("x", 95) + "}"
	for name, tc := range map[string]struct{ src, want string }{
		"a short mapping stays flow":       {"k: {a: 1, b: 2}\n", "k: {a: 1, b: 2}\n"},
		"a block mapping becomes flow":     {"k:\n  a: 1\n", "k: {a: 1}\n"},
		"a too-wide mapping goes block":    {"k: " + wide + "\n", "k:\n  a: " + strings.Repeat("x", 95) + "\n"},
		"a mapping with a comment stays":   {"k:\n  a: 1 # c\n", "k:\n  a: 1 # c\n"},
		"a mapping with a list goes block": {"k: {a: [1]}\n", "k:\n  a: [1]\n"},
		"an empty null stays block":        {"k:\n  a:\n", "k:\n  a:\n"},
	} {
		mustSettle(t, name, tc.src, tc.want)
	}
}

func TestFormatKeepsBlockScalars(t *testing.T) {
	// A folded scalar with a more-indented line does not survive the
	// encoder's folded style, so it is written double-quoted; a plain
	// literal keeps its style.
	got, err := plainFormat("a: >\n  0\n   0\nb: |\n  x\n  y\n")
	require.NoError(t, err)
	assert.Equal(t, "a: \"0\\n 0\\n\"\nb: |\n  x\n  y\n", string(got))
	// Keep chomping (|+) would swallow the blank line before a comment.
	got, err = plainFormat("|+\n\n#")
	require.NoError(t, err)
	assert.Equal(t, "\"\\n\"\n\n#\n", string(got))
}

func TestFormatMustSettle(t *testing.T) {
	// With no pass left to confirm the first one, formatting fails rather
	// than return output it has not seen settle.
	_, _, err := settle([]byte("content: docs\nversion: 1\n"), "yaml", configShape, 0)
	assert.ErrorContains(t, err, "formatting does not settle")
}

func TestFormatRefusesToDropComment(t *testing.T) {
	// yaml.v3 cannot write back comments inside nested empty flow lists.
	_, err := plainFormat("[[[]#\n]#\n]")
	assert.ErrorContains(t, err, "yaml: formatting would drop a comment: #")
}

func TestFormatEmptyKey(t *testing.T) {
	_, err := plainFormat("? \n: x\n")
	assert.ErrorContains(t, err, "not empty")
}

func TestSameData(t *testing.T) {
	noShape := func(*yaml.Node, leafSet) {}
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"a: 1\nb: [x, y]\n", "b:\n  - x\n  - y\na: 1 # c\n", true},
		{"", "---\n", true},
		{"!\n", "", true},
		{"a: 1\n", "a: '1'\n", false},
		{"a: x\n", "a: y\n", false},
		{"[x, y]\n", "[y, x]\n", false},
		{"[x]\n", "{x: 1}\n", false},
		{"a: [\n", "a: 1\n", false},
		{"a: 1\n", "a: [\n", false},
	} {
		assert.Equal(t, tc.same, sameData([]byte(tc.a), []byte(tc.b), noShape), "%q vs %q", tc.a, tc.b)
	}
}

func TestMissingComment(t *testing.T) {
	assert.Empty(t, missingComment([]byte("a: 1 # x\n"), []byte("# x\na: 1\n")))
	assert.Equal(t, "# y", missingComment([]byte("a: 1 # x\n# y\n"), []byte("a: 1 # x\n")))
	assert.Equal(t, "# x", missingComment([]byte("a: 1 # x\nb: 2 # x\n"), []byte("a: 1 # x\nb: 2\n")))
	assert.Equal(t, "", missingComment([]byte("a: [\n"), []byte("a: 1\n")), "unreadable input has no comments to lose")
}
