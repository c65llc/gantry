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


test("narrow toolbar scrolling keeps project commands pointer reachable", async ({ page }) => {
  for (const width of [900, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("./"); await openExample(page);
    const banner = page.getByRole("banner");
    await banner.locator(".project-menu > button").click();
    const close = page.getByRole("menuitem", { name: "Close Project", exact: true });
    await expect(close).toBeInViewport();
    await close.click();
    await expect(page.getByRole("button", { name: /^Open Folder/ })).toBeVisible();
  }
});
