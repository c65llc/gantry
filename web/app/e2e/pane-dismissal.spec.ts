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


test("the inspector sits beside the view until the window is too narrow for both", async ({ page }) => {
  for (const width of [1000, 900]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("./"); await openExample(page);
    const pane = page.locator(".pane");
    if (!await pane.isVisible()) await page.getByRole("button", { name: "Inspector", exact: true }).click();
    const [main, side] = [await page.locator(".window-main").boundingBox(), await pane.boundingBox()];
    if (!main || !side) throw new Error("the view and the inspector are both shown");
    expect(main.x + main.width, `nothing of the view is under the inspector at ${width}px`).toBeLessThanOrEqual(side.x + 1);
  }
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
