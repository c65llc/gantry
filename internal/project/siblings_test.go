// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/diag"
)

// airframeProject is base() with an airframe.yaml and the given extra files.
func airframeProject(cfg string, files MemFS) MemFS {
	m := base()
	m["airframe.yaml"] = []byte(cfg)
	for k, v := range files {
		m[k] = v
	}
	return m
}

// nested is a JSON object that opens n objects, each inside the last, with
// a token at the bottom.
func nested(n int) string {
	return strings.Repeat(`{"g":`, n-1) + `{"$value":"x"}` + strings.Repeat("}", n-1)
}

func TestAirframeReader(t *testing.T) {
	m := airframeProject("version: 1\n", MemFS{
		"design-system/base.tokens.json": []byte(`{
  "$description": "base",
  "$type": "color",
  "gray": {"$type": "color", "50": {"$value": "#fafafa", "$description": "x"}, "100": {"$value": "#eee"}},
  "space": {"sm": {"$value": "4px", "$extensions": {"a": {"$value": "ignored"}}}},
  "$extensions": {"x": {"$value": "ignored"}}
}`),
		"design-system/color/brand.tokens.json":  []byte(`{"brand": {"primary": {"$value": "#00f"}}}`),
		"design-system/themes/dark.tokens.json":  []byte(`{"gray": {"50": {"$value": "#111"}}, "brand": {"primary": {"$value": "#88f"}}}`),
		"design-system/components/tab-bar.yaml":  []byte("id: tab-bar\nname: Tab bar\n"),
		"design-system/components/button.yaml":   []byte("id: other-id\n"),
		"design-system/components/notes.txt":     []byte("not a component"),
		"design-system/components/sub/deep.yaml": []byte("id: deep\n"),
		"design-system/tokens.json":              []byte("{not read"),
	})
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.True(t, p.Siblings.Airframe)
	assert.Equal(t, map[string]bool{
		"gray-50": true, "gray-100": true, "space-sm": true, "brand-primary": true,
	}, p.Siblings.Tokens, "nested groups join with a hyphen, as Airframe names them; $-keys and themes add nothing")
	assert.Equal(t, map[string]bool{"tab-bar": true, "button": true}, p.Siblings.Components,
		"the file stem is the ID, even when id: differs; only components/*.yaml counts")
}

func TestAirframeReaderContentOverride(t *testing.T) {
	m := airframeProject("version: 1\ncontent: ui/ds/\n", MemFS{
		"ui/ds/a.tokens.json":         []byte(`{"a": {"$value": 1}}`),
		"ui/ds/components/card.yaml":  []byte("id: card\n"),
		"design-system/b.tokens.json": []byte(`{"b": {"$value": 1}}`),
	})
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"a": true}, p.Siblings.Tokens)
	assert.Equal(t, map[string]bool{"card": true}, p.Siblings.Components)
}

func TestAirframeReaderContentIsTheRoot(t *testing.T) {
	m := airframeProject("content: .\n", MemFS{
		"a.tokens.json":        []byte(`{"a": {"$value": 1}}`),
		"components/card.yaml": []byte("id: card\n"),
	})
	p, _, err := Load(m)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"a": true}, p.Siblings.Tokens)
	assert.Equal(t, map[string]bool{"card": true}, p.Siblings.Components)
}

func TestAirframeReaderMissingContent(t *testing.T) {
	p, ds, err := Load(airframeProject("version: 1\n", nil))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.NotNil(t, p.Siblings.Tokens)
	assert.Empty(t, p.Siblings.Tokens)
	assert.NotNil(t, p.Siblings.Components)
	assert.Empty(t, p.Siblings.Components)
}

