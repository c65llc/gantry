// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";
import { DEFECT_CLASS_MEANINGS, OWNER_MEANINGS, meaningOf } from "../../src/model/labels.ts";

describe("meaningOf", () => {
  it("should give plain words for a known defect class and owner", () => {
    expect(meaningOf(DEFECT_CLASS_MEANINGS, "unseen")).toBe("Nobody looked at the screen");
    expect(meaningOf(OWNER_MEANINGS, "os")).toBe("The operating system decides");
  });

  it("should give nothing for a term the project made up, or an inherited property name", () => {
    expect(meaningOf(DEFECT_CLASS_MEANINGS, "house-style")).toBeUndefined();
    expect(meaningOf(OWNER_MEANINGS, "toString")).toBeUndefined();
  });
});
