// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Undo and redo with the real core: an amendment taken back leaves every
// file, generated pages included, as it was byte for byte, from the project
// menu, the notice and the keys; and in the desktop app a ruling git has is
// amended instead.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

/** amend amends mobile-tab-bar through its form. */
async function amend(page: Page, summary: string): Promise<void> {
  await page.getByRole("button", { name: "Amend this ruling" }).click();
  const form = page.getByRole("form", { name: "Amend mobile-tab-bar" });
  await form.getByLabel("Summary", { exact: true }).fill(summary);
  await form.getByLabel("Replaces", { exact: true }).selectOption("none");
  await form.getByLabel("Decided by", { exact: true }).fill("design");
  const save = form.getByRole("button", { name: "Save amendment" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.getByRole("status").filter({ hasText: "Amendment saved." })).toBeVisible();
}

test("takes an amendment back byte for byte, from the menu, the notice and the keys", async ({ page }) => {
  await page.goto("./");
  await openFiles(page, referenceSlice(), "undo");
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  const before = await hostFiles(page);
  await amend(page, "Undo me");
  const after = await hostFiles(page);
  expect(after).not.toEqual(before);

  const projectMenu = page.getByRole("banner").getByRole("button", { name: /^undo/ });
  await projectMenu.click();
  await page.getByRole("menuitem", { name: "Undo Amend Ruling" }).click();
  await expect(page.getByText("Undid Amend Ruling.")).toBeVisible();
  expect(await hostFiles(page)).toEqual(before);
  await expectNoAxeViolations(page);

  await page.getByRole("button", { name: "Redo", exact: true }).click();
  await expect(page.getByText("Redid Amend Ruling.")).toBeVisible();
  expect(await hostFiles(page)).toEqual(after);

  await page.locator("#main h1").focus();
  await page.keyboard.press("ControlOrMeta+z");
  await expect(page.getByText("Undid Amend Ruling.")).toBeVisible();
  expect(await hostFiles(page)).toEqual(before);
  await projectMenu.click();
  // Nothing is left to undo, so the menu does not offer it.
  await expect(page.getByRole("menuitem", { name: "Redo Amend Ruling" })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: /^Undo/ })).toHaveCount(0);
});

test("offers the amend form for a ruling git has, and undoes nothing", async ({ page }) => {
  await page.goto("./");
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  await page.evaluate(
    (files) => (globalThis as unknown as { __gantryE2E: { openDesktop(files: Record<string, string>, name: string, commit: string): Promise<void> } }).__gantryE2E.openDesktop(files, "undo", "0123456789abcdef0123456789abcdef01234567"),
    referenceSlice(),
  );
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await amend(page, "Kept by git");
  await page.evaluate(() => (globalThis as unknown as { __gantryE2E: { desktopCommit(): void } }).__gantryE2E.desktopCommit());
  await page.locator("#main h1").focus();
  await page.keyboard.press("ControlOrMeta+z");
  await expect(page.getByText(/^Can't undo Amend Ruling: git already has /)).toBeVisible();
  await expect(page.locator("#main")).toContainText("Kept by git");
  await expect(page.getByRole("form", { name: "Amend mobile-tab-bar" })).toBeHidden();
  await page.getByRole("button", { name: "Amend Ruling", exact: true }).click();
  await expect(page.getByRole("form", { name: "Amend mobile-tab-bar" })).toBeVisible();
});
