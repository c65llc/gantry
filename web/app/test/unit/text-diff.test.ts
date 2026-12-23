// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.

import { describe, expect, it } from "vitest";

import { diffLines } from "../../src/text-diff.ts";
import type { DiffLine } from "../../src/text-diff.ts";

const MARK: Record<DiffLine["kind"], string> = { same: " ", gone: "-", new: "+", skip: "~" };
const shown = (before: string, after: string, context?: number) => diffLines(before, after, context).map((line) => MARK[line.kind] + line.text);

describe("diffLines", () => {
  it("gives nothing for equal texts", () => {
    expect(diffLines("a\n", "a\n")).toEqual([]);
  });

  it("shows a changed line with the lines around it, and counts the rest", () => {
    expect(shown("1\n2\n3\n4\n5\n6\n", "1\n2\n3\nfour\n5\n6\n", 1)).toEqual(["~2 unchanged lines", " 3", "-4", "+four", " 5", "~1 unchanged line"]);
  });

  it("shows a new file and an emptied one whole", () => {
    expect(shown("", "a\nb\n")).toEqual(["+a", "+b"]);
    expect(shown("a\nb\n", "")).toEqual(["-a", "-b"]);
  });

  it("keeps the lines two changes have in common", () => {
    expect(shown("a\nb\nc\nd\n", "x\nb\nc\ny\n")).toEqual(["-a", "+x", " b", " c", "-d", "+y"]);
  });

  it("says so when only the final newline differs", () => {
    expect(shown("a\n", "a")).toEqual(["~Only the last line’s ending differs"]);
  });

  it("gives very long differing texts whole, one after the other", () => {
    const many = (mark: string) => Array.from({ length: 2001 }, (_, i) => `${mark}${i}`).join("\n");
    const lines = diffLines(many("a"), many("b"));
    expect(lines).toHaveLength(4002);
    expect(lines[2000]?.kind).toBe("gone");
    expect(lines[2001]?.kind).toBe("new");
  });

  it("rebuilds either text from what it shows, for random edits", () => {
    let seed = 7;
    const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
    for (let round = 0; round < 200; round++) {
      const text = () => Array.from({ length: random(9) }, () => `${random(4)}\n`).join("");
      const [before, after] = [text(), text()];
      const lines = diffLines(before, after, 99);
      if (before === after) continue;
      const side = (gone: DiffLine["kind"]) => lines.filter((l) => l.kind !== gone).map((l) => `${l.text}\n`).join("");
      expect(side("new")).toBe(before);
      expect(side("gone")).toBe(after);
    }
  });
});
