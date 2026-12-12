// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package symbols

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

// build indexes one file as platform p.
func build(t *testing.T, name, src string) map[string]bool {
	t.Helper()
	idx, err := Build(project.MemFS{name: []byte(src)}, map[string][]string{"p": {"**/*"}})
	require.NoError(t, err)
	return idx["p"]
}

func TestSwiftDecl(t *testing.T) {
	got := build(t, "T.swift", "final class SourcesRailIOSTests: XCTestCase { func testPlacesLeads() {} }\n")
	assert.True(t, got["SourcesRailIOSTests.testPlacesLeads"])
	assert.True(t, got["testPlacesLeads"])
	assert.NotContains(t, got, "SourcesRailIOSTests")
}

func TestSwiftScopeAndTestMacro(t *testing.T) {
	src := `struct A {
    func testOne() {}
    func helper() {}
}
struct B {
    @Test func two() {}
    @Test("named")
    func three() {}
    class func notAScope() {}
    func testFour() {}
}
func testTop() {}
`
	got := build(t, "T.swift", src)
	for _, want := range []string{"A.testOne", "testOne", "B.two", "two", "B.three", "B.testFour", "testTop"} {
		assert.True(t, got[want], want)
	}
	assert.False(t, got["helper"])
	assert.False(t, got["A.testTop"], "a top-level func is outside the struct")
	assert.False(t, got["func.testFour"])
}

func TestKotlinBacktickTest(t *testing.T) {
	got := build(t, "T.kt", "class RailTest {\n    @Test fun `drops below the fold`() {}\n    @Test\n    fun plain() {}\n    fun notATest() {}\n}\n")
	assert.True(t, got["drops below the fold"])
	assert.True(t, got["RailTest.drops below the fold"])
	assert.True(t, got["RailTest.plain"])
	assert.True(t, got["plain"])
	assert.False(t, got["notATest"])
}

func TestTSDescribeIt(t *testing.T) {
	src := "describe('rail', () => {\n  it('places leads', () => {})\n  test(\"drops\", () => {})\n})\nit('top level', () => {})\n"
	got := build(t, "a.test.ts", src)
	for _, want := range []string{"rail › places leads", "places leads", "rail › drops", "drops", "top level"} {
		assert.True(t, got[want], want)
	}
	assert.False(t, got["rail › top level"])
	pw := build(t, "a.spec.ts", "test.describe('rail', () => {\n  test('places', async () => {})\n})\n")
	assert.True(t, pw["rail › places"])
	assert.True(t, build(t, "a.tsx", "it('x', f)")["x"])
	assert.True(t, build(t, "a.js", "test('y', f)")["y"])
	// node:test and ESM projects name their tests .mjs, .cjs, .mts or .cts.
	for _, name := range []string{"a.test.mjs", "a.test.cjs", "a.test.mts", "a.test.cts", "a.test.jsx"} {
		assert.True(t, build(t, name, "test('z', f)")["z"], name)
	}
}

func TestCSharpFact(t *testing.T) {
	src := "public class RailTests\n{\n    [Fact]\n    public void PlacesLeads() {}\n\n    [Theory]\n    [InlineData(1)]\n    public void Many(int n) {}\n\n    [TestMethod] public void Old() {}\n    public void Helper() {}\n}\n"
	got := build(t, "T.cs", src)
	for _, want := range []string{"RailTests.PlacesLeads", "PlacesLeads", "RailTests.Many", "Many", "RailTests.Old"} {
		assert.True(t, got[want], want)
	}
	assert.False(t, got["Helper"])
}

func TestRustModTest(t *testing.T) {
	src := "mod outer {\n    mod inner {\n        #[test]\n        fn leads() {}\n    }\n    #[test]\n    fn top() {}\n    fn helper() {}\n}\n"
	got := build(t, "lib.rs", src)
	for _, want := range []string{"outer::inner::leads", "leads", "outer::top", "top"} {
		assert.True(t, got[want], want)
	}
	assert.False(t, got["helper"])
}

func TestBuildPerPlatformAndSkips(t *testing.T) {
	big := "func testBig() {}\n" + strings.Repeat("x", maxFileBytes)
	fsys := project.MemFS{
		"mac/A.swift":   []byte("func testMac() {}"),
		"ios/B.swift":   []byte("func testIOS() {}"),
		"ios/Bad.swift": []byte("func testBad() {}\xff"),
		"ios/Big.swift": []byte(big),
		"ios/note.txt":  []byte("func testTxt() {}"),
	}
	idx, err := Build(fsys, map[string][]string{"macos": {"mac/**"}, "ios": {"ios/**", "ios/*.swift"}, "none": {"zzz/**"}})
	require.NoError(t, err)
	assert.True(t, idx["macos"]["testMac"])
	assert.False(t, idx["macos"]["testIOS"])
	assert.True(t, idx["ios"]["testIOS"])
	assert.False(t, idx["ios"]["testBad"], "invalid UTF-8 is skipped")
	assert.False(t, idx["ios"]["testBig"], "over 2 MiB is skipped")
	assert.False(t, idx["ios"]["testTxt"], "unknown extension")
	assert.NotNil(t, idx["none"], "a platform with no matches still has an entry")
	assert.Empty(t, idx["none"])
}

