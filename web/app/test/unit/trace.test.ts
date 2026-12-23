// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { compareTraces, isWithin, parseTrace, summarize, timingOf, tokenValues } from "../../src/model/trace.ts";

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

  const animation = (token: string, duration: number, target = "li") => ({ target, token, property: "opacity", duration, delay: 0 });

  it("pairs two traces' animations, each occurrence with its own, and keeps what only one has", () => {
    const rows = compareTraces(
      { isReduced: false, animations: [animation("fade", 300), animation("fade", 310), animation("gone", 5)] },
      { isReduced: false, animations: [animation("fade", 400), animation("fade", 410), animation("new", 6)] },
    );
    expect(rows.map((r) => [r.token, r.a?.duration ?? null, r.b?.duration ?? null])).toEqual([
      ["fade", 300, 400],
      ["fade", 310, 410],
      ["gone", 5, null],
      ["new", null, 6],
    ]);
  });

  it("sums a trace up in one line for each token and timing, what drifts first", () => {
    const lines = summarize({ isReduced: false, animations: [animation("fade", 400), animation("fade", 400, "p"), animation("fade", 450), animation("", 9)] }, tokenValues(files));
    expect(lines).toEqual([
      { token: "fade", measured: { duration: 450, delay: 0 }, asked: { duration: 400, delay: 0 } },
      { token: "fade", measured: { duration: 400, delay: 0 }, asked: { duration: 400, delay: 0 } },
      { token: "", measured: { duration: 9, delay: 0 }, asked: null },
    ]);
  });

  it("holds a timing to the gate's tolerance, a frame at 60 Hz", () => {
    const asked = { duration: 300, delay: 0 };
    expect(isWithin({ duration: 316, delay: 16 }, asked)).toBe(true);
    expect(isWithin({ duration: 317, delay: 0 }, asked)).toBe(false);
    expect(isWithin({ duration: 300, delay: 17 }, asked)).toBe(false);
  });
});
