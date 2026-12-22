// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { parseTrace, timingOf, tokenValues } from "../../src/model/trace.ts";

const ms = (value: number) => ({ $type: "duration", $value: { value, unit: "ms" } });
const files = {
  "ds/tokens/primitive.tokens.json": JSON.stringify({ motion: { quick: ms(120), none: ms(0), slow: { $value: { value: 0.4, unit: "s" } } } }),
  "ds/tokens/semantic.tokens.json": JSON.stringify({
    fade: { $type: "transition", $value: { duration: "{motion.slow}", delay: "{motion.none}", timingFunction: [0, 0, 1, 1] } },
    loop: { $value: "{loop}" },
    colour: { $value: "red" },
  }),
  "ds/themes/reduced.tokens.json": JSON.stringify({
    $extensions: { "com.c65llc.airframe": { mode: "motion:reduced" } },
    fade: { $value: { duration: "{motion.quick}", delay: "{motion.none}" } },
  }),
  "ds/themes/dark.tokens.json": JSON.stringify({ $extensions: { "com.c65llc.airframe": { mode: "appearance:dark" } }, fade: { $value: "x" } }),
  "ds/tokens/broken.tokens.json": "{",
  "ds/tokens/list.tokens.json": "[]",
  "README.md": "{}",
};

describe("a motion trace beside its tokens", () => {
  it("reads the measured animations, and refuses what is no trace", () => {
    expect(parseTrace(JSON.stringify({ version: 1, reducedMotion: true, animations: [{ target: "p", token: "fade", property: "opacity", duration: 27, delay: 0 }, { target: "q" }] }))).toEqual({
      isReduced: true,
      animations: [{ target: "p", token: "fade", property: "opacity", duration: 27, delay: 0 }],
    });
    for (const bad of ["{", "[]", '{"version":2,"animations":[]}', '{"version":1}']) expect(parseTrace(bad)).toBeNull();
  });

  it("follows aliases, takes the reduced value under reduced motion, and says nothing it cannot read", () => {
    const values = tokenValues(files);
    expect(timingOf(values, "fade", false)).toEqual({ duration: 400, delay: 0 });
    expect(timingOf(values, "fade", true)).toEqual({ duration: 120, delay: 0 });
    for (const name of ["loop", "colour", "nope"]) expect(timingOf(values, name, false)).toBeNull();
  });

  it("finds a nested token by the hyphenated name Airframe gives it, as a trace carries it", () => {
    const token = (ms: number) => ({ $type: "transition", $value: { duration: { value: ms, unit: "ms" }, delay: { value: 0, unit: "ms" }, timingFunction: [0, 0, 1, 1] } });
    const values = tokenValues({
      "tokens/motion.tokens.json": JSON.stringify({ sheet: { enter: token(300) } }),
      "tokens/motion.reduced.tokens.json": JSON.stringify({
        $extensions: { "com.c65llc.airframe": { mode: "motion:reduced" } },
        sheet: { enter: token(0) },
      }),
    });
    for (const name of ["sheet-enter", "sheet.enter"]) {
      expect(timingOf(values, name, false)).toEqual({ duration: 300, delay: 0 });
      expect(timingOf(values, name, true)).toEqual({ duration: 0, delay: 0 });
    }
  });
});
