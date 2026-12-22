// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Whether an assertion names something that exists, and what a field for one suggests.

import { describe, expect, it } from "vitest";

import { gateChecks, isMissing, missingWords, parseAssertion, suggestedTests } from "../../src/model/assertions.ts";

const config = { gates: { chrome: ["row", "bar"], a11y: ["contrast"] } };
const tests = { web: ["shows the tab", "tabs › shows the tab", "opens"], ios: [], core: ["bar::fits", "fits"] };

describe("isMissing", () => {
  const missing = (kind: string, platform: string, ref: string, known: Record<string, string[]> | undefined = tests) =>
    isMissing(config, known, { kind, platform, ref });

  it("looks a test up among its own platform's", () => {
    expect(missing("ui-test", "web", "tabs › shows the tab")).toBe(false);
    expect(missing("unit-test", "web", "shows the tab")).toBe(false);
    expect(missing("ui-test", "ios", "opens")).toBe(true);
    expect(missing("ui-test", "watch", "opens")).toBe(true);
  });

  it("reads a title built from a template as lint does", () => {
    const looped = { web: ["rail › reads in ${scheme} (at ${n}px)"] };
    expect(missing("ui-test", "web", "rail › reads in dark (at 44px)", looped)).toBe(false);
    expect(missing("ui-test", "web", "rail › reads in ${scheme} (at ${n}px)", looped)).toBe(false);
    expect(missing("ui-test", "web", "rail › reads in (at 44px)", looped)).toBe(true);
    expect(missing("ui-test", "web", "rail › reads in dark", looped)).toBe(true);
  });

  it("looks a gate check up among those gantry.yaml declares", () => {
    expect(missing("gate-check", "web", "chrome#row")).toBe(false);
    expect(missing("gate-check", "web", "chrome#none")).toBe(true);
  });

  it("claims nothing before the first lint, or in a base", () => {
    expect(isMissing(config, undefined, { kind: "ui-test", platform: "web", ref: "gone" })).toBe(false);
    expect(missing("ui-test", "web", "gone", {})).toBe(false);
  });
});

it("lists every gate check as an assertion names it", () => {
  expect(gateChecks(config)).toEqual(["a11y#contrast", "chrome#bar", "chrome#row"]);
});

it("reads one assertion line, whose symbol may hold colons", () => {
  expect(parseAssertion("unit-test:core:bar::fits")).toEqual({ kind: "unit-test", platform: "core", ref: "bar::fits" });
  expect(parseAssertion("unit-test:core")).toBeNull();
  expect(parseAssertion("")).toBeNull();
});

it("suggests scoped names, without the bare ones they end in", () => {
  expect(suggestedTests(tests, "web", "")).toEqual(["tabs › shows the tab", "opens"]);
  expect(suggestedTests(tests, "core", "")).toEqual(["bar::fits"]);
  expect(suggestedTests(tests, "web", "SHOWS")).toEqual(["tabs › shows the tab"]);
  expect(suggestedTests(tests, "watch", "")).toEqual([]);
  expect(suggestedTests(undefined, "web", "")).toEqual([]);
});

it("says what is not there", () => {
  expect(missingWords({ kind: "gate-check", platform: "web", ref: "chrome#none" })).toBe("gantry.yaml declares no check called chrome#none.");
  expect(missingWords({ kind: "ui-test", platform: "ios", ref: "opens" })).toContain("No test in ios's test files is called opens.");
});
