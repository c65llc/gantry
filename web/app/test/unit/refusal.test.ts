// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { expect, it } from "vitest";

import { refusal } from "../../src/model/refusal.ts";

it("says why without the call it came from", () => {
  expect(refusal(new Error("edit: op 0 (new-ruling): ruling tab-bar already exists"))).toBe("Ruling tab-bar already exists.");
  expect(refusal(new Error("op 1 (rename-primer-line): no such line"))).toBe("No such line.");
  expect(refusal("The worker stopped.")).toBe("The worker stopped.");
});