func TestAirframeReaderMalformedFileIsOneInfo(t *testing.T) {
	m := airframeProject("version: 1\n", MemFS{
		"design-system/good.tokens.json":     []byte(`{"ok": {"$value": 1}}`),
		"design-system/bad.tokens.json":      []byte(`{"half": {"$value": `),
		"design-system/array.tokens.json":    []byte(`[1, 2]`),
		"design-system/components/good.yaml": []byte("id: good\n"),
		"design-system/components/bad.yaml":  []byte("id: [\n"),
	})
	p, ds, err := Load(m)
	require.NoError(t, err)
	require.Len(t, ds, 3)
	got := map[string]string{}
	for _, d := range ds {
		assert.Equal(t, "sibling-unreadable", d.Rule)
		assert.Equal(t, diag.Info, d.Severity)
		assert.Contains(t, d.Message, "ignoring the Airframe file")
		assert.NotContains(t, d.Message, "Starboard")
		got[d.File] = d.Message
	}
	assert.Contains(t, got, "design-system/bad.tokens.json")
	assert.Contains(t, got, "design-system/array.tokens.json")
	assert.Contains(t, got, "design-system/components/bad.yaml")
	assert.Equal(t, map[string]bool{"ok": true}, p.Siblings.Tokens)
	assert.Equal(t, map[string]bool{"good": true}, p.Siblings.Components)
}

