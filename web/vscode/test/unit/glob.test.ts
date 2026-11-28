// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The glob matcher against doublestar's own answers (Go generates the
// golden from doublestar.Match), and the edges worth naming.

import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

import { globMatch, matchesAny } from "../../src/glob.ts";

const golden = JSON.parse(readFileSync(new URL("../fixtures/glob-golden.json", import.meta.url), "utf8")) as {
  cases: { glob: string; name: string; match: boolean }[];
};

const fuzz = JSON.parse(readFileSync(new URL("../fixtures/glob-fuzz-golden.json", import.meta.url), "utf8")) as {
  cases: [string, string, boolean, boolean][];
};

describe("globMatch against a seeded differential table", () => {
  it("has thousands of pairs, matching, not matching and malformed", () => {
    expect(fuzz.cases.length).toBeGreaterThanOrEqual(2000);
    expect(fuzz.cases.filter((c) => c[2]).length).toBeGreaterThan(100);
    expect(fuzz.cases.filter((c) => c[3]).length).toBeGreaterThan(100);
  });

  it("agrees with doublestar on every pair", () => {
    const wrong = fuzz.cases.filter(([glob, name, match]) => globMatch(glob, name) !== match);
    expect(wrong.slice(0, 20).map(([g, n, m]) => `${g} ~ ${n}: want ${String(m)}`)).toEqual([]);
  });
});

describe("globMatch", () => {
  it("has a table to check", () => {
    expect(golden.cases.length).toBeGreaterThan(50);
    expect(golden.cases.some((c) => c.match)).toBe(true);
    expect(golden.cases.some((c) => !c.match)).toBe(true);
  });

  it.each(golden.cases)("$glob against $name is $match, as doublestar says", ({ glob, name, match }) => {
    expect(globMatch(glob, name)).toBe(match);
  });

  it("matchesAny is true when one glob matches, false for none", () => {
    expect(matchesAny(["a/*.ts", "b/**/*.swift"], "b/x/y.swift")).toBe(true);
    expect(matchesAny(["a/*.ts"], "b/y.swift")).toBe(false);
    expect(matchesAny([], "a")).toBe(false);
  });
});
