// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// New Primer Line… and Rename Primer Line… (`gantry new primer-line`,
// `gantry rename-id primer:…`) from the project menu: each previews what
// core.edit writes, then writes it. A rename also rewrites the defect that
// owes the line. core's own tests check the files equal the CLI's.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const PRIMER = "docs/design/primers/ios.md";

async function choose(page: Page, command: string) {
  await page.goto("./");
  await openFiles(page, referenceSlice(), "reference-slice");
  await page.getByRole("banner").getByRole("button", { name: /^reference-slice/ }).click();
  await page.getByRole("menu", { name: "Project reference-slice" }).getByRole("menuitem", { name: command }).click();
}

test.describe("Primer lines", () => {
  test("New Primer Line… adds a line to the platform's primer", async ({ page }) => {
    await choose(page, "New Primer Line…");
    const dialog = page.getByRole("dialog", { name: "New primer line" });
    await dialog.getByLabel("Platform", { exact: true }).selectOption("ios");
    await dialog.getByLabel("What went wrong", { exact: true }).fill("Hard-code the home indicator height.");
    await dialog.getByLabel("The right way", { exact: true }).fill("Read the safe-area inset.");
    await dialog.getByLabel("Defect", { exact: true }).selectOption("D-042");
    await dialog.getByLabel("ID", { exact: true }).fill("read-the-inset");
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText(PRIMER);
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Add line" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText("Added the line to the ios primer.")).toBeVisible();
    const primer = (await hostFiles(page))[PRIMER] ?? "";
    expect(primer).toContain("id: read-the-inset");
    expect(primer).toContain("wrong: Hard-code the home indicator height.");
    expect(primer).toContain("id: tab-bar-safe-area");
  });

  test("Rename Primer Line… renames the line and the owes that name it, and refuses a bad ID", async ({ page }) => {
    await choose(page, "Rename Primer Line…");
    const dialog = page.getByRole("dialog", { name: "Rename primer line" });
    await expect(dialog.getByLabel("Line", { exact: true })).toHaveValue("primer:ios:tab-bar-safe-area");
    await dialog.getByLabel("New ID", { exact: true }).fill("Bad ID");
    await expect(dialog.getByRole("alert")).toContainText("kebab-case");
    await expect(dialog.getByRole("button", { name: "Rename line" })).toBeDisabled();
    await dialog.getByLabel("New ID", { exact: true }).fill("bar-on-safe-area");
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText(PRIMER);
    await dialog.getByRole("button", { name: "Rename line" }).click();
    await expect(dialog).toBeHidden();
    const files = await hostFiles(page);
    expect(files[PRIMER]).toContain("id: bar-on-safe-area");
    const owing = Object.entries(files).filter(([path, text]) => path.startsWith("docs/design/defects/") && text.includes("line: bar-on-safe-area"));
    expect(owing.length).toBeGreaterThan(0);
    expect(Object.values(files).some((text) => /line: tab-bar-safe-area\b/.test(text))).toBe(false);
  });
});