func TestAirframeReaderBOM(t *testing.T) {
	p, ds, err := Load(airframeProject("", MemFS{
		"design-system/a.tokens.json": []byte("\xEF\xBB\xBF" + `{"a": {"$value": 1}}`),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"a": true}, p.Siblings.Tokens)
}

func TestAirframeReaderUnreadableConfig(t *testing.T) {
	for name, cfg := range map[string]string{
		"bad yaml":         "content: [\n",
		"escaping content": "content: ../x\n",
		"backslash":        "content: 'a\\b'\n",
	} {
		t.Run(name, func(t *testing.T) {
			p, ds, err := Load(airframeProject(cfg, MemFS{
				"design-system/a.tokens.json": []byte(`{"a": {"$value": 1}}`),
			}))
			require.NoError(t, err)
			require.Len(t, ds, 1)
			assert.Equal(t, "sibling-unreadable", ds[0].Rule)
			assert.Equal(t, "airframe.yaml", ds[0].File)
			assert.Contains(t, ds[0].Message, "ignoring airframe.yaml")
			assert.True(t, p.Siblings.Airframe)
			assert.Nil(t, p.Siblings.Tokens)
			assert.Nil(t, p.Siblings.Components)
		})
	}
}

func TestAirframeReaderAbsent(t *testing.T) {
	p, _, err := Load(base())
	require.NoError(t, err)
	assert.Nil(t, p.Siblings.Tokens)
	assert.Nil(t, p.Siblings.Components)
}

func TestAirframeAndStarboardTogether(t *testing.T) {
	m := airframeProject("content: [\n", MemFS{
		"starboard.yaml":          []byte("version: 1\n"),
		"docs/flows/screens.yaml": []byte("screens:\n  a.b:\n    layout: [{region: navigation, children: [{name: legacy}]}]\n"),
	})
	p, ds, err := Load(m)
	require.NoError(t, err)
	require.Len(t, ds, 1, "Airframe's trouble does not hide Starboard's registry")
	assert.Equal(t, map[string]bool{"navigation": true, "legacy": true}, p.Siblings.Screens["a.b"])
	assert.Nil(t, p.Siblings.Tokens)
}

func TestAirframeReaderLimits(t *testing.T) {
	t.Run("depth", func(t *testing.T) {
		p, ds, err := Load(airframeProject("", MemFS{
			"design-system/ok.tokens.json":   []byte(nested(maxTokenDepth)),
			"design-system/deep.tokens.json": []byte(nested(maxTokenDepth + 1)),
			"design-system/huge.tokens.json": []byte(`{"a": ` + strings.Repeat("[", 200000)),
		}))
		require.NoError(t, err)
		assert.Len(t, p.Siblings.Tokens, 1, "the file at the limit is read")
		assert.True(t, p.Siblings.Tokens[strings.Repeat("g-", maxTokenDepth-2)+"g"])
		files := map[string]string{}
		for _, d := range ds {
			assert.Equal(t, "sibling-unreadable", d.Rule)
			files[d.File] = d.Message
		}
		require.Len(t, files, 2)
		assert.Contains(t, files["design-system/deep.tokens.json"], "nested deeper than")
		assert.Contains(t, files["design-system/huge.tokens.json"], "deeper than")
	})
	t.Run("size", func(t *testing.T) {
		big := `{"a": {"$value": "` + strings.Repeat("x", maxAirframeFile) + `"}}`
		p, ds, err := Load(airframeProject("", MemFS{
			"design-system/big.tokens.json":     []byte(big),
			"design-system/small.tokens.json":   []byte(`{"s": {"$value": 1}}`),
			"design-system/components/big.yaml": []byte("id: x\nnote: " + strings.Repeat("y", maxAirframeFile) + "\n"),
		}))
		require.NoError(t, err)
		require.Len(t, ds, 2)
		for _, d := range ds {
			assert.Equal(t, "sibling-unreadable", d.Rule)
			assert.Contains(t, d.Message, "larger than 8 MiB")
		}
		assert.Equal(t, map[string]bool{"s": true}, p.Siblings.Tokens)
		assert.Empty(t, p.Siblings.Components)
	})
}

func TestAirframeReaderReadErrors(t *testing.T) {
	m := airframeProject("", MemFS{
		"design-system/a.tokens.json":     []byte(`{"a": {"$value": 1}}`),
		"design-system/b.tokens.json":     []byte(`{"b": {"$value": 1}}`),
		"design-system/components/c.yaml": []byte("id: c\n"),
	})
	t.Run("airframe.yaml itself is a hard error", func(t *testing.T) {
		_, _, err := Load(failFS{FS: m, name: "airframe.yaml"})
		assert.Error(t, err)
	})
	for _, name := range []string{"design-system", "design-system/b.tokens.json", "design-system/components/c.yaml"} {
		t.Run(name, func(t *testing.T) {
			p, ds, err := Load(failFS{FS: m, name: name})
			require.NoError(t, err)
			require.Len(t, ds, 1)
			assert.Equal(t, "sibling-unreadable", ds[0].Rule)
			assert.Equal(t, name, ds[0].File)
			assert.Equal(t, 1, p.Siblings.AirframeUnreadable)
			assert.NotNil(t, p.Siblings.Tokens)
		})
	}
}

func TestAirframeReaderSkipsVCSAndNodeModules(t *testing.T) {
	p, ds, err := Load(airframeProject("", MemFS{
		"design-system/a.tokens.json":                  []byte(`{"a": {"$value": 1}}`),
		"design-system/node_modules/x/b.tokens.json":   []byte(`not json`),
		"design-system/.git/c.tokens.json":             []byte(`not json`),
		"design-system/components/node_modules/d.yaml": []byte("id: [\n"),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"a": true}, p.Siblings.Tokens)
	assert.Empty(t, p.Siblings.Components)
	assert.False(t, IsAirframeSource("design-system", "design-system/node_modules/x/b.tokens.json"))
	assert.False(t, IsAirframeSource("design-system", "design-system/components/node_modules/d.yaml"))
}

func TestAirframeContent(t *testing.T) {
	for cfg, want := range map[string]string{
		"":                 "design-system",
		"version: 1\n":     "design-system",
		"content: ui/x/\n": "ui/x",
		"content: .\n":     ".",
	} {
		dir, why := AirframeContent([]byte(cfg))
		assert.Empty(t, why)
		assert.Equal(t, want, dir)
	}
	for _, cfg := range []string{"content: [\n", "content: ../x\n", "content: /abs\n", "content: 'a\\b'\n"} {
		dir, why := AirframeContent([]byte(cfg))
		assert.NotEmpty(t, why, cfg)
		assert.Empty(t, dir)
	}
}

func TestTokenValues(t *testing.T) {
	values, why := tokenValues([]byte(`{
  "a": {"$value": 1, "inner": {"$value": 2}},
  "list": [1, {"x": {"$value": 3}}, [[]]],
  "scalar": 4,
  "late": {"inner": {"$value": 5}, "$value": 6},
  "$value": 7
}`))
	assert.Empty(t, why)
	assert.Equal(t, map[string]tokenValue{"a": {base: "1"}, "late": {base: "6"}}, values,
		"a token's contents are not names, wherever its $value sits; arrays and scalars add none")

	for name, in := range map[string]string{
		"empty":            ``,
		"scalar root":      `3`,
		"array root":       `[]`,
		"trailing":         `{} {}`,
		"cut at a key":     `{"a"`,
		"cut at a group":   `{"a": {"b": `,
		"cut in $value":    `{"a": {"$value": [1, `,
		"cut in an array":  `{"a": [1, `,
		"cut in an object": `{"a": [{"b": `,
		"cut before a key": `{"a": [{`,
		"cut at a $key":    `{"a": {"$value"`,
		"bad syntax":       `{"a" 1}`,
		"cut at the end":   `{"a": 1`,
	} {
		t.Run(name, func(t *testing.T) {
			values, why := tokenValues([]byte(in))
			assert.NotEmpty(t, why)
			assert.Nil(t, values)
		})
	}
}

// lockFile is an airframe.lock.json of the given version listing names.
func lockFile(version string, names ...string) []byte {
	toks := make([]string, len(names))
	for i, n := range names {
		toks[i] = `{"name": "` + n + `", "type": "color", "tier": "semantic"}`
	}
	return []byte(`{"generated": "GENERATED by airframe", "version": ` + version +
		`, "extends": {"name": "reef-ui", "repo": "https://example.com/reef-ui.git", "commit": "abc"}` +
		`, "tokens": [` + strings.Join(toks, ", ") + `]}`)
}

func TestAirframeLockAddsBaseTokens(t *testing.T) {
	lock := `{"version": 1, "extends": {"name": "reef-ui"}, "tokens": [
  {"name": "accent", "type": "color", "tier": "semantic", "overridable": true},
  {"name": "azure-500", "type": "color", "tier": "primitive", "retired": true},
  {"name": "", "type": "color"},
  {"name": "ink", "type": "color", "tier": "semantic", "future": 1}
], "future": {}}`
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/app.tokens.json": []byte(`{"brand": {"$value": "#00f"}}`),
		"airframe.lock.json":            []byte(lock),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"brand": true, "accent": true, "azure-500": true, "ink": true}, p.Siblings.Tokens,
		"every base token is known, retired ones too, as a retired app token is; a nameless entry adds nothing")
	assert.Equal(t, 0, p.Siblings.AirframeUnreadable)
}

