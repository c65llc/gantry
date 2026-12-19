// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";
import { slugFromNoun } from "../../src/model/slug.ts";

describe("slugFromNoun", () => {
  it("should turn a spoken noun into lower-case words joined by hyphens", () => {
    expect(slugFromNoun("Primary button")).toBe("primary-button");
  });

  it("should drop accents, punctuation and stray separators", () => {
    expect(slugFromNoun("  Café — menu/Bar! ")).toBe("cafe-menu-bar");
  });

  it("should give an empty ID for a noun with no letters or digits", () => {
    expect(slugFromNoun("— !")).toBe("");
  });
});
