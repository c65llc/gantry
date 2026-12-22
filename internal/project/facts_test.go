// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenFactsFollowAliasesInEachTheme(t *testing.T) {
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/tokens/a.tokens.json": []byte(`{
  "sand": {"50": {"$value": {"colorSpace": "oklch", "components": [0.98, 0.006, 85]}}, "950": {"$value": "#111"}},
  "surface": {"$value": "{sand.50}"},
  "card": {"$value": "{surface}"},
  "gap": {"$value": {"value": 16, "unit": "px"}},
  "loop": {"$value": "{pool}"}, "pool": {"$value": "{loop}"},
  "lost": {"$value": "{gone.away}"},
  "ink": {"$value": "{sand.950}", "$extensions": {"com.c65llc.airframe": {"modes": {"appearance:dark": "{sand.50}", "appearance:dark+density:compact": "#222"}}}}
}`),
		"design-system/tokens/b.tokens.json":    []byte(`{"gap": {"$value": "second"}}`),
		"design-system/themes/dark.tokens.json": []byte(`{"surface": {"$value": "{sand.950}"}, "gap": {"$value": {"value": 16, "unit": "px"}}}`),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, []Fact{{Label: "Value", Value: "oklch(0.98 0.006 85)", Color: "oklch(0.98 0.006 85)"}, {Label: "Value in dark", Value: "#111", Color: "#111"}}, p.Siblings.TokenFacts("card"),
		"the dark value reaches a token whose alias the theme changes")
	assert.Equal(t, []Fact{{Label: "Value", Value: "16px"}}, p.Siblings.TokenFacts("gap"), "the first file wins, and a theme that agrees adds nothing")
	assert.Equal(t, []Fact{{Label: "Value", Value: "#111", Color: "#111"}, {Label: "Value in dark", Value: "oklch(0.98 0.006 85)", Color: "oklch(0.98 0.006 85)"}}, p.Siblings.TokenFacts("ink"), "a mode of the token's own")
	assert.Empty(t, p.Siblings.TokenFacts("loop"))
	assert.Empty(t, p.Siblings.TokenFacts("lost"))
	assert.Empty(t, p.Siblings.TokenFacts("unknown"))
}

func TestAColourFactIsOneCSSCanPaint(t *testing.T) {
	p, _, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/tokens/a.tokens.json": []byte(`{
  "ink": {"$value": "#111"},
  "p3": {"$value": {"colorSpace": "display-p3", "components": [1, 0, 0.5]}},
  "wash": {"$value": {"colorSpace": "oklch", "from": "{ink}", "components": ["l", "calc(c * 2)", "h"], "alpha": 0.1}},
  "tint": {"$value": {"colorSpace": "srgb", "from": "{wash}", "components": ["r", "g", "b"], "alpha": 0.5}},
  "named": {"$value": {"colorSpace": "oklch", "from": "red", "components": ["l", "c", "h"]}},
  "stray": {"$value": {"colorSpace": "oklch", "from": "{gap}", "components": ["l", "c", "h"]}},
  "self": {"$value": {"colorSpace": "oklch", "from": "{self}", "components": ["l", "c", "h"]}},
  "gap": {"$value": {"value": 4, "unit": "px"}}
}`),
		"design-system/themes/dark.tokens.json": []byte(`{"ink": {"$value": "#eee"}}`),
	}))
	require.NoError(t, err)
	colors := func(name string) []string {
		var out []string
		for _, f := range p.Siblings.TokenFacts(name) {
			out = append(out, f.Color)
		}
		return out
	}
	assert.Equal(t, []string{"#111", "#eee"}, colors("ink"))
	assert.Equal(t, []string{"color(display-p3 1 0 0.5)"}, colors("p3"))
	assert.Equal(t, []string{"oklch(from #111 l calc(c * 2) h / 0.1)", "oklch(from #eee l calc(c * 2) h / 0.1)"}, colors("wash"),
		"what it is derived from has another value in dark")
	assert.Equal(t, "color(from oklch(from #111 l calc(c * 2) h / 0.1) srgb r g b / 0.5)", colors("tint")[0])
	assert.Equal(t, []string{"oklch(from red l c h)"}, colors("named"))
	for _, name := range []string{"stray", "self", "gap"} {
		assert.Equal(t, []string{""}, colors(name), name)
	}
}

func TestShowValue(t *testing.T) {
	for want, in := range map[string]any{
		"Inter":                              "Inter",
		"1.5":                                1.5,
		"srgb(1 0 0 / 0.5)":                  map[string]any{"colorSpace": "srgb", "components": []any{1.0, 0.0, 0.0}, "alpha": 0.5},
		"srgb(1 0 0)":                        map[string]any{"colorSpace": "srgb", "components": []any{1.0, 0.0, 0.0}, "alpha": 1.0},
		`["Inter","sans-serif"]`:             []any{"Inter", "sans-serif"},
		"oklch(from ink-500 0.4 c * 0.95 h)": map[string]any{"colorSpace": "oklch", "from": "{ink.500}", "components": []any{0.4, "c * 0.95", "h"}},
		"oklch(from red 0.4 c h)":            map[string]any{"colorSpace": "oklch", "from": "red", "components": []any{0.4, "c", "h"}},
		`{"a":1}`:                            map[string]any{"a": 1.0},
	} {
		assert.Equal(t, want, showValue(in))
	}
	assert.Equal(t, strings.Repeat("é", maxFact)+"…", showValue(strings.Repeat("é", maxFact+1)))
}

func TestTokenFactsReadAFilesOwnMode(t *testing.T) {
	mode := func(key string) string { return `"$extensions": {"com.c65llc.airframe": {"mode": "` + key + `"}}` }
	p, ds, err := Load(airframeProject("version: 1\n", MemFS{
		"design-system/tokens/a.both.tokens.json":         []byte(`{` + mode("motion:reduced+appearance:dark") + `, "fade": {"$value": "1ms"}, "blink": {"$value": "1ms"}}`),
		"design-system/tokens/motion.reduced.tokens.json": []byte(`{` + mode("motion:reduced") + `, "fade": {"$value": "0ms"}}`),
		"design-system/tokens/motion.tokens.json":         []byte(`{"$extensions": {"com.c65llc.airframe": {"widget": "card"}}, "fade": {"$value": "300ms"}}`),
		"design-system/tokens/odd.tokens.json":            []byte(`{"$extensions": "none", "still": {"$value": "5ms"}}`),
	}))
	require.NoError(t, err)
	assert.Empty(t, ds)
	assert.Equal(t, []Fact{{Label: "Value", Value: "300ms"}, {Label: "Value in reduced", Value: "0ms"}}, p.Siblings.TokenFacts("fade"),
		"the mode's file is read first, and still gives no default")
	assert.Empty(t, p.Siblings.TokenFacts("blink"), "a file for two modes at once says neither one's value")
	assert.Equal(t, []Fact{{Label: "Value", Value: "5ms"}}, p.Siblings.TokenFacts("still"), "an extension of another shape names no mode")
}
