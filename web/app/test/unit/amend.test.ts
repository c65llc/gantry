// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The amend form's model: the op it builds (equal to the one
// test/fixtures/amend-golden.json's Go test gives `gantry amend`), the
// browser's local date, and the choices for what an amendment replaces.

import { readFileSync } from "node:fs";

import type { Ruling } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { amendOp, emptyDraft, localDate, replacesOptions, saveMode } from "../../src/model/amend.ts";

const golden = JSON.parse(readFileSync(new URL("../fixtures/amend-golden.json", import.meta.url), "utf8")) as {
  date: string;
  op: Record<string, unknown>;
};

describe("amendOp", () => {
  it("builds the op the Go golden records for the same input", () => {
    const op = amendOp(
      "mobile-tab-bar",
      {
        summary: "  The capsule sits above the home indicator. ",
        replaces: "mobile-tab-bar:037",
        change: "answer",
        by: "design",
        pass: "037",
        assertions: "ui-test:ios:TabBarIOSTests.testBarClearsTheHomeIndicator\n\n",
        evidence: ["f-tabbar-light"],
      },
      golden.date,
    );
    expect(op).toEqual({ ...golden.op, date: golden.date });
  });

  it("leaves out what is empty", () => {
    expect(amendOp("r", { ...emptyDraft(), summary: "s", replaces: "none" }, "2026-01-02")).toEqual({
      op: "amend",
      ruling: "r",
      summary: "s",
      replaces: "none",
      date: "2026-01-02",
    });
  });
});

describe("localDate", () => {
  it("is the local calendar day, zero-padded", () => {
    expect(localDate(new Date(2026, 0, 5, 23, 59))).toBe("2026-01-05");
    expect(localDate(new Date(2026, 10, 27, 0, 1))).toBe("2026-11-27");
  });
});

describe("replacesOptions", () => {
  const ruling = {
    id: "tabs",
    amendments: [{ pass: "034" }, { pass: "" }, { pass: "037" }, { pass: "034" }],
    body: "Intro\n\n## Rule 4\n\ntext\n\n### Spacing: tight\n\n```\n# not a heading\n```\n\n# Order\n",
  } as unknown as Ruling;

  it("is the current answer and its sections, then each earlier pass's, newest first, then nothing", () => {
    expect(replacesOptions(ruling).map((o) => o.value)).toEqual([
      "tabs:037",
      "tabs:037:Rule 4",
      "tabs:037:Order",
      "tabs:034",
      "tabs:034:Rule 4",
      "tabs:034:Order",
      "none",
    ]);
  });

  it("adds the whole ruling as of each other pass its evidence comes from, newest first", () => {
    expect(replacesOptions(ruling, ["034", "036", "040"]).map((o) => o.value).slice(6)).toEqual(["tabs:040", "tabs:036", "none"]);
    const bare = { id: "bare", amendments: [], body: "" } as unknown as Ruling;
    expect(replacesOptions(bare)).toEqual([{ value: "none", label: "The current answer (no pass on record to name)" }]);
    expect(replacesOptions(bare, ["036", "037"]).map((o) => o.value)).toEqual(["bare:037", "bare:036", "none"]);
  });

  it("labels each choice in words, the usual one first", () => {
    const labels = replacesOptions(ruling).map((o) => o.label);
    expect(labels[0]).toBe("The current answer, as of pass 037");
    expect(labels[1]).toBe("Section “Rule 4”, as of pass 037");
    expect(labels[3]).toBe("The whole ruling, as of pass 034");
    expect(labels.at(-1)).toBe("Nothing (a new rule)");
  });
});

describe("saveMode", () => {
  it("writes on a host that writes, queues on a view-only folder, and does nothing on one that can do neither", () => {
    expect(saveMode({ canWrite: true })).toBe("write");
    expect(saveMode({ canWrite: false, pending: () => ({}) })).toBe("queue");
    expect(saveMode({ canWrite: false })).toBe("none");
    expect(saveMode(null)).toBe("none");
  });
});


describe("current ruling content", () => {
  it("preserves an explicit app reset when no original ruling was supplied", () => {
    const draft = { ...emptyDraft(), cells: { android: { apps: { slides: null } } } };
    expect(amendOp("outline-row", draft, "2026-12-12").cells).toEqual(draft.cells);
  });
  const current = {
    body: "## Answer\n\nCafé 🐟\n",
    cells: { macos: { default: "Native rows", apps: { corten: "Editable rows" } }, android: { default: "Compose rows", apps: {} } },
  } as unknown as Ruling;
  it("includes an explicit empty answer and changed defaults with one app reset", () => {
    const draft = { ...emptyDraft(), body: "", cells: { macos: { default: "Keyboard rows", apps: { corten: null } } } };
    const op = amendOp("outline-row", draft, "2026-12-12", current);
    expect(op.body).toBe("");
    expect(op.cells).toEqual({ macos: { default: "Keyboard rows", apps: { corten: null } } });
    expect(current.cells.macos?.apps.corten).toBe("Editable rows");
  });
  it("omits reverted content and resets of apps that already inherit", () => {
    const draft = { ...emptyDraft(), body: current.body, cells: { macos: { default: "Native rows", apps: { corten: "Editable rows" } }, android: { apps: { corten: null } } } };
    const op = amendOp("outline-row", draft, "2026-12-12", current);
    expect(op).not.toHaveProperty("body");
    expect(op).not.toHaveProperty("cells");
  });
  it("preserves significant whitespace in answers and app values", () => {
    const draft = { ...emptyDraft(), body: "  Café\n\n", cells: { android: { apps: { corten: "  العربية 🐟  " } } } };
    const op = amendOp("outline-row", draft, "2026-12-12", current);
    expect(op.body).toBe(draft.body);
    expect(op.cells).toEqual(draft.cells);
  });
  it("treats prototype-like app names as literal configured keys", () => {
    const draft = { ...emptyDraft(), cells: { android: { apps: { constructor: "Native constructor rows", toString: null } } } };
    expect(amendOp("outline-row", draft, "2026-12-12", current).cells).toEqual({ android: { apps: { constructor: "Native constructor rows" } } });
  });
});
