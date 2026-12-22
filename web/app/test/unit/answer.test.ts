// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";
import type { Ruling } from "@c65llc/gantry-core";

import { answerOp, changesAnswer, missingAnswer, unheldPlatforms, unsavedAnswer } from "../../src/model/answer.ts";

const ruling = { id: "tab-bar", noun: "Tab bar", owner: "", body: "", cells: { web: { default: "", apps: {} } }, fields: {}, assertions: [] } as unknown as Ruling;
const config = { platforms: ["web", "ios"], requiredRulingFields: ["noun", "owner", "states"] };

const HOLDS = "an assertion: the test, gate check or function that holds it";

it("asks for a required noun and design citations only while the ruling lacks them", () => {
  const required = { platforms: [], requiredRulingFields: ["noun", "design"] };
  const bare = { ...ruling, body: "x", noun: "", assertions: [{}] } as unknown as Ruling;
  expect(missingAnswer(required, bare, {})).toEqual(["a value for noun", "a value for design"]);
  expect(missingAnswer(required, { ...bare, noun: "Bar", design: ["@screen:home"] }, {})).toEqual([]);
});

describe("answering a proposed ruling", () => {
  it("lists everything missing, then nothing once it is all there", () => {
    expect(missingAnswer(config, ruling, {})).toEqual(["an answer", "a rule for web", "a rule for ios", "an owner", "a value for states", HOLDS]);
    const full = { body: "At the bottom.", owner: "system", fields: { states: "[rest]" }, assertions: ["ui-test:ios:T.a"], cells: { web: { default: "Footer" }, ios: { default: "UITabBar" } } };
    expect(missingAnswer(config, ruling, full)).toEqual([]);
    expect(missingAnswer({ ...config, requiredRulingFields: [] }, ruling, { ...full, owner: "" })).toEqual([]);
  });

  it("names the platforms with a rule that no existing test holds", () => {
    const cells = { web: { default: "Footer" }, ios: { default: "UITabBar" } };
    const held = (assertions: string[], tests?: Record<string, string[]>) => unheldPlatforms({ ...config, gates: {} }, tests, ruling, { cells, assertions });
    expect(held(["ui-test:ios:T.a"])).toEqual(["web"]);
    expect(held(["ui-test:ios:T.a", "ui-test:web:bar"], { ios: ["T.a"], web: [] })).toEqual(["web"]);
    expect(unheldPlatforms({ ...config, gates: {} }, undefined, ruling, { cells: { web: { default: "n/a: phone only" } } })).toEqual([]);
  });

  it("writes only what changed, and settles only when asked", () => {
    const draft = { body: "At the bottom.", owner: "system", by: " Sam " };
    expect(answerOp(ruling, draft, "2026-12-22", false)).toEqual({ op: "answer", ruling: "tab-bar", owner: "system", body: "At the bottom." });
    expect(answerOp(ruling, draft, "2026-12-22", true)).toEqual({
      op: "answer", ruling: "tab-bar", owner: "system", body: "At the bottom.", status: "ruled", date: "2026-12-22", by: "Sam",
    });
    const had = { ...ruling, fields: { touch: 44, states: ["rest"] } };
    expect(answerOp(had, { fields: { touch: "44", states: '["rest","pressed"]' }, assertions: ["ui-test:ios:T.a"] }, "", false)).toEqual({
      op: "answer", ruling: "tab-bar", fields: { states: '["rest","pressed"]' }, assertions: ["ui-test:ios:T.a"],
    });
    expect(changesAnswer(ruling, { by: "Sam", body: "" })).toBe(false);
    expect(changesAnswer(ruling, draft)).toBe(true);
  });

  it("adds only the assertions a save did not already write", () => {
    const submitted = { body: "At the bottom.", assertions: ["ui-test:ios:T.a"] };
    const current = { body: "At the top.", assertions: ["ui-test:ios:T.a", "ui-test:ios:T.b"] };
    expect(unsavedAnswer(current, submitted)).toEqual({ body: "At the top.", assertions: ["ui-test:ios:T.b"] });
    expect(unsavedAnswer({ body: "At the top." }, submitted)).toEqual({ body: "At the top." });
  });
});
