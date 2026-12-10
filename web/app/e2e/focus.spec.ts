// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Keyboard navigation: the skip link stays on the view and moves focus into
// it, and following a link to another view moves focus to that view's h1
// rather than dropping it on the body.

import { openExample } from "./helpers.ts";
import { expect, test } from "./test.ts";

test.describe("Focus", () => {
  test("the skip link focuses main and leaves the view and URL alone", async ({ page, browserName }) => {
    await openExample(page);
    await page.getByRole("link", { name: "Ledger" }).first().click();
    await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
    const url = page.url();
    // The skip link is first in the tab order: one step back from the sidebar's first button.
    const skip = page.getByRole("link", { name: "Skip to content" });
    await page.getByRole("button", { name: "Hide sidebar" }).focus();
    // WebKit on macOS tabs to links only with Option held.
    await page.keyboard.press(browserName === "webkit" && process.platform === "darwin" ? "Alt+Shift+Tab" : "Shift+Tab");
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.locator("main#main")).toBeFocused();
    await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
    expect(page.url()).toBe(url);
  });

  test("following a ledger row by keyboard focuses the ruling's h1", async ({ page }) => {
    await openExample(page);
    await page.getByRole("link", { name: "Ledger" }).first().click();
    const row = page.getByRole("link", { name: "mobile-tab-bar", exact: true });
    await row.focus();
    await page.keyboard.press("Enter");
    const h1 = page.getByRole("heading", { level: 1 });
    await expect(h1).toContainText("mobile-tab-bar");
    await expect(h1).toBeFocused();
  });

  test("a change of query alone keeps focus where it is", async ({ page }) => {
    await openExample(page);
    await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Defects" })).toBeFocused();
    await page.getByRole("heading", { level: 1, name: "Defects" }).evaluate(() => {
      const probe = document.createElement("button");
      probe.id = "probe";
      document.body.append(probe);
      probe.focus();
    });
    await page.evaluate(() => {
      location.hash = "#/defects?platform=ios";
    });
    await expect(page.locator("#probe")).toBeFocused();
  });
});