func TestAirframeLockAddsBaseComponents(t *testing.T) {
	lock := `{"version": 1, "extends": {"name": "reef-ui"}, "tokens": [], "components": ["button", "", "color-tag"]}`
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/components/card.yaml": []byte("id: card\n"),
		"airframe.lock.json":                 []byte(lock),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"card": true, "button": true, "color-tag": true}, p.Siblings.Components,
		"every base component the lock lists is known, as the app's own are; an empty ID adds nothing")
}

func TestAirframeLockAbsent(t *testing.T) {
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/app.tokens.json": []byte(`{"brand": {"$value": "#00f"}}`),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"brand": true}, p.Siblings.Tokens)
}

func TestAirframeLockWithoutContent(t *testing.T) {
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{"airframe.lock.json": lockFile("1", "ink")}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"ink": true}, p.Siblings.Tokens)
}

func TestAirframeLockIgnoredWithoutReadableConfig(t *testing.T) {
	p, ds, err := Load(airframeProject("content: [\n", MemFS{"airframe.lock.json": lockFile("1", "ink")}))
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, "airframe.yaml", ds[0].File)
	assert.Nil(t, p.Siblings.Tokens)
}

func TestAirframeLockUnreadable(t *testing.T) {
	for name, tc := range map[string]struct{ lock, why string }{
		"malformed":       {`{"version": 1, "tokens": [`, "unexpected EOF"},
		"not an object":   {`[1]`, "cannot unmarshal"},
		"wrong shape":     {`{"version": 1, "tokens": {"ink": {}}}`, "cannot unmarshal"},
		"trailing data":   {`{"version": 1, "tokens": []} {}`, "unexpected data after the JSON object"},
		"unknown version": {string(lockFile("2", "ink")), "version 2 is not supported; this Gantry reads version 1"},
		"no version":      {`{"tokens": [{"name": "ink"}]}`, "version 0 is not supported"},
	} {
		t.Run(name, func(t *testing.T) {
			p, ds, err := Load(airframeProject("version: 1\n", MemFS{
				"design-system/app.tokens.json": []byte(`{"brand": {"$value": "#00f"}}`),
				"airframe.lock.json":            []byte(tc.lock),
			}))
			require.NoError(t, err)
			require.Len(t, ds, 1)
			assert.Equal(t, "sibling-unreadable", ds[0].Rule)
			assert.Equal(t, diag.Info, ds[0].Severity)
			assert.Equal(t, "airframe.lock.json", ds[0].File)
			assert.Contains(t, ds[0].Message, "ignoring the Airframe lock: ")
			assert.Contains(t, ds[0].Message, tc.why)
			assert.Equal(t, map[string]bool{"brand": true}, p.Siblings.Tokens, "the app's own tokens still load")
			assert.Equal(t, 1, p.Siblings.AirframeUnreadable)
		})
	}
}

