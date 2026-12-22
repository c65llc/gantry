// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A ruling's references to Airframe and Starboard records: a card says what
// each is, and a broken one is marked where it stands.

import { expectNoAxeViolations, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

test("a reference opens a card by it, and a broken one names the nearest", async ({ page }) => {
  const files = referenceSlice();
  const ruling = "docs/design/rulings/mobile-tab-bar.md";
  await page.goto("/");
  await openFiles(page, {
    ...files,
    "airframe.yaml": "version: 1\n",
    "design-system/tokens/a.tokens.json": JSON.stringify({ "tab-bar-target-height": { $value: { value: 44, unit: "px" } } }),
    [ruling]: `${files[ruling] ?? ""}\nEach is @token:tab-bar-target-height high, not @token:tab-bar-min-height.\n`,
  });
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  const good = page.getByRole("button", { name: "@token:tab-bar-target-height", exact: true });
  await good.click();
  const card = page.getByRole("dialog", { name: "@token:tab-bar-target-height" });
  await expect(card).toContainText("44px");
  await expect(card).toBeFocused();
  await expect(card.getByRole("link", { name: "Open in Airframe" })).toHaveAttribute("href", "https://airframe.uijig.com/app/#/tokens/tab-bar-target-height");
  const [at, by] = [await card.boundingBox(), await good.boundingBox()];
  expect(Math.abs((at?.x ?? 0) - (by?.x ?? 0))).toBeLessThan(400);
  await expectNoAxeViolations(page);
  await page.keyboard.press("Escape");
  await expect(card).toHaveCount(0);
  await expect(good).toBeFocused();

  await page.getByRole("button", { name: "@token:tab-bar-min-height (not found)" }).click();
  const broken = page.getByRole("dialog", { name: "@token:tab-bar-min-height" });
  await expect(broken).toContainText("Nearest name: @token:tab-bar-target-height");
  await expectNoAxeViolations(page);
  // A click elsewhere shuts it.
  await page.getByRole("heading", { level: 1 }).click();
  await expect(broken).toHaveCount(0);
});
