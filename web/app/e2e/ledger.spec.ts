// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, openExample, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

/** cell is the cell of ruling on platform: its row, and the column whose header names the platform. */
async function cell(page: Page, ruling: string, platform: string) {
  const table = page.getByRole("table", { name: /state on each platform/ });
  const headers = await table.getByRole("columnheader").allTextContents();
  const column = headers.findIndex((h) => h.trim().toLowerCase() === platform);
  expect(column, `a column for ${platform}`).toBeGreaterThan(0);
  // The row header is cell 0 of the row's cells, so the column is offset by none: columnheader and rowheader both count as cells.
  return table.getByRole("row", { name: new RegExp(`^${ruling}\\b`) }).locator("th, td").nth(column);
}

async function openLedger(page: Page) {
  await openExample(page);
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
}

test.describe("Ledger", () => {
  test("shows the example's states for two rulings", async ({ page }) => {
    await openLedger(page);
    await expect(await cell(page, "mobile-tab-bar", "ios")).toHaveAttribute("data-state", "ruled");
    await expect(await cell(page, "mobile-tab-bar", "ios")).toContainText("Ruled");
    // web, android and windows are n/a for every ruling: hidden until asked for.
    const table = page.getByRole("table", { name: /state on each platform/ });
    await expect(table.getByRole("columnheader", { name: "Web", exact: true })).toHaveCount(0);
    await page.getByLabel(/Show n\/a platforms/).check();
    await expect(page).toHaveURL(/platforms=all/);
    await expect(await cell(page, "mobile-tab-bar", "web")).toHaveAttribute("data-state", "na");
    await expect(await cell(page, "mobile-tab-bar", "web")).toContainText("n/a");
    await expect(await cell(page, "editability", "macos")).toHaveAttribute("data-state", "ruled");
    await expect(await cell(page, "editability", "android")).toHaveAttribute("data-state", "na");
    // The row's ID is its one link; the cells are not links.
    await expect((await cell(page, "mobile-tab-bar", "ios")).getByRole("link")).toHaveCount(0);
    await expect(page.getByRole("link", { name: "mobile-tab-bar", exact: true })).toHaveAttribute("href", "#/ruling/mobile-tab-bar");
  });

  test("the list names each ruling's noun, status and owner", async ({ page }) => {
    await openLedger(page);
    const row = page.getByRole("table", { name: /Rulings/ }).getByRole("row", { name: /mobile-tab-bar/ });
    await expect(row).toContainText("Mobile tab bar");
    await expect(row).toContainText("ruled");
    await expect(row).toContainText("split");
  });

  test("filters by status and app, and hides superseded rulings until asked", async ({ page }) => {
    const files = referenceSlice();
    const retired = "docs/design/rulings/naming-labels.md";
    files[retired] = (files[retired] ?? "").replace("status: ruled", "status: superseded\nsupersededBy: editability");
    await page.goto("./");
    await openFiles(page, files, "variant");
    await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
    await expect(page.locator(".ledger__count")).toHaveText("2 of 3 rulings");
    await expect(page.getByRole("link", { name: "naming-labels" })).toHaveCount(0);

    // Asking for superseded by status shows them, without the toggle.
    await page.getByRole("group", { name: "Filter rulings" }).getByRole("button", { name: /^Superseded\b/ }).click();
    await expect(page.locator(".ledger__count")).toHaveText("1 of 3 rulings");
    await expect(page.getByLabel("Show superseded", { exact: true })).toBeChecked();
    await page.getByRole("group", { name: "Filter rulings" }).getByRole("button", { name: /^All rulings\b/ }).click();
    await expect(page.locator(".ledger__count")).toHaveText("2 of 3 rulings");
    await page.getByLabel("Show superseded", { exact: true }).check();
    await expect(page.locator(".ledger__count")).toHaveText("3 of 3 rulings");
    await page.getByRole("group", { name: "Filter rulings" }).getByRole("button", { name: /^Superseded\b/ }).click();
    await expect(page.locator(".ledger__count")).toHaveText("1 of 3 rulings");
    await expect(page.getByRole("link", { name: "naming-labels", exact: true })).toBeVisible();

    await page.getByRole("group", { name: "Filter rulings" }).getByRole("button", { name: /^All rulings\b/ }).click();
    await page.getByRole("group", { name: "Filter rulings" }).getByRole("button", { name: "tasks", exact: true }).click();
    // Every ruling is for all apps, so each matches.
    await expect(page.locator(".ledger__count")).toHaveText("3 of 3 rulings");
  });

  test("shows an open defect and a missing assertion in words", async ({ page }) => {
    const files = referenceSlice();
    const defect = "docs/design/defects/D-042.md";
    files[defect] = (files[defect] ?? "").replace("status: closed", "status: open");
    const ed = "docs/design/rulings/editability.md";
    files[ed] = (files[ed] ?? "").replace(/ {2}- \{kind: ui-test, ref: EditabilityMacTests.*\n/, "");
    await page.goto("./");
    await openFiles(page, files, "variant");
    await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
    await expect(await cell(page, "mobile-tab-bar", "ios")).toContainText("1 Defect");
    await expect(await cell(page, "editability", "macos")).toContainText("No assertion");
  });

  test("selecting a ruling opens its answer and platform rules in the inspector", async ({ page }) => {
    await openLedger(page);
    await page.getByRole("link", { name: "editability", exact: true }).focus();
    const inspector = page.getByRole("region", { name: "Ruling", exact: true });
    await expect(inspector.getByRole("heading", { name: "Current answer" })).toBeVisible();
    await expect(inspector.getByRole("heading", { name: "Platform rules" })).toBeVisible();
    await expect(inspector.getByRole("heading", { name: "Assertions" })).toBeVisible();
    await expect(page.getByLabel("Obligation coverage")).toContainText("platform rules");
    await expect(inspector.getByRole("button", { name: "Amend ruling" })).toBeVisible();
    // The actions stuck over the pane's end are as wide as what scrolls under them.
    const uncovered = await inspector.locator(".ledger__inspector-actions").evaluate((bar) => {
      const pane = bar.parentElement;
      if (!pane) return null;
      return pane.getBoundingClientRect().right - parseFloat(getComputedStyle(pane).paddingRight) - bar.getBoundingClientRect().right;
    });
    expect(uncovered).toBeCloseTo(0, 0);
  });

  test("restores its filters and selected ruling when returning from Compare", async ({ page }) => {
    await openLedger(page);
    const filters = page.getByRole("group", { name: "Filter rulings" });
    const ruled = filters.getByRole("button", { name: /^Ruled\b/ });
    const tasks = filters.getByRole("button", { name: "tasks", exact: true });
    const superseded = page.getByLabel("Show superseded", { exact: true });
    const search = page.getByRole("searchbox", { name: "Search rulings" });
    await ruled.click();
    await tasks.click();
    await superseded.check();
    await search.fill("i");
    await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).focus();

    await page.getByRole("link", { name: "Compare", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Compare", level: 1 })).toBeVisible();
    await page.goBack();

    await expect(ruled).toHaveAttribute("aria-pressed", "true");
    await expect(tasks).toHaveAttribute("aria-pressed", "true");
    await expect(superseded).toBeChecked();
    await expect(search).toHaveValue("i");
    await expect(page.getByRole("region", { name: "Ruling", exact: true }).locator(".inspector__form code").first()).toHaveText("mobile-tab-bar");
  });

  test("amends the focused ruling with A while leaving filter typing alone", async ({ page }) => {
    await openLedger(page);
    const search = page.getByRole("searchbox", { name: "Search rulings" });
    const dialog = page.getByRole("dialog", { name: "Amend ruling" });
    await search.press("a");
    await expect(search).toHaveValue("a");
    await expect(dialog).toBeHidden();
    await search.clear();

    const ruling = page.getByRole("link", { name: "mobile-tab-bar", exact: true });
    await ruling.press("a");
    await expect(dialog.getByRole("form", { name: "Amend mobile-tab-bar" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(ruling).toBeFocused();
  });

  test("axe passes, light and dark, and the cells are reachable by keyboard", async ({ page }) => {
    await openLedger(page);
    await expectNoAxeViolations(page);
    // Reduced motion first, and on its own: WebKit starts a transition from the

    // style before a change, so a button flipped to dark in the same step as

    // motion is turned off still eases its background, and axe reads it part way.

    await page.emulateMedia({ reducedMotion: "reduce" });

    await page.emulateMedia({ colorScheme: "dark" });
    await expectNoAxeViolations(page);
    const id = page.getByRole("link", { name: "mobile-tab-bar", exact: true });
    await id.focus();
    await expect(id).toBeFocused();
  });
});

test("a new ruling starts from the ledger, and its row says it is proposed", async ({ page }) => {
  await page.goto("./");
  await openFiles(page, referenceSlice(), "new-ruling");
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await page.getByRole("button", { name: "New ruling" }).click();
  const dialog = page.getByRole("dialog", { name: "New ruling" });
  await dialog.getByLabel("Noun", { exact: true }).fill("Empty inbox");
  await dialog.getByRole("button", { name: /ruling/ }).click();
  await expect(page).toHaveURL(/#\/ruling\/empty-inbox$/);
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await expect(page.getByRole("rowheader", { name: /empty-inbox/ })).toContainText("Proposed");
});

test("mobile view selector returns directly from a ruling to the ledger", async ({ page }) => {
  await openLedger(page);
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await expect(page).toHaveURL(/#\/ruling\/mobile-tab-bar/);
  await page.setViewportSize({ width: 390, height: 844 });
  const view = page.getByRole("combobox", { name: "Project view", exact: true });
  await expect(view).toHaveValue("");
  await view.selectOption("Ledger");
  await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
  await expect(view).toHaveValue("Ledger");
});