func TestAirframeLockTooLarge(t *testing.T) {
	big := lockFile("1", "ink")
	big = append(big, []byte(strings.Repeat(" ", maxAirframeFile))...)
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{"airframe.lock.json": big}))
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Contains(t, ds[0].Message, "larger than 8 MiB")
	assert.Empty(t, p.Siblings.Tokens)
}

func TestAirframeLockReadError(t *testing.T) {
	m := airframeProject("", MemFS{AirframeLock: lockFile("1", "ink")})
	p, ds, err := Load(failFS{FS: m, name: AirframeLock})
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, AirframeLock, ds[0].File)
	assert.Equal(t, 1, p.Siblings.AirframeUnreadable)
	assert.NotNil(t, p.Siblings.Tokens)
}

func TestStarboardComps(t *testing.T) {
	m := base()
	m["starboard.yaml"] = []byte("version: 1\n")
	m["docs/flows/screens.yaml"] = []byte(`screens:
  a.one:
    area: a
    comp: comps/one.png
    files: {ios: [ios/One.swift], web: [web/one.tsx, web/one.css]}
  a.two:
    status: {ios: proposed, web: shipped}
    comp: {phone: comps/two.png, web-wide: comps/two.html}
  a.three:
    status: proposed
    comp: comps/three.png
  a.four:
    status: {ios: proposed}
    comp: comps/four.png
  a.none: {}
`)
	p, ds, err := Load(m)
	require.NoError(t, err)
	require.Empty(t, ds)
	assert.Equal(t, "docs/flows/screens.yaml", p.Siblings.ScreensFile)
	assert.Equal(t, map[string]Comp{
		"a.one":   {All: "comps/one.png", Area: "a", Shipped: true},
		"a.two":   {Per: map[string]string{"phone": "comps/two.png", "web-wide": "comps/two.html"}, Shipped: true},
		"a.three": {All: "comps/three.png"},
		"a.four":  {All: "comps/four.png"},
	}, p.Siblings.Comps)
	assert.Equal(t, map[string]map[string][]string{"a.one": {"ios": {"ios/One.swift"}, "web": {"web/one.tsx", "web/one.css"}}}, p.Siblings.Files)
	assert.Equal(t, "proposed", p.Siblings.Statuses["a.four"].For("ios"))
	assert.Equal(t, "shipped", p.Siblings.Statuses["a.four"].For("web"))
	assert.Equal(t, "proposed", p.Siblings.Statuses["a.three"].For("web"))
	assert.Equal(t, "shipped", p.Siblings.Statuses["a.none"].For("web"))
	assert.Equal(t, "comps/two.png", p.Siblings.Comps["a.two"].For("phone"))
	assert.Empty(t, p.Siblings.Comps["a.two"].For("tablet"))
	assert.Equal(t, "comps/one.png", p.Siblings.Comps["a.one"].For("tablet"))
}

