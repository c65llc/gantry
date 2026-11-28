// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package core

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
	"github.com/c65llc/gantry/internal/symbols"
)

// symbolFixtures are one test file per language, each with a test that
// sits in a scope and one that does not.
var symbolFixtures = []struct {
	path, text string
	want       []Symbol
}{
	{
		path: "tests/ios/TabsUITests.swift",
		text: "import XCTest\n\nfinal class TabsUITests: XCTestCase {\n    func testSelected() throws {}\n\n    @Test(\"named\")\n    func marked() {}\n}\nfunc testTop() {}\n",
		want: []Symbol{{"TabsUITests.testSelected", 3}, {"testTop", 8}, {"TabsUITests.marked", 6}},
	},
	{
		path: "tests/android/TabsTest.kt",
		text: "package example\n\nclass TabsTest {\n    @Test\n    fun selectedTabIsMarked() {}\n\n    @Test fun `drops below the fold`() {}\n}\n",
		want: []Symbol{{"TabsTest.selectedTabIsMarked", 4}, {"TabsTest.drops below the fold", 6}},
	},
	{
		path: "tests/web/tabs.test.ts",
		text: "describe('tabs', () => {\n  it('shows the selected tab', () => {});\n});\ntest(\"top level\", () => {});\n",
		want: []Symbol{{"tabs › shows the selected tab", 1}, {"top level", 3}},
	},
	{
		path: "tests/windows/TabsTests.cs",
		text: "public class TabsTests\n{\n    [Fact]\n    public void SelectedTabIsMarked() {}\n\n    [TestMethod] public void Old() {}\n}\n",
		want: []Symbol{{"TabsTests.SelectedTabIsMarked", 3}, {"TabsTests.Old", 5}},
	},
}

func TestSymbolsLines(t *testing.T) {
	for _, fx := range symbolFixtures {
		t.Run(fx.path, func(t *testing.T) {
			got := Symbols(fx.path, fx.text, "p")
			assert.Equal(t, fx.want, got)
			lines := strings.Split(fx.text, "\n")
			for _, s := range got {
				bare := s.Name[strings.LastIndex(s.Name, ".")+1:]
				if i := strings.LastIndex(bare, " › "); i >= 0 {
					bare = bare[i+len(" › "):]
				}
				assert.Contains(t, lines[s.Line], bare, s.Name)
			}

			// Agreement: what Build indexes for the same file is exactly the
			// names Symbols gives and the bare test names that end them.
			idx, err := symbols.Build(project.MemFS{fx.path: []byte(fx.text)}, map[string][]string{"p": {"**/*"}})
			require.NoError(t, err)
			named := map[string]bool{}
			for _, s := range got {
				named[s.Name] = true
			}
			for name := range idx["p"] {
				if !named[name] {
					assert.True(t, slices.ContainsFunc(got, func(s Symbol) bool {
						return strings.HasSuffix(s.Name, "."+name) || strings.HasSuffix(s.Name, " › "+name)
					}), "Build indexes %q, which no Symbol names or ends", name)
				}
			}
			for _, s := range got {
				assert.True(t, idx["p"][s.Name], "Symbols gives %q, which Build does not index", s.Name)
			}
			assert.NotEmpty(t, slices.Collect(maps.Keys(idx["p"])))
		})
	}
}

func TestSymbolsNoneFor(t *testing.T) {
	swift := symbolFixtures[0]
	for name, got := range map[string][]Symbol{
		"no platform":        Symbols(swift.path, swift.text, ""),
		"unknown extension":  Symbols("tests/ios/Tabs.m", swift.text, "ios"),
		"invalid UTF-8":      Symbols(swift.path, swift.text+"\xff", "ios"),
		"too big":            Symbols(swift.path, swift.text+strings.Repeat(" ", 2<<20), "ios"),
		"no tests in a file": Symbols("a.ts", "const x = 1\n", "web"),
	} {
		assert.Equal(t, []Symbol{}, got, name)
		b, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `[]`, string(b), name)
	}
	b, err := json.Marshal(Symbols("a.ts", "it('x', f)", "web"))
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"x","line":0}]`, string(b))
}
