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
	assert.Equal(t, []Fact{{"Value", "oklch(0.98 0.006 85)"}, {"Value in dark", "#111"}}, p.Siblings.TokenFacts("card"),
		"the dark value reaches a token whose alias the theme changes")
	assert.Equal(t, []Fact{{"Value", "16px"}}, p.Siblings.TokenFacts("gap"), "the first file wins, and a theme that agrees adds nothing")
	assert.Equal(t, []Fact{{"Value", "#111"}, {"Value in dark", "oklch(0.98 0.006 85)"}}, p.Siblings.TokenFacts("ink"), "a mode of the token's own")
	assert.Empty(t, p.Siblings.TokenFacts("loop"))
	assert.Empty(t, p.Siblings.TokenFacts("lost"))
	assert.Empty(t, p.Siblings.TokenFacts("unknown"))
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
	assert.Equal(t, []Fact{{"Value", "300ms"}, {"Value in reduced", "0ms"}}, p.Siblings.TokenFacts("fade"),
		"the mode's file is read first, and still gives no default")
	assert.Empty(t, p.Siblings.TokenFacts("blink"), "a file for two modes at once says neither one's value")
	assert.Equal(t, []Fact{{"Value", "5ms"}}, p.Siblings.TokenFacts("still"), "an extension of another shape names no mode")
}