func TestStarboardCompsUnreadable(t *testing.T) {
	for _, src := range []string{
		"screens:\n  a:\n    comp: [x]\n",
		"screens:\n  a:\n    status: [x]\n",
	} {
		m := base()
		m["starboard.yaml"] = []byte("version: 1\n")
		m["docs/flows/screens.yaml"] = []byte(src)
		p, ds, err := Load(m)
		require.NoError(t, err)
		require.Len(t, ds, 1, src)
		assert.Equal(t, "sibling-unreadable", ds[0].Rule)
		assert.Nil(t, p.Siblings.Comps)
	}
}

func TestAirframeReaderMoreProjects(t *testing.T) {
	m := airframeProject("version: 1\n", MemFS{
		"design-system/a.tokens.json":               []byte(`{"site": {"$value": 1}}`),
		"web/app/airframe.yaml":                     []byte("content: tokens\n"),
		"web/app/tokens/chrome.tokens.json":         []byte(`{"chrome": {"bg": {"$value": 1}}}`),
		"web/app/tokens/components/toolbar.yaml":    []byte("id: toolbar\n"),
		"web/app/airframe.lock.json":                []byte(`{"version": 1, "tokens": [{"name": "base-gray"}]}`),
		"web/app/design-system/ignored.tokens.json": []byte(`{"ignored": {"$value": 1}}`),
		"design-system/components/card.yaml":        []byte("id: card\n"),
	})
	m["gantry.yaml"] = append(m["gantry.yaml"], []byte("airframe: [., web/app]\n")...)
	p, ds, err := Load(m)
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, map[string]bool{"site": true, "chrome-bg": true, "base-gray": true}, p.Siblings.Tokens,
		"each project's content directory and lock")
	assert.Equal(t, map[string]bool{"card": true, "toolbar": true}, p.Siblings.Components)
	assert.Equal(t, "design-system or web/app/tokens", p.Siblings.AirframeDir)

	// A named folder with no airframe.yaml is an info; the others still load.
	m["gantry.yaml"] = append(base()["gantry.yaml"], []byte("airframe: [., apps/none]\n")...)
	p, ds, err = Load(m)
	require.NoError(t, err)
	require.Len(t, ds, 1)
	assert.Equal(t, "sibling-unreadable", ds[0].Rule)
	assert.Equal(t, diag.Info, ds[0].Severity)
	assert.Equal(t, "apps/none/airframe.yaml", ds[0].File)
	assert.True(t, p.Siblings.Tokens["site"])
	assert.False(t, p.Siblings.Tokens["chrome-bg"])
	assert.Equal(t, 1, p.Siblings.AirframeUnreadable)

	// Naming only another folder leaves the root's airframe.yaml out.
	m["gantry.yaml"] = append(base()["gantry.yaml"], []byte("airframe: [web/app]\n")...)
	p, _, err = Load(m)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"chrome-bg": true, "base-gray": true}, p.Siblings.Tokens)
}
