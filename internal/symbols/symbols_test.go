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
