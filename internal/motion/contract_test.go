// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package motion

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const contractJSON = `{"version": 1, "modes": {}, "tokens": {
  "motion-standard": {"type": "transition", "value": {"duration": {"value": 120, "unit": "ms"}, "delay": {"value": 0, "unit": "ms"}, "timingFunction": [0.2, 0, 0, 1]},
    "modes": {"motion:reduced": {"duration": {"value": 0, "unit": "ms"}, "delay": {"value": 0, "unit": "ms"}, "timingFunction": [0.2, 0, 0, 1]}}},
  "sheet-enter": {"type": "transition", "value": {"duration": {"value": 0.3, "unit": "s"}, "delay": {"value": 50, "unit": "ms"}, "timingFunction": [0, 0, 0.58, 1]}},
  "ink": {"type": "color", "value": "#000"}
}}`

func TestParseContractShouldReadTransitionTokens(t *testing.T) {
	c, err := ParseContract("tokens.json", []byte("\xEF\xBB\xBF"+contractJSON))
	require.NoError(t, err)
	assert.Equal(t, "tokens.json", c.File)
	assert.Equal(t, []string{"motion-standard", "sheet-enter"}, c.Names())
	std := c.Tokens["motion-standard"]
	assert.Equal(t, Transition{Duration: 120, Curve: [4]float64{0.2, 0, 0, 1}}, std.For(false))
	assert.InDelta(t, 0, std.For(true).Duration, 0)
	sheet := c.Tokens["sheet-enter"]
	assert.InDelta(t, 300, sheet.Base.Duration, 1e-9)
	assert.InDelta(t, 50, sheet.Base.Delay, 0)
	assert.Equal(t, sheet.Base, sheet.For(true), "a token with no reduced value plays its base value")
}

func TestParseContractShouldRefuseBadContracts(t *testing.T) {
	tr := func(v string) string {
		return `{"version": 1, "tokens": {"t": {"type": "transition", "value": ` + v + `}}}`
	}
	cases := map[string]struct{ in, want string }{
		"not json":      {`nope`, "tokens.json is not a token contract"},
		"version 2":     {`{"version": 2, "tokens": {}}`, "version 2, and Gantry reads version 1"},
		"not an object": {tr(`"fast"`), "token t: not a transition value"},
		"no curve":      {tr(`{"duration": {"value": 1, "unit": "ms"}, "delay": {"value": 0, "unit": "ms"}}`), "needs duration, delay and timingFunction"},
		"bad unit":      {tr(`{"duration": {"value": 1, "unit": "min"}, "delay": {"value": 0, "unit": "ms"}, "timingFunction": [0, 0, 1, 1]}`), `unit "min" is not ms or s`},
		"bad delay":     {tr(`{"duration": {"value": 1, "unit": "ms"}, "delay": {"value": 0, "unit": "h"}, "timingFunction": [0, 0, 1, 1]}`), `unit "h" is not ms or s`},
		"bad reduced": {`{"version": 1, "tokens": {"t": {"type": "transition", "value": {"duration": {"value": 1, "unit": "ms"}, "delay": {"value": 0, "unit": "ms"}, "timingFunction": [0, 0, 1, 1]},
		  "modes": {"motion:reduced": {}}}}}`, "token t (motion:reduced): a transition value needs"},
	}
	for name, c := range cases {
		_, err := ParseContract("tokens.json", []byte(c.in))
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), c.want, name)
	}
}

func TestLocateContractShouldFindTheJSONPlatformsOutput(t *testing.T) {
	cases := map[string]struct{ yaml, want string }{
		"default out":     {"platforms:\n  web: {emit: css}\n  json: {emit: [json]}\n", "design-system/generated/json/tokens.json"},
		"own content":     {"content: ds\nplatforms:\n  json: {emit: json}\n", "ds/generated/json/tokens.json"},
		"mapping out":     {"platforms:\n  all: {emit: [css, json], out: {json: build/t.json}}\n", "build/t.json"},
		"scalar out":      {"platforms:\n  j: {emit: json, out: out/t.json}\n", "out/t.json"},
		"scalar, 2 kinds": {"platforms:\n  j: {emit: [css, json], out: out/x}\n", "design-system/generated/json/tokens.json"},
		"bad platform":    {"platforms:\n  odd: [1]\n  j: {emit: json}\n", "design-system/generated/json/tokens.json"},
	}
	for name, c := range cases {
		got, err := LocateContract(fstest.MapFS{"web/airframe.yaml": {Data: []byte(c.yaml)}}, "web")
		require.NoError(t, err, name)
		assert.Equal(t, "web/"+c.want, got, name)
	}
}

func TestLocateContractShouldExplainWhyThereIsNone(t *testing.T) {
	_, err := LocateContract(fstest.MapFS{}, ".")
	assert.ErrorContains(t, err, "cannot read airframe.yaml")
	_, err = LocateContract(fstest.MapFS{"airframe.yaml": {Data: []byte("platforms: [")}}, ".")
	assert.ErrorContains(t, err, "airframe.yaml is not valid YAML")
	_, err = LocateContract(fstest.MapFS{"airframe.yaml": {Data: []byte("platforms:\n  web: {emit: css}\n  odd: {emit: {a: 1}}\n")}}, ".")
	assert.ErrorContains(t, err, "no platform emits json")
	_, err = LocateContract(fstest.MapFS{"airframe.yaml": {Data: []byte("platforms:\n  j: {emit: json, out: ../../etc/t.json}\n")}}, ".")
	assert.ErrorContains(t, err, "is not inside the project")
}
