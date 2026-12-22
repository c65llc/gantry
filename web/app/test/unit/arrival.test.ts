// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Model } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { arrivalFor, recordOf } from "../../src/arrival.ts";
import type { Route } from "../../src/router.ts";

const model = { rulings: [{ id: "tab-bar" }], passes: [{ id: "001" }], defects: [{ id: "D-001" }] } as unknown as Model;
const ledger = { name: "ledger" };

describe("where opening a project lands", () => {
  it.each<Route>([
    { name: "ruling", id: "tab-bar" },
    { name: "pass", id: "001" },
    { name: "defects", query: { focus: "D-001" } },
    { name: "defects", query: { platform: "ios" } },
    { name: "compare" },
    { name: "lint" },
  ])("keeps a link to $name the project has", (route) => {
    expect(arrivalFor(route, model)).toEqual({ to: route });
  });

  it.each<[Route, string]>([
    [{ name: "ruling", id: "gone" }, "the ruling gone"],
    [{ name: "pass", id: "009" }, "the pass 009"],
    [{ name: "defects", query: { focus: "D-009" } }, "the defect D-009"],
  ])("goes to the ledger and says so when the project lacks %j", (route, what) => {
    expect(recordOf(route)).toBe(what);
    expect(arrivalFor(route, model)).toEqual({ to: ledger, notice: `This project does not have ${what}, so this is its ledger.` });
  });

  it("goes to the ledger when the address names nothing", () => {
    expect(arrivalFor({ name: "open" }, model)).toEqual({ to: ledger });
    expect(arrivalFor({ name: "notFound" }, model)).toEqual({ to: ledger });
  });

  it("keeps the link in a project that cannot be read, whose view says why", () => {
    const route: Route = { name: "ruling", id: "tab-bar" };
    expect(arrivalFor(route, null)).toEqual({ to: route });
  });
});
