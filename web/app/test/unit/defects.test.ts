// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The defects board's model: its columns, its filters and their query,
// the new-defect op (equal to the one test/fixtures/defect-new-golden.json's
// Go test gives `gantry new defect`), owes in the CLI's grammar, and what a
// close still owes, as defect-closed-owing reads it.

import { readFileSync } from "node:fs";

import type { ClassOwes, Defect, Owe } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import {
  acceptedKinds,
  changesDefect,
  columns,
  draftOfDefect,
  editDefectOp,
  emptyNewDefect,
  filterDefects,
  filterOfQuery,
  newDefectOp,
  oweOf,
  oweString,
  queryOfFilter,
  STATUSES,
  statusLabel,
  stillOwed,
  summaryOf,
} from "../../src/model/defects.ts";

const golden = JSON.parse(readFileSync(new URL("../fixtures/defect-new-golden.json", import.meta.url), "utf8")) as {
  op: Record<string, unknown>;
};

function defect(over: Partial<Defect>): Defect {
  return {
    id: "D-1",
    title: "t",
    platforms: [],
    apps: [],
    rulings: [],
    severity: "",
    class: "",
    status: "open",
    legacyDuplicateOf: "",
    wontfixReason: "",
    frames: [],
    issue: "",
    owes: [],
    body: "",
    file: "docs/design/defects/D-1.md",
    ...over,
  };
}

describe("columns", () => {
  it("is one column per status, in the schema's order, then any other status", () => {
    expect(STATUSES).toEqual(["open", "fixed", "closed", "wontfix"]);
    const ds = [
      defect({ id: "D-1", status: "closed" }),
      defect({ id: "D-2", status: "open" }),
      defect({ id: "D-3", status: "odd" }),
      defect({ id: "D-4", status: "open" }),
    ];
    expect(columns(ds).map((c) => [c.status, c.defects.map((d) => d.id)])).toEqual([
      ["open", ["D-2", "D-4"]],
      ["fixed", []],
      ["closed", ["D-1"]],
      ["wontfix", []],
      ["odd", ["D-3"]],
    ]);
  });
});

describe("filterDefects", () => {
  const ds = [
    defect({ id: "D-1", platforms: ["ios"], class: "unread", severity: "polish" }),
    defect({ id: "D-2", platforms: ["ios", "web"], class: "unseen", severity: "blocking" }),
    defect({ id: "D-3", platforms: [], class: "unread", severity: "blocking" }),
  ];
  const ids = (f: Parameters<typeof filterDefects>[1]) => filterDefects(ds, f).map((d) => d.id);

  it("keeps every defect with no filter", () => {
    expect(ids({ platform: "", class: "", severity: "" })).toEqual(["D-1", "D-2", "D-3"]);
  });

  it("keeps a defect on the platform, of the class and of the severity; all must hold", () => {
    expect(ids({ platform: "ios", class: "", severity: "" })).toEqual(["D-1", "D-2"]);
    expect(ids({ platform: "web", class: "", severity: "" })).toEqual(["D-2"]);
    expect(ids({ platform: "", class: "unread", severity: "" })).toEqual(["D-1", "D-3"]);
    expect(ids({ platform: "", class: "", severity: "blocking" })).toEqual(["D-2", "D-3"]);
    expect(ids({ platform: "ios", class: "unread", severity: "blocking" })).toEqual([]);
  });
});

describe("filter query", () => {
  it("reads the filters from the query and writes only those set", () => {
    expect(filterOfQuery({ platform: "ios", class: "unread", other: "x" })).toEqual({ platform: "ios", class: "unread", severity: "" });
    expect(filterOfQuery(undefined)).toEqual({ platform: "", class: "", severity: "" });
    expect(queryOfFilter({ platform: "ios", class: "", severity: "polish" })).toEqual({ platform: "ios", severity: "polish" });
  });
});

describe("newDefectOp", () => {
  it("builds the op the Go golden records for the same input", () => {
    const op = newDefectOp({
      title: "  The tab bar's labels truncate at the largest text size ",
      body: "  ",
      class: "unread",
      severity: "polish",
      rulings: ["mobile-tab-bar", "naming-labels"],
      platforms: ["ios"],
      apps: ["edit", "tasks"],
      frames: ["f-tabbar-light"],
    });
    expect(op).toEqual(golden.op);
  });

  it("leaves out what is empty", () => {
    expect(newDefectOp({ ...emptyNewDefect(), title: "t" })).toEqual({ op: "new-defect", title: "t" });
  });
});

