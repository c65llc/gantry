// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop app's window freezes Object.prototype before the page runs
// (Tauri's freezePrototype). A library that assigns a property
// Object.prototype already has (valueOf, toString) to its own prototype
// then throws in strict code (the override mistake), and the app renders
// nothing: @preact/signals-core did, until web/patches/ fixed it. This runs
// the app under the same freeze, so the next dependency that does it fails
// here rather than as a blank window.

import { lintPill } from "./helpers.ts";
import { expect, test } from "./test.ts";

test("the app runs with Object.prototype frozen, as the desktop app's window has it", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (err) => errors.push(err.message));
  await page.addInitScript(() => {
    Object.freeze(Object.prototype);
  });
  await page.goto("./");
  expect(await page.evaluate(() => Object.isFrozen(Object.prototype))).toBe(true);
  await page.getByRole("button", { name: "Open Example Project" }).click();
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("main").getByRole("table", { name: "Rulings" })).toBeVisible();
  for (const [hash, heading] of [
    ["#/ruling/naming-labels", "Naming labels naming-labels"],
    ["#/defects", "Defects"],
    ["#/pass/037-editor-iphone", "Pass 037-editor-iphone"],
    ["#/compare", "Compare"],
    ["#/lint", "Problems"],
  ] as const) {
    await page.evaluate((h) => {
      location.hash = h;
    }, hash);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(heading);
  }
  expect(errors).toEqual([]);
});
