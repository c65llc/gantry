// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Close a defect: an owe its class does not take leaves Save disabled,
// says what is still owed, and writes nothing; the owed amendment then
// enables Save, which writes status: closed with the owes.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { withDefects } from "./fixtures/defects.ts";
import { expect, test } from "./test.ts";

const FILE = "docs/design/defects/D-043.md";

async function openDialog(page: Page) {
  await page.goto("./");
  await openFiles(page, withDefects(), "close");
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  await page.getByRole("button", { name: "Close D-043" }).click();
  return page.getByRole("dialog", { name: "Close D-043" });
}

test.describe("Close defect", () => {
  test("Save waits for what the class owes", async ({ page }) => {
    const dialog = await openDialog(page);
    const before = (await hostFiles(page))[FILE];
    const owed = dialog.getByRole("list", { name: "Still owed" });
    const save = dialog.getByRole("button", { name: "Save", exact: true });
    await expect(dialog).toContainText("Class unruled owes one owe of kind amendment.");
    await expect(owed).toContainText("one owe of kind amendment");
    await expect(save).toBeDisabled();

    // A primer line is not what an unruled defect owes.
    await dialog.getByLabel("Kind", { exact: true }).selectOption("primer");
    await dialog.getByLabel("Primer line", { exact: true }).selectOption("primer:ios:tab-bar-safe-area");
    await dialog.getByRole("button", { name: "Add owe" }).click();
    await expect(dialog.getByRole("list", { name: "Owes to close with" })).toContainText("primer:ios:tab-bar-safe-area");
    const preview = dialog.getByRole("region", { name: "Preview" });
    await expect(preview).toContainText("defect-closed-owing");
    await expect(owed).toContainText("one owe of kind amendment");
    await expect(save).toBeDisabled();
    await expectNoAxeViolations(page);
    expect((await hostFiles(page))[FILE]).toBe(before);

    // The owed amendment.
    await dialog.getByLabel("Kind", { exact: true }).selectOption("amendment");
    await dialog.getByLabel("Amendment", { exact: true }).selectOption("amendment:mobile-tab-bar@2026-09-15");
    await dialog.getByRole("button", { name: "Add owe" }).click();
    await expect(dialog).toContainText("Nothing more is owed.");
    await expect(preview).not.toContainText("defect-closed-owing");
    await expect(save).toBeEnabled();
    await save.click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Closed D-043." })).toBeVisible();

    const after = (await hostFiles(page))[FILE] ?? "";
    expect(after).toContain("status: closed");
    expect(after).toContain("primer");
    expect(after).toContain("mobile-tab-bar@2026-09-15");
    await expect(page.getByRole("region", { name: /^Closed\b/ }).getByRole("article", { name: /D-043/ })).toBeVisible();
  });

  test("Enter in an owe field adds the owe and never submits", async ({ page }) => {
    const dialog = await openDialog(page);
    const before = (await hostFiles(page))[FILE];
    const owes = dialog.getByRole("list", { name: "Owes to close with" });
    await dialog.getByLabel("Kind", { exact: true }).selectOption("gate");
    await dialog.getByLabel("Gate", { exact: true }).fill("design-sweep");
    await dialog.getByLabel("Check", { exact: true }).fill("tab-bar");
    await dialog.getByLabel("Check", { exact: true }).press("Enter");
    await expect(owes).toContainText("gate:design-sweep#tab-bar");
    await expect(dialog).toBeVisible();

    await dialog.getByLabel("Kind", { exact: true }).selectOption("assertion");
    await dialog.getByLabel("Symbol", { exact: true }).fill("TabBarIOSTests.testOrder");
    await dialog.getByLabel("Symbol", { exact: true }).press("Enter");
    await expect(owes).toContainText("TabBarIOSTests.testOrder");

    // An Enter with nothing to add adds nothing, and still does not submit.
    await dialog.getByLabel("Symbol", { exact: true }).press("Enter");
    await expect(dialog).toBeVisible();
    await expect(owes.getByRole("listitem")).toHaveCount(2);
    expect((await hostFiles(page))[FILE]).toBe(before);
    await expect(page.getByRole("status").filter({ hasText: "Closed D-043." })).toHaveCount(0);
  });

  test("removing the owed amendment disables Save again", async ({ page }) => {
    const dialog = await openDialog(page);
    await dialog.getByLabel("Kind", { exact: true }).selectOption("amendment");
    await dialog.getByLabel("Amendment", { exact: true }).selectOption("amendment:mobile-tab-bar@2026-09-15");
    await dialog.getByRole("button", { name: "Add owe" }).click();
    const save = dialog.getByRole("button", { name: "Save", exact: true });
    await expect(save).toBeEnabled();
    await dialog.getByRole("button", { name: "Remove amendment:mobile-tab-bar@2026-09-15" }).click();
    await expect(save).toBeDisabled();
    await expect(dialog.getByRole("list", { name: "Still owed" })).toContainText("one owe of kind amendment");
  });
});
