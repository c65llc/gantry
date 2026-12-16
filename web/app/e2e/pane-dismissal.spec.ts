// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
import { test, expect } from "./test.ts";
import { openExample, expectNoAxeViolations } from "./helpers.ts";

test("narrow shared pane closes and returns focus to the main content", async ({ page }) => {
  await openExample(page);
  const close = page.getByRole("button", { name: "Close panel", exact: true });
  await expect(close).toBeHidden();
  await page.setViewportSize({ width: 390, height: 844 });
  if (!await close.isVisible()) {
    await page.getByRole("button", { name: "Inspector", exact: true }).click();
  }
  await expect(close).toBeVisible();
  await close.click();
  await expect(page.locator(".pane")).toBeHidden();
  await expect(page.locator(".window-main")).toBeFocused();
  await expectNoAxeViolations(page);
});