func TestBuildBadGlob(t *testing.T) {
	_, err := Build(project.MemFS{}, map[string][]string{"p": {"[x"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[x")
}

func TestBuildUnreadableFileIsSkipped(t *testing.T) {
	// A directory named like a source file matches no file.
	idx, err := Build(project.MemFS{"d.swift/x.txt": []byte("x")}, map[string][]string{"p": {"**/*.swift"}})
	require.NoError(t, err)
	assert.Empty(t, idx["p"])
}

func TestDeclarationsAgreeWithBuild(t *testing.T) {
	for name, src := range map[string]string{
		"T.swift": "struct A {\n    func testOne() {}\n}\nfunc testTop() {}\n",
		"T.kt":    "class RailTest {\n    @Test fun `drops below`() {}\n}\n",
		"a.ts":    "describe('rail', () => {\n  it('places', () => {})\n})\n",
		"T.cs":    "public class R\n{\n    [Fact]\n    public void P() {}\n}\n",
		"t.rs":    "mod a {\n    mod b {\n        #[test]\n        fn c() {}\n    }\n}\n",
	} {
		got := Declarations(name, src)
		require.NotEmpty(t, got, name)
		want := build(t, name, src)
		have := map[string]bool{}
		for _, d := range got {
			have[d.Name] = true
			assert.True(t, want[d.Name], "%s: %s is not indexed", name, d.Name)
			assert.Contains(t, strings.Split(src, "\n")[d.Line], bare(d.Name), name)
		}
		for sym := range want {
			if have[sym] {
				continue
			}
			found := false
			for _, d := range got {
				found = found || strings.HasSuffix(d.Name, "."+sym) || strings.HasSuffix(d.Name, " › "+sym) || strings.HasSuffix(d.Name, "::"+sym)
			}
			assert.True(t, found, "%s: Build indexes %s, which no declaration names or ends", name, sym)
		}
	}
	assert.Equal(t, []Decl{{Name: "a::b::c", Bare: "c", Line: 3}}, Declarations("t.rs", "mod a {\n    mod b {\n        #[test]\n        fn c() {}\n    }\n}\n"))
}

func TestDeclarationsSkipWhatBuildSkips(t *testing.T) {
	assert.Nil(t, Declarations("T.m", "func testA() {}"))
	assert.Nil(t, Declarations("T.swift", "func testA() {}\xff"))
	assert.Nil(t, Declarations("T.swift", "func testA() {}"+strings.Repeat(" ", maxFileBytes)))
	assert.Equal(t, []Decl{{Name: "testA", Bare: "testA", Line: 0}}, Declarations("T.swift", "func testA() {}"))
}

// bare is a declaration's test name without its scopes.
func bare(name string) string {
	for _, sep := range []string{".", "::", " › "} {
		if i := strings.LastIndex(name, sep); i >= 0 {
			name = name[i+len(sep):]
		}
	}
	return name
}

func TestHasMatchesALoopTitle(t *testing.T) {
	src := "for (const scheme of [\"light\", \"dark\"]) {\n" +
		"  test(`a row reads in ${scheme}`, () => {});\n" +
		"}\n" +
		"describe(`at ${w} px`, () => { it(`fits ${n} cards`, () => {}); });\n" +
		"test(\"plain\", () => {});\n" +
		"test(\"costs ${\", () => {});\n"
	idx, err := Build(project.MemFS{"a.spec.ts": []byte(src)}, map[string][]string{"web": {"**/*.ts"}})
	require.NoError(t, err)
	for _, ref := range []string{
		"a row reads in light", "a row reads in dark", "a row reads in ${scheme}",
		"at 375 px › fits 3 cards", "fits 3 cards", "plain", "costs ${",
	} {
		assert.True(t, idx.Has("web", ref), ref)
	}
	for _, ref := range []string{
		"a row reads in ", "a row reads", "b row reads in dark", "a row reads",
		"at 375 px › fits 3 rows", "plainer", "costs $5",
	} {
		assert.False(t, idx.Has("web", ref), ref)
	}
	assert.False(t, idx.Has("ios", "plain"), "another platform's tests")
	assert.False(t, Index(nil).Has("web", "plain"))
}
