// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Fill in a pass that was just started, and land it, without leaving the app.

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const FILE = "docs/design/passes/038-second-look/pass.md";
const started = '---\nid: "038"\ntitle: Second look\ndate: 2026-10-01\nstatus: open\n---\n';

test("a started pass is filled in and landed in the app", async ({ page }) => {
  await page.goto("./");
  await openFiles(page, { ...referenceSlice(), [FILE]: started }, "pass-edit");
  await page.evaluate(() => (location.hash = "#/pass/038"));
  await page.getByRole("button", { name: "Fill in this pass" }).click();
  const dialog = page.getByRole("dialog", { name: "Edit pass 038" });
  await expect(dialog.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await dialog.getByLabel("Account", { exact: true }).fill("The bar holds in both appearances.");
  await dialog.getByRole("group", { name: "Platforms" }).getByRole("checkbox", { name: "ios" }).check();
  await dialog.getByRole("group", { name: "Rulings it touched" }).getByRole("checkbox", { name: /mobile-tab-bar/ }).check();

  // Escape keeps it for the next time.
  await page.keyboard.press("Escape");
  await expect(page.getByRole("status").filter({ hasText: "What you typed is kept" })).toBeVisible();
  await page.getByRole("button", { name: "Fill in this pass · not saved" }).click();
  await expect(dialog.getByLabel("Account", { exact: true })).toHaveValue("The bar holds in both appearances.");

  await dialog.getByLabel("Status").selectOption("landed");
  await expect(dialog.getByRole("region", { name: "Preview" })).toContainText("+status: landed");
  await expectNoAxeViolations(page);
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Saved pass 038." })).toBeVisible();
  await expect(page.getByRole("button", { name: "Edit pass" })).toBeFocused();
  expect((await hostFiles(page))[FILE]).toBe(
    '---\nid: "038"\ntitle: Second look\ndate: 2026-10-01\nstatus: landed\nplatforms: [ios]\nrulings: [mobile-tab-bar]\n---\n\nThe bar holds in both appearances.\n',
  );
});
