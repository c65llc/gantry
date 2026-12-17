// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const goodTrace = `{
  "version": 1,
  "reducedMotion": true,
  "screen": "cart.main",
  "state": "filled",
  "animations": [
    {"target": "button.checkout", "region": "checkout", "token": "checkout-push", "type": "transition",
     "property": "transform", "duration": 220, "delay": 0, "easing": "cubic-bezier(0.2, 0, 0, 1)"}
  ]
}`

func TestParseTraceShouldReadEveryField(t *testing.T) {
	tr, err := ParseTrace([]byte("\xEF\xBB\xBF" + goodTrace))
	require.NoError(t, err)
	assert.Equal(t, 1, tr.Version)
	assert.True(t, tr.ReducedMotion)
	assert.Equal(t, "cart.main", tr.Screen)
	assert.Equal(t, "filled", tr.State)
	require.Len(t, tr.Animations, 1)
	a := tr.Animations[0]
	assert.Equal(t, "checkout-push", a.Token)
	assert.Equal(t, "checkout", a.Region)
	assert.Equal(t, "transform", a.Property)
	assert.InDelta(t, 220, *a.Duration, 0)
	assert.InDelta(t, 0, *a.Delay, 0)
}

func TestParseTraceShouldAcceptAnEmptyAnimationList(t *testing.T) {
	tr, err := ParseTrace([]byte(`{"version": 1, "animations": []}`))
	require.NoError(t, err)
	assert.False(t, tr.ReducedMotion)
	assert.Empty(t, tr.Animations)
}

func TestParseTraceShouldRefuseBadTraces(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"not json":       {`nope`, "not a trace"},
		"unknown key":    {`{"version": 1, "animations": [], "colour": 1}`, "unknown field"},
		"trailing data":  {`{"version": 1, "animations": []} {}`, "unexpected data after"},
		"no version":     {`{"animations": []}`, "version is missing"},
		"wrong version":  {`{"version": 2, "animations": []}`, "version 2 is not one this Gantry reads"},
		"no animations":  {`{"version": 1}`, "animations is missing"},
		"no target":      {`{"version": 1, "animations": [{"target": " ", "duration": 1, "delay": 0, "easing": "ease"}]}`, "animations[0].target is missing"},
		"no duration":    {`{"version": 1, "animations": [{"target": "a", "delay": 0, "easing": "ease"}]}`, "animations[0].duration is missing"},
		"negative delay": {`{"version": 1, "animations": [{"target": "a", "duration": 1, "delay": -5, "easing": "ease"}]}`, "animations[0].delay is -5"},
		"bad type":       {`{"version": 1, "animations": [{"target": "a", "duration": 1, "delay": 0, "easing": "ease", "type": "tween"}]}`, `type is "tween"`},
		"bad easing":     {`{"version": 1, "animations": [{"target": "a", "duration": 1, "delay": 0, "easing": "bouncy"}]}`, `animations[0].easing: "bouncy" is not`},
		"bad steps":      {`{"version": 1, "animations": [{"target": "a", "duration": 1, "delay": 0, "easing": "steps(0)"}]}`, `animations[0].easing: "steps(0)"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseTrace([]byte(c.in))
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestParseEasingShouldReadCurvesAndKeywords(t *testing.T) {
	e, err := ParseEasing(" cubic-bezier(0.2, 0, 0, 1) ")
	require.NoError(t, err)
	assert.True(t, e.Curve)
	assert.Equal(t, [4]float64{0.2, 0, 0, 1}, e.Bezier)
	assert.Equal(t, "cubic-bezier(0.2, 0, 0, 1)", e.Text)

	e, err = ParseEasing("Ease-In-Out")
	require.NoError(t, err)
	assert.Equal(t, [4]float64{0.42, 0, 0.58, 1}, e.Bezier)

	for _, s := range []string{"linear(0, 0.6 20%, 1)", "linear(0, 0.25 10% 30%, 1)", "steps(4, end)", "steps(3)", "steps(2, jump-none)", "step-start", "step-end"} {
		e, err := ParseEasing(s)
		require.NoError(t, err, s)
		assert.False(t, e.Curve, s)
	}
}

func TestParseEasingShouldRefuseWhatCSSWouldNot(t *testing.T) {
	cases := map[string]string{
		"":                           "is missing",
		"bounce":                     "not a CSS easing function",
		"(1, 2)":                     "not a CSS easing function",
		"spring(1, 2)":               "not a CSS easing function",
		"linear( )":                  "takes at least 2 stops",
		"linear(garbage)":            "takes at least 2 stops",
		"linear(0, garbage)":         `"garbage" is not a stop`,
		"linear(0, 0.5 20)":          `"0.5 20" is not a stop`,
		"linear(0, 0.5 1% 2% 3%)":    `is not a stop`,
		"linear(0, nan)":             `"nan" is not a stop`,
		"steps(garbage)":             `"garbage" is not a whole number`,
		"steps(0)":                   `"0" is not a whole number`,
		"steps(2, middle)":           `"middle" is not a step position`,
		"steps(1, jump-none)":        "jump-none takes at least 2 steps",
		"steps(2, end, end)":         "a count and at most a position",
		"cubic-bezier(0, 1)":         "takes 4 numbers, not 2",
		"cubic-bezier(a, 0, 0, 1)":   `"a" is not a number`,
		"cubic-bezier(nan, 0, 0, 1)": `"nan" is not a number`,
		"cubic-bezier(1.5, 0, 0, 1)": "x control points must be from 0 to 1",
		"cubic-bezier(0, 0, -1, 1)":  "x control points must be from 0 to 1",
	}
	for in, want := range cases {
		_, err := ParseEasing(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), want, in)
	}
}
