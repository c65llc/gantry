// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Which declarations records name: the matching rules of the lens, and
// the platforms a file belongs to, over a model built by hand.

import { describe, expect, it } from "vitest";

import type { Model } from "@c65llc/gantry-core";

import { platformsFor } from "../../src/glob.ts";
import { lensSpecs, names } from "../../src/lens.ts";

const assertion = (ref: string, platform = "ios", kind = "ui-test") => ({ kind, ref, platform });

function model(): Model {
  return {
    rulings: [
      {
        id: "tabs",
        file: "r/tabs.md",
        assertions: [assertion("Suite.testA"), assertion("testB"), assertion("Suite.testWeb", "web"), assertion("gate#check", "ios", "gate-check")],
        amendments: [{ assertions: [assertion("Suite.testA")] }],
      },
      { id: "other", file: "r/other.md", assertions: [assertion("Suite.testA")], amendments: [] },
    ],
    defects: [
      {
        id: "D-001",
        file: "d/D-001.md",
        owes: [{ kind: "assertion", assertion: assertion("Suite.testC") }, { kind: "primer" }, { kind: "assertion", assertion: assertion("Suite.testA") }],
      },
    ],
  } as unknown as Model;
}

describe("names", () => {
  const sym = { name: "Suite.testA", bare: "testA", line: 0 };
  it("accepts the full scoped name and the bare name, and nothing else", () => {
    expect(names("Suite.testA", sym)).toBe(true);
    expect(names("testA", sym)).toBe(true);
    expect(names("Other.testA", sym)).toBe(false);
    expect(names("test", sym)).toBe(false);
  });
  it("takes the bare name from core, so a dot in a Kotlin name and a separator in a title are not split", () => {
    const kotlin = { name: "TabsTest.does a.b", bare: "does a.b", line: 0 };
    expect(names("does a.b", kotlin)).toBe(true);
    expect(names("b", kotlin)).toBe(false);
    const title = { name: "tabs › a › b", bare: "a › b", line: 0 };
    expect(names("a › b", title)).toBe(true);
    expect(names("b", title)).toBe(false);
  });
});

describe("lensSpecs", () => {
  const symbols = [
    { name: "Suite.testA", bare: "testA", line: 3 },
    { name: "Suite.testB", bare: "testB", line: 6 },
    { name: "Suite.testC", bare: "testC", line: 9 },
    { name: "Suite.testWeb", bare: "testWeb", line: 12 },
    { name: "Suite.testNone", bare: "testNone", line: 15 },
  ];

  it("puts each record that names a declaration on its line, rulings before defects, once each", () => {
    const specs = lensSpecs(model(), ["ios"], symbols);
    expect(specs).toEqual([
      { line: 3, parts: [{ title: "guards @ruling:tabs", file: "r/tabs.md" }, { title: "guards @ruling:other", file: "r/other.md" }, { title: "closes D-001", file: "d/D-001.md" }] },
      { line: 6, parts: [{ title: "guards @ruling:tabs", file: "r/tabs.md" }] },
      { line: 9, parts: [{ title: "closes D-001", file: "d/D-001.md" }] },
    ]);
  });

  it("counts only assertions on the file's platform", () => {
    expect(lensSpecs(model(), ["web"], symbols)).toEqual([{ line: 12, parts: [{ title: "guards @ruling:tabs", file: "r/tabs.md" }] }]);
    expect(lensSpecs(model(), ["android"], symbols)).toEqual([]);
  });
});

describe("platformsFor", () => {
  const config = { platforms: ["web", "ios"], testGlobs: { web: [], ios: ["tests/ios/**/*.swift"], core: ["tests/ios/Core*.swift"] } };
  it("lists every matching platform, core last", () => {
    expect(platformsFor(config, "tests/ios/CoreTests.swift")).toEqual(["ios", "core"]);
    expect(platformsFor(config, "tests/ios/A.swift")).toEqual(["ios"]);
    expect(platformsFor(config, "src/a.ts")).toEqual([]);
  });
});
