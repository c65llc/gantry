// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { lineDiff } from "../../src/model/linediff.ts";

describe("lineDiff", () => {
  it("keeps common lines and marks the rest added or removed, in order", () => {
    expect(lineDiff("a\nb\nc\n", "a\nx\nc\nd\n")).toEqual([
      { op: "same", text: "a" },
      { op: "del", text: "b" },
      { op: "add", text: "x" },
      { op: "same", text: "c" },
      { op: "add", text: "d" },
    ]);
  });

  it("treats a missing file as empty", () => {
    expect(lineDiff("", "new\n")).toEqual([{ op: "add", text: "new" }]);
    expect(lineDiff("old\n", "")).toEqual([{ op: "del", text: "old" }]);
  });

  it("is all same for equal text", () => {
    expect(lineDiff("a\nb", "a\nb").every((l) => l.op === "same")).toBe(true);
  });
});
