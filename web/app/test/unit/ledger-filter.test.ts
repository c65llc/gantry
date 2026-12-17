// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// filterRulings: the status and app filters, and the superseded toggle.

import type { Ruling } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { filterRulings } from "../../src/views/Ledger.tsx";

function ruling(id: string, apps: string[], status = "ruled"): Ruling {
  return { id, noun: id, status, supersededBy: "", owner: "os", apps, cells: {}, fields: {}, assertions: [], refs: [], motion: [], amendments: [], body: "", file: "", base: "", source: "" };
}

const rulings = [
  ruling("for-tasks", ["tasks"]),
  ruling("for-wiki", ["wiki"]),
  ruling("for-all", []),
  ruling("old", [], "superseded"),
  ruling("draft", ["tasks", "wiki"], "proposed"),
];
const ids = (rs: Ruling[]) => rs.map((r) => r.id);
const none = { status: "", app: "", superseded: false };

describe("filterRulings", () => {
  it("hides superseded rulings by default, and shows them when asked", () => {
    expect(ids(filterRulings(rulings, none))).toEqual(["for-tasks", "for-wiki", "for-all", "draft"]);
    expect(ids(filterRulings(rulings, { ...none, superseded: true }))).toContain("old");
  });

  it("the app filter excludes rulings for other apps and keeps those for all apps", () => {
    expect(ids(filterRulings(rulings, { ...none, app: "tasks" }))).toEqual(["for-tasks", "for-all", "draft"]);
    expect(ids(filterRulings(rulings, { ...none, app: "wiki" }))).toEqual(["for-wiki", "for-all", "draft"]);
    expect(ids(filterRulings(rulings, { ...none, app: "edit" }))).toEqual(["for-all"]);
  });

  it("the status filter keeps one status", () => {
    expect(ids(filterRulings(rulings, { ...none, status: "proposed" }))).toEqual(["draft"]);
  });

  it("asking for superseded by status shows them without the toggle", () => {
    expect(ids(filterRulings(rulings, { ...none, status: "superseded" }))).toEqual(["old"]);
  });

  it("combines the filters", () => {
    expect(ids(filterRulings(rulings, { status: "ruled", app: "wiki", superseded: true }))).toEqual(["for-wiki", "for-all"]);
  });
});