describe("owes", () => {
  it("writes each kind in the CLI's grammar", () => {
    expect(oweString({ kind: "assertion", assertionKind: "ui-test", platform: "ios", symbol: "A.b" })).toBe("assertion:ui-test:ios:A.b");
    expect(oweString({ kind: "primer", platform: "ios", line: "tab-bar-safe-area" })).toBe("primer:ios:tab-bar-safe-area");
    expect(oweString({ kind: "gate", gate: "design", check: "contrast" })).toBe("gate:design#contrast");
    expect(oweString({ kind: "amendment", ruling: "mobile-tab-bar", date: "2026-09-15" })).toBe("amendment:mobile-tab-bar@2026-09-15");
  });

  it("is null for a pick not yet complete", () => {
    expect(oweString({ kind: "assertion", assertionKind: "ui-test", platform: "ios", symbol: " " })).toBeNull();
    expect(oweString({ kind: "gate", gate: "design", check: "" })).toBeNull();
    expect(oweString({ kind: "amendment", ruling: "", date: "2026-09-15" })).toBeNull();
  });

  it("reads a defect's owe back into the grammar", () => {
    const owes: Owe[] = [
      { kind: "assertion", assertion: { kind: "ui-test", ref: "A.b", platform: "ios" } },
      { kind: "primer", primer: { platform: "ios", line: "l" } },
      { kind: "gate", gate: "g#c" },
      { kind: "amendment", amendment: "r@2026-01-02" },
      { kind: "odd" },
    ];
    expect(owes.map(oweOf)).toEqual(["assertion:ui-test:ios:A.b", "primer:ios:l", "gate:g#c", "amendment:r@2026-01-02", null]);
  });
});

describe("acceptedKinds", () => {
  const owes = (assertionKinds: string[]) => ({ anyOf: [], allOf: [], assertionKinds }) as unknown as ClassOwes;
  it("offers a gate where a UI test is asked for, as lint takes one for it", () => {
    expect(acceptedKinds(owes(["ui-test"]))).toEqual(["assertion", "gate"]);
    expect(acceptedKinds(owes(["unit-test"]))).toEqual(["assertion"]);
    expect(acceptedKinds(undefined)).toEqual(["assertion", "primer", "gate", "amendment"]);
  });
});

describe("stillOwed", () => {
  const any = (anyOf: string[], assertionKinds: string[] = []): ClassOwes => ({ anyOf, allOf: [], assertionKinds });

  it("preserves sentence fragments for the VS Code command", () => {
    expect(stillOwed(any(["assertion"]), [])).toEqual(["one owe of kind assertion"]);
  });

  it("owes something when nothing is picked", () => {
    expect(stillOwed(any(["amendment"]), [], "checklist")).toEqual(["This class needs a ruling amendment."]);
    expect(stillOwed(undefined, [], "checklist")).toEqual(["Add a gate check, a primer line, a test or a ruling amendment."]);
  });

  it("anyOf: one of the kinds", () => {
    expect(stillOwed(any(["gate", "assertion"]), ["primer:ios:l"], "checklist")).toEqual(["This class needs one of these: gate check or test."]);
    expect(stillOwed(any(["amendment"]), ["primer:ios:l", "amendment:r@2026-01-02"], "checklist")).toEqual([]);
  });

  it("allOf: every kind not yet picked", () => {
    const both: ClassOwes = { anyOf: [], allOf: ["primer", "amendment"], assertionKinds: [] };
    expect(stillOwed(both, ["gate:g#c"], "checklist")).toEqual(["This class needs a primer line.", "This class needs a ruling amendment."]);
    expect(stillOwed(both, ["amendment:r@d"], "checklist")).toEqual(["This class needs a primer line."]);
    expect(stillOwed(both, ["amendment:r@d", "primer:ios:l"], "checklist")).toEqual([]);
  });

  it("assertionKinds: an assertion of those kinds, which a gate check is for ui-test", () => {
    const unseen = any(["gate", "assertion"], ["ui-test"]);
    expect(stillOwed(unseen, ["assertion:unit-test:ios:A.b"], "checklist")).toEqual(["This class needs a test of kind ui-test."]);
    expect(stillOwed(unseen, ["assertion:ui-test:ios:A.b"], "checklist")).toEqual([]);
    expect(stillOwed(unseen, ["gate:g#c"], "checklist")).toEqual([]);
    expect(stillOwed(any(["gate"], ["unit-test"]), ["gate:g#c"], "checklist")).toEqual(["This class needs a test of kind unit-test."]);
  });

  it("a class with no owes, or an unknown one, owes only that something is picked", () => {
    expect(stillOwed(undefined, ["primer:ios:l"], "checklist")).toEqual([]);
    expect(stillOwed({ anyOf: [], allOf: [], assertionKinds: [] }, ["gate:g#c"], "checklist")).toEqual([]);
  });
});

describe("editing a defect", () => {
  const filed = defect({ title: "Clips", class: "unread", severity: "polish", platforms: ["ios"], body: "\nThe bar clips.\n\nMore.\n" });

  it("changes nothing until the form says something else", () => {
    expect(changesDefect(filed, draftOfDefect(filed))).toBe(false);
    expect(changesDefect(filed, { ...draftOfDefect(filed), title: " Clips " })).toBe(false);
    expect(changesDefect(filed, { ...draftOfDefect(filed), severity: "blocking" })).toBe(true);
  });

  it("sends every field, as the op replaces them all, and the account only when it changed", () => {
    expect(editDefectOp(filed, draftOfDefect(filed))).toEqual({
      op: "edit-defect", defect: "D-1", title: "Clips", class: "unread", severity: "polish", platforms: ["ios"],
    });
    expect(editDefectOp(filed, { ...draftOfDefect(filed), body: "", status: "fixed" })).toMatchObject({ body: "", status: "fixed" });
  });

  it("gives a card the first paragraph of the account", () => {
    expect(summaryOf(filed)).toBe("The bar clips.");
    expect(summaryOf(defect({}))).toBe("");
    expect([statusLabel("open"), statusLabel("wontfix")]).toEqual(["Open", "Won't fix"]);
  });
});
