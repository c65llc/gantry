// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Page } from "@playwright/test";
import { expectNoAxeViolations, failWrites, hostFiles, openFiles, putFile } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const FILE = "docs/design/rulings/mobile-tab-bar.md";
const ANSWER = "## Current answer\n\nCafé 🐟 — العربية\n";
const DEFAULT = "Native Android navigation with keyboard focus.";
const SUMMARY = "Update the current answer and platform rules together";

async function open(page: Page) {
  await page.goto("./");
  const files = referenceSlice();
  const source = files[FILE];
  if (!source) throw new Error("Missing ruling fixture");
  files[FILE] = source.replace('  android: "n/a: Android uses the system navigation bar"', '  android:\n    default: Android native rows\n    apps: {slides: Slides-specific rows, tasks: Tasks-specific rows}');
  await openFiles(page, files, "current-ruling-content");
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await page.getByRole("button", { name: "Amend this ruling", exact: true }).click();
  return page.getByRole("form", { name: "Amend mobile-tab-bar" });
}
async function edit(page: Page) {
  const form = await open(page);
  await form.getByLabel("Summary", { exact: true }).fill(SUMMARY);
  await form.getByLabel("Replaces", { exact: true }).selectOption("none");
  await form.getByLabel("Kind of change", { exact: true }).selectOption("answer");
  await form.getByLabel("Decided by", { exact: true }).fill("e2e");
  await form.getByLabel("Current answer (Markdown)", { exact: true }).fill(ANSWER);
  await form.getByLabel("android default", { exact: true }).fill(DEFAULT);
  await form.getByLabel("android / slides: use platform default", { exact: true }).check();
  const preview = form.getByRole("region", { name: "Preview" });
  await expect(preview).toContainText("Café 🐟 — العربية");
  await expect(preview).toContainText(DEFAULT);
  await expect(form.getByRole("button", { name: "Save amendment", exact: true })).toBeEnabled();
  return form;
}

test("current answer, platform defaults and app reset preview/save/reopen together", async ({ page }) => {
  const form = await edit(page);
  await expectNoAxeViolations(page);
  await form.getByRole("button", { name: "Save amendment", exact: true }).click();
  await expect(page.locator(".amend__status")).toHaveText("Amendment saved.");
  const files = await hostFiles(page);
  const saved = files[FILE] ?? "";
  expect(saved).toContain("Café 🐟 — العربية");
  expect(saved).toContain(DEFAULT);
  expect(saved).not.toContain("Slides-specific rows");
  expect(saved).toContain("Tasks-specific rows");
  expect(saved).toContain("dark-edge: A 1px hairline");
  expect(saved.split(SUMMARY).length - 1).toBe(1);
  await openFiles(page, files, "reopen-current-ruling-content");
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await page.getByRole("button", { name: "Amend this ruling", exact: true }).click();
  const reopened = page.getByRole("form", { name: "Amend mobile-tab-bar" });
  await expect(reopened.getByLabel("Current answer (Markdown)", { exact: true })).toHaveValue(ANSWER);
  await expect(reopened.getByLabel("android default", { exact: true })).toHaveValue(DEFAULT);
  await expect(reopened.getByLabel("android / slides: use platform default", { exact: true })).toBeChecked();
  await expect(reopened.getByLabel("android / slides override", { exact: true })).toHaveValue(DEFAULT);
  await expect(reopened.getByLabel("android / tasks override", { exact: true })).toHaveValue("Tasks-specific rows");
});

test("failed content save retains one combined amendment and retry writes it once", async ({ page }) => {
  const form = await edit(page);
  const before = (await hostFiles(page))[FILE];
  await failWrites(page, "The test folder refused the content write.");
  await form.getByRole("button", { name: "Save amendment", exact: true }).click();
  await expect(page.locator(".amend__status")).toContainText("The test folder refused the content write.");
  await expect(form.getByLabel("Current answer (Markdown)", { exact: true })).toBeDisabled();
  await expect(form.getByLabel("android default", { exact: true })).toBeDisabled();
  expect((await hostFiles(page))[FILE]).toBe(before);
  await form.getByRole("button", { name: "Retry save", exact: true }).click();
  await expect(page.locator(".amend__status")).toHaveText("Amendment saved.");
  const saved = (await hostFiles(page))[FILE] ?? "";
  expect(saved.split(SUMMARY).length - 1).toBe(1);
  expect(saved).toContain("Café 🐟 — العربية");
  expect(saved).toContain(DEFAULT);
  expect(saved).not.toContain("Slides-specific rows");
});

test("a newer outside answer is reloaded instead of overwritten by a stale content save", async ({ page }) => {
  const form = await edit(page);
  const before = (await hostFiles(page))[FILE] ?? "";
  const outside = `${before.trimEnd()}\n\nOutside answer that must survive.\n`;
  await putFile(page, FILE, outside);
  await form.getByRole("button", { name: "Save amendment", exact: true }).click();
  await expect(page.locator(".amend__status")).toContainText("changed on disk");
  expect((await hostFiles(page))[FILE]).toBe(outside);
  await form.getByLabel("Current answer (Markdown)", { exact: true }).fill("Updated after reloading.\n");
  await expect(form.getByRole("region", { name: "Preview" })).toContainText("Updated after reloading.");
  expect((await hostFiles(page))[FILE]).toBe(outside);
});

test("a blank platform answer refuses the combined content change without a write", async ({ page }) => {
  const form = await edit(page);
  const before = (await hostFiles(page))[FILE];
  await form.getByLabel("android default", { exact: true }).fill("   ");
  await expect(form.getByRole("alert")).toContainText("cells.android.default is blank");
  await expect(form.getByRole("button", { name: "Save amendment", exact: true })).toBeDisabled();
  expect((await hostFiles(page))[FILE]).toBe(before);
});
