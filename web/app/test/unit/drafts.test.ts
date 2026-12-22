// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// @vitest-environment jsdom
import { afterEach, expect, it } from "vitest";

import type { Model } from "@c65llc/gantry-core";

import { countDrafts, defectDraftKey, draftOf, hasDefectDraft, hasDrafts, keepDraft, passDraftKey, rulingDraftKey } from "../../src/drafts.ts";
import { MemoryHost } from "../../src/host/memory.ts";
import { app } from "../../src/store.ts";

const before = app.host.value;
afterEach(() => {
  app.host.value = before;
});

it("keeps what is typed until it is forgotten, for the open project only", () => {
  const key = rulingDraftKey("amend", "tab-bar");
  app.host.value = new MemoryHost({}, { name: "One" });
  expect(hasDrafts()).toBe(false);
  keepDraft(key, { summary: "Move it" });
  keepDraft("ruling:other", { summary: "Other" });
  keepDraft("ruling:other", undefined);
  keepDraft("ruling:never", undefined);
  expect(draftOf(key)).toEqual({ summary: "Move it" });
  expect(hasDrafts()).toBe(true);

  app.host.value = new MemoryHost({}, { name: "Two" });
  expect(draftOf(key)).toBeUndefined();
  expect(hasDrafts()).toBe(false);
});

it("counts a ruling's draft only while the project has the ruling, or does not load", () => {
  app.host.value = new MemoryHost({}, { name: "One" });
  keepDraft(rulingDraftKey("answer", "tab-bar"), { body: "At the top." });
  expect(countDrafts()).toBe(1);
  app.model.value = { rulings: [{ id: "tab-bar" }] } as unknown as Model;
  expect(countDrafts()).toBe(1);
  app.model.value = { rulings: [] } as unknown as Model;
  expect([countDrafts(), hasDrafts()]).toEqual([0, false]);
  app.model.value = null;
});

it("counts a new defect's draft, and a defect's or pass's only while the project has it", () => {
  app.host.value = new MemoryHost({}, { name: "Three" });
  app.model.value = { rulings: [], defects: [{ id: "D-1" }], passes: [{ id: "001" }] } as unknown as Model;
  keepDraft(defectDraftKey(undefined), { title: "New" });
  keepDraft(defectDraftKey("D-1"), { title: "Kept" });
  keepDraft(defectDraftKey("D-2"), { title: "Gone" });
  keepDraft(passDraftKey("001"), { title: "Kept" });
  keepDraft(passDraftKey("002"), { title: "Gone" });
  expect(countDrafts()).toBe(3);
  expect([hasDefectDraft(), hasDefectDraft("D-1"), hasDefectDraft("D-3")]).toEqual([true, true, false]);
  // A form a frame started keeps words of its own.
  expect(defectDraftKey(undefined, { frames: ["a"] })).not.toBe(defectDraftKey(undefined));
  app.model.value = null;
});
