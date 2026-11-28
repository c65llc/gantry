// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, openExample, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

/** cell is the matrix cell of ruling on platform, found by its row and column headers. */
function cell(page: Page, ruling: string, platform: string) {
  const matrix = page.getByRole("table", { name: /state on each platform/ });
  return matrix.getByRole("row", { name: new RegExp(`^${ruling}\\b`) }).getByRole("cell").nth(
    ["web", "macos", "ios", "android", "windows"].indexOf(platform),
  );
}

async function openLedger(page: Page) {
  await openExample(page);
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
}

test.describe("Ledger", () => {
  test("shows the example's states for two rulings", async ({ page }) => {
    await openLedger(page);
    await expect(cell(page, "mobile-tab-bar", "ios")).toHaveAttribute("data-state", "ruled");
    await expect(cell(page, "mobile-tab-bar", "ios")).toContainText("Ruled");
    await expect(cell(page, "mobile-tab-bar", "web")).toHaveAttribute("data-state", "na");
    await expect(cell(page, "mobile-tab-bar", "web")).toContainText("n/a");
    await expect(cell(page, "editability", "macos")).toHaveAttribute("data-state", "ruled");
    await expect(cell(page, "editability", "android")).toHaveAttribute("data-state", "na");
    await expect(cell(page, "mobile-tab-bar", "ios").getByRole("link")).toHaveAttribute("href", "#/ruling/mobile-tab-bar");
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

    await page.getByLabel("Show superseded").check();
    await expect(page.locator(".ledger__count")).toHaveText("3 of 3 rulings");
    await page.getByLabel("Status").selectOption("superseded");
    await expect(page.locator(".ledger__count")).toHaveText("1 of 3 rulings");
    await expect(page.getByRole("link", { name: "naming-labels", exact: true })).toBeVisible();

    await page.getByLabel("Status").selectOption("");
    await page.getByLabel("App").selectOption("tasks");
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
    await expect(cell(page, "mobile-tab-bar", "ios")).toContainText("Open defect D-042");
    await expect(cell(page, "editability", "macos")).toContainText("No assertion");
  });

  test("axe passes, light and dark, and the cells are reachable by keyboard", async ({ page }) => {
    await openLedger(page);
    await expectNoAxeViolations(page);
    await page.emulateMedia({ colorScheme: "dark" });
    await expectNoAxeViolations(page);
    await cell(page, "mobile-tab-bar", "ios").getByRole("link").focus();
    await expect(cell(page, "mobile-tab-bar", "ios").getByRole("link")).toBeFocused();
  });
});
