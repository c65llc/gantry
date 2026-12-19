// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// src/refs.ts finds references as Go's internal/refs does in prose: the
// same ID pattern and the same kinds, read here from refs.go itself, so
// the two cannot drift apart unnoticed.

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import type { Model } from "@c65llc/gantry-core";

import { findRefs, NAME, REF_KINDS, refHref, splitRefs, STATE, suiteReference } from "../../src/refs.ts";

const goSource = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../../../../internal/refs/refs.go"), "utf8");

describe("the patterns", () => {
  it("name is internal/refs's name", () => {
    expect(/const name = `([^`]+)`/.exec(goSource)?.[1]).toBe(NAME);
  });

  it("state is internal/refs's state", () => {
    expect(/const state = `([^`]+)`/.exec(goSource)?.[1]).toBe(STATE);
  });

  it("the kinds are internal/refs's typed kinds", () => {
    expect(/regexp\.MustCompile\(`@\(([a-z|]+)\):/.exec(goSource)?.[1]?.split("|")).toEqual(REF_KINDS.filter((kind) => kind !== "figma"));
  });
});

describe("findRefs", () => {
  it("finds typed references with fragments, and stops before a sentence's closing punctuation", () => {
    const got = findRefs("See @ruling:mobile-tab-bar. Or (@defect:D-7), @pass:12b#top.", "D-");
    expect(got.map((r) => [r.kind, r.id, r.text])).toEqual([
      ["ruling", "mobile-tab-bar", "@ruling:mobile-tab-bar"],
      ["defect", "D-7", "@defect:D-7"],
      ["pass", "12b", "@pass:12b#top"],
    ]);
  });

  it("keeps a screen state and the region after it in the reference", () => {
    const got = findRefs("Empty: @screen:cart.main~empty#items, filled: @screen:cart.main~filled.", "D-");
    expect(got.map((r) => [r.id, r.state, r.fragment, r.text])).toEqual([
      ["cart.main", "empty", "items", "@screen:cart.main~empty#items"],
      ["cart.main", "filled", undefined, "@screen:cart.main~filled"],
    ]);
    const first = got[0];
    expect(first && suiteReference(first.kind, first.id, first.fragment)).toEqual({ app: "starboard", kind: "region", id: "cart.main#items" });
  });

  it("finds bare defect IDs, not inside a word or a typed reference", () => {
    const got = findRefs("D-42 and D-0042b, not XD-1 or D-3a, and @defect:D-9 once", "D-");
    expect(got.map((r) => r.id)).toEqual(["D-42", "D-0042b", "D-9"]);
  });

  it("knows no kind it does not list", () => {
    expect(findRefs("@nope:x @ruling: @evidence:037-ios-01", "D-").map((r) => `${r.kind}:${r.id}`)).toEqual([
      "evidence:037-ios-01",
    ]);
  });

  it("finds no bare IDs without a defect prefix", () => {
    expect(findRefs("D-1", "")).toEqual([]);
  });
});

describe("splitRefs", () => {
  it("cuts text around its references, losing nothing", () => {
    const text = "Fix D-1 per @ruling:tabs.";
    const pieces = splitRefs(text, "D-");
    expect(pieces.map((p) => ("ref" in p ? p.ref.text : p.text)).join("")).toBe(text);
    expect(pieces.filter((p) => "ref" in p)).toHaveLength(2);
  });
});

describe("refHref", () => {
  const model = { rulings: [], passes: [], defects: [{ id: "D-042" }], frames: [{ id: "037-ios-light-home" }] } as unknown as Model;

  it("leads a frame to Compare with it as a, and a defect to its card", () => {
    expect(refHref("evidence", "037-ios-light-home", model)).toBe("#/compare?a=037-ios-light-home");
    expect(refHref("frame", "037-ios-light-home", model)).toBe("#/compare?a=037-ios-light-home");
    expect(refHref("defect", "D-042", model)).toBe("#/defects?focus=D-042");
    expect(refHref("defect", "D-1", model)).toBeNull();
  });
});

it("finds complete Figma references and leaves malformed addresses visible", () => {
  const text = "@figma:DesignKey/01:002, @figma:bad/invalid#part. @figma:D-7/1:2 D-8";
  const refs = findRefs(text, "D-");
  expect(refs.map(({ kind, id }) => [kind, id])).toEqual([
    ["figma", "DesignKey/01:002"], ["figma", "bad/invalid#part"], ["figma", "D-7/1:2"], ["defect", "D-8"],
  ]);
  expect(splitRefs(text, "D-").map((piece) => "ref" in piece ? piece.ref.text : piece.text).join("")).toBe(text);
});
