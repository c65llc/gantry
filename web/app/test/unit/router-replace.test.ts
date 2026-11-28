// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import { describe, expect, it } from "vitest";

import { replaceRoute, route } from "../../src/router.ts";

describe("replaceRoute", () => {
  it("changes the address and the route without a new history entry", () => {
    location.hash = "#/ledger";
    const before = history.length;
    replaceRoute({ name: "ruling", id: "mobile-tab-bar" });
    expect(location.hash).toBe("#/ruling/mobile-tab-bar");
    expect(history.length).toBe(before);
    expect(route.value).toEqual({ name: "ruling", id: "mobile-tab-bar" });
  });
});
