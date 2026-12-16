// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { hrefFor, parseRoute } from "../../src/router.ts";
import type { Route } from "../../src/router.ts";

describe("parseRoute", () => {
  it.each<[string, Route]>([
    ["", { name: "open" }],
    ["#", { name: "open" }],
    ["#/", { name: "open" }],
    ["#/open", { name: "open" }],
    ["#/ledger", { name: "ledger" }],
    ["#/ledger/", { name: "ledger" }],
    ["#/ledger?app=tasks&selected=editability", { name: "ledger", query: { app: "tasks", selected: "editability" } }],
    ["#/ruling/mobile-tab-bar", { name: "ruling", id: "mobile-tab-bar" }],
    ["#/defects", { name: "defects" }],
    ["#/defects?platform=ios&class=unread", { name: "defects", query: { platform: "ios", class: "unread" } }],
    ["#/defects/?severity=polish", { name: "defects", query: { severity: "polish" } }],
    ["#/defects?platform=&class=", { name: "defects" }],
    ["#/defects?", { name: "defects" }],
    ["#/pass/037-editor-iphone", { name: "pass", id: "037-editor-iphone" }],
    ["#/compare", { name: "compare" }],
    ["#/compare?a=x&b=y", { name: "compare", query: { a: "x", b: "y" } }],
    ["#/compare?label=ios-light-home&passes=001,002", { name: "compare", query: { label: "ios-light-home", passes: "001,002" } }],
    ["#/lint", { name: "lint" }],
    ["#/ruling/a%20b", { name: "ruling", id: "a b" }],
  ])("%s", (hash, route) => {
    expect(parseRoute(hash)).toEqual(route);
  });

  it("an unknown or malformed route is not found", () => {
    for (const bad of [
      "#/nope",
      "#/ruling",
      "#/pass",
      "#/ruling/a/b",
      "#/ledger/x",
      "#/lint/x",
      "#/ruling/%E0%A4%A",
      "#/passes?x=1",
      "#/ruling/a?x=1",
      "#/defects/x?platform=ios",
      "#/notFound",
    ]) {
      expect(parseRoute(bad), bad).toEqual({ name: "notFound" });
    }
  });
});

describe("hrefFor", () => {
  it("is the inverse of parseRoute", () => {
    const routes: Route[] = [
      { name: "open" },
      { name: "ledger" },
      { name: "ledger", query: { app: "tasks", selected: "editability", q: "one & two" } },
      { name: "ruling", id: "mobile-tab-bar" },
      { name: "defects" },
      { name: "defects", query: { platform: "ios", class: "unread", severity: "polish" } },
      { name: "pass", id: "037-editor-iphone" },
      { name: "compare" },
      { name: "compare", query: { a: "x y", b: "<img src=x onerror=alert(1)>" } },
      { name: "compare", query: { label: "a&b=c #d", passes: "001,002" } },
      { name: "lint" },
    ];
    for (const r of routes) expect(parseRoute(hrefFor(r))).toEqual(r);
    expect(hrefFor({ name: "open" })).toBe("#/");
    expect(hrefFor({ name: "notFound" })).toBe("#/");
  });

  it("writes the defects query, dropping empty values, and round-trips & = # and a space", () => {
    expect(hrefFor({ name: "defects", query: { platform: "ios", class: "" } })).toBe("#/defects?platform=ios");
    expect(hrefFor({ name: "defects", query: { class: "" } })).toBe("#/defects");
    const r: Route = { name: "defects", query: { class: "a&b=c #d" } };
    expect(parseRoute(hrefFor(r))).toEqual(r);
  });

  it("round-trips an ID with ? / # and a space", () => {
    for (const id of ["a b", "a?b", "a/b", "a#b", "a%b"]) {
      const r: Route = { name: "ruling", id };
      expect(parseRoute(hrefFor(r))).toEqual(r);
    }
  });
});
