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

async function openDialog(page: Page, more = "", kind = "unruled") {
  await page.goto("./");
  const files = withDefects();
  files[FILE] = (files[FILE] ?? "").replace("class: unruled", `class: ${kind}`);
  await openFiles(page, { ...files, "gantry.yaml": `${files["gantry.yaml"] ?? ""}${more}` }, "close");
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  await page.getByRole("button", { name: "Close D-043" }).click();
  return page.getByRole("dialog", { name: "Close D-043" });
}

test.describe("Close defect", () => {
  test("Save waits for what the class owes", async ({ page }) => {
    const dialog = await openDialog(page);
    const before = (await hostFiles(page))[FILE];
    const owed = dialog.getByRole("list", { name: "Missing proof" });
    const save = dialog.getByRole("button", { name: "Close defect", exact: true });
    await expect(dialog).toContainText("Closure proof for unruled");
    await expect(owed).toContainText("This class needs a ruling amendment.");
    await expect(save).toBeDisabled();

    // Only what an unruled defect can be closed with is offered.
    await expect(dialog.getByLabel("Kind", { exact: true }).getByRole("option")).toHaveText(["Ruling amendment"]);
    const preview = dialog.getByRole("region", { name: "Preview" });
    await expectNoAxeViolations(page);
    expect((await hostFiles(page))[FILE]).toBe(before);

    // The owed amendment.
    await dialog.getByLabel("Kind", { exact: true }).selectOption("amendment");
    await dialog.getByLabel("Amendment", { exact: true }).selectOption("amendment:mobile-tab-bar@2026-09-15");
    await dialog.getByRole("button", { name: "Add proof" }).click();
    await expect(dialog).toContainText("Nothing is missing");
    await expect(preview).not.toContainText("defect-closed-owing");
    await expect(save).toBeEnabled();
    await save.click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Closed D-043." })).toBeVisible();

    const after = (await hostFiles(page))[FILE] ?? "";
    expect(after).toContain("status: closed");
    expect(after).toContain("mobile-tab-bar@2026-09-15");
    await expect(page.getByRole("region", { name: /^Closed\b/ }).getByRole("article", { name: /D-043/ })).toBeVisible();
  });

  test("a gate is chosen, and Enter in a text field adds the proof and never submits", async ({ page }) => {
    const dialog = await openDialog(page, "\ngates:\n  design-sweep:\n    run: gantry sweep\n    checks: [tab-bar]\n", "unseen");
    const before = (await hostFiles(page))[FILE];
    const owes = dialog.getByRole("list", { name: "Proof to close with" });
    await dialog.getByLabel("Kind", { exact: true }).selectOption("gate");
    // The gates and checks gantry.yaml declares are chosen, never typed from memory.
    await expect(dialog.getByLabel("Check", { exact: true })).toBeDisabled();
    await dialog.getByLabel("Gate", { exact: true }).selectOption({ index: 1 });
    await dialog.getByLabel("Check", { exact: true }).selectOption({ index: 1 });
    await expect(dialog.getByText(/Unverified/)).toContainText("gantry sweep --gate design-sweep");
    await dialog.getByRole("button", { name: "Add proof" }).click();
    await expect(owes).toContainText(/gate:[a-z-]+#[a-z-]+/);
    await expect(dialog).toBeVisible();

    await dialog.getByLabel("Kind", { exact: true }).selectOption("assertion");
    await dialog.getByLabel("Test", { exact: true }).fill("TabBarIOSTests.testOrder");
    await dialog.getByLabel("Test", { exact: true }).press("Enter");
    await expect(owes).toContainText("TabBarIOSTests.testOrder");

    // An Enter with nothing to add adds nothing, and still does not submit.
    await dialog.getByLabel("Test", { exact: true }).press("Enter");
    await expect(dialog).toBeVisible();
    await expect(owes.getByRole("listitem")).toHaveCount(2);
    expect((await hostFiles(page))[FILE]).toBe(before);
    await expect(page.getByRole("status").filter({ hasText: "Closed D-043." })).toHaveCount(0);
  });

  test("removing the owed amendment disables Save again", async ({ page }) => {
    const dialog = await openDialog(page);
    await dialog.getByLabel("Kind", { exact: true }).selectOption("amendment");
    await dialog.getByLabel("Amendment", { exact: true }).selectOption("amendment:mobile-tab-bar@2026-09-15");
    await dialog.getByRole("button", { name: "Add proof" }).click();
    const save = dialog.getByRole("button", { name: "Close defect", exact: true });
    await expect(save).toBeEnabled();
    await dialog.getByRole("button", { name: "Remove amendment:mobile-tab-bar@2026-09-15" }).click();
    await expect(save).toBeDisabled();
    await expect(dialog.getByRole("list", { name: "Missing proof" })).toContainText("This class needs a ruling amendment.");
  });
});
