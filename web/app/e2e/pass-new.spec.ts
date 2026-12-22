// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Start a pass through the form: the file the app writes equals the one
// `gantry new pass` writes for the same input
// (test/fixtures/pass-new-golden.json, which internal/cli's
// TestAppNewPassGolden generates and checks), dated from the browser's
// clock, and the app opens the new pass.

import { readFileSync } from "node:fs";

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openExample, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

interface Golden {
  date: string;
  op: { slug: string; title: string };
  file: string;
  want: string;
}

const golden = JSON.parse(readFileSync(new URL("../test/fixtures/pass-new-golden.json", import.meta.url), "utf8")) as Golden;

async function openForm(page: Page) {
  // Noon local time, so the browser's local date is the golden's whatever its zone.
  await page.clock.setFixedTime(new Date(`${golden.date}T12:00:00`));
  await page.goto("./");
  await openFiles(page, referenceSlice(), "new-pass");
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await page.getByRole("button", { name: "New pass" }).click();
  return page.getByRole("dialog", { name: "New pass" });
}

test.describe("New pass", () => {
  test("writes what gantry new pass writes, then opens the pass", async ({ page }) => {
    const dialog = await openForm(page);
    await expect(dialog.getByLabel("Title", { exact: true })).toBeFocused();
    await dialog.getByLabel("Title", { exact: true }).fill("Tab bar, again");
    await expect(dialog.getByLabel("Slug", { exact: true })).toHaveValue("tab-bar-again");
    // A slug someone typed stays theirs when the title changes.
    await dialog.getByLabel("Slug", { exact: true }).fill(golden.op.slug);
    await dialog.getByLabel("Title", { exact: true }).fill(golden.op.title);
    const preview = dialog.getByRole("region", { name: "Preview" });
    await expect(preview).toContainText(golden.file);
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Start pass" }).click();

    await expect(page).toHaveURL(/#\/pass\/038$/);
    await expect(page.getByRole("heading", { level: 1, name: new RegExp(golden.op.title) })).toBeVisible();
    expect((await hostFiles(page))[golden.file]).toBe(golden.want);
  });

  test("Escape keeps what was typed, and Cancel drops it", async ({ page }) => {
    const dialog = await openForm(page);
    await dialog.getByLabel("Title", { exact: true }).fill("Half a pass");
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    const open = page.getByRole("button", { name: /^New pass/ }).first();
    await expect(open).toContainText("not saved");
    await open.click();
    await expect(dialog.getByLabel("Title", { exact: true })).toHaveValue("Half a pass");
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await open.click();
    await expect(dialog.getByLabel("Title", { exact: true })).toHaveValue("");
  });

  test("opens the review pass with N while Passes is focused", async ({ page }) => {
    await openExample(page);
    await page.getByRole("link", { name: "Passes", exact: true }).click();
    const heading = page.getByRole("heading", { name: "Passes", level: 1 });
    await expect(heading).toBeFocused();
    await heading.press("n");
    const dialog = page.getByRole("dialog", { name: "New pass" });
    const title = dialog.getByLabel("Title", { exact: true });
    await expect(title).toBeFocused();
    await title.press("n");
    await expect(title).toHaveValue("n");
    await expect(dialog).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(heading).toBeFocused();
  });

  test("a bad slug is refused by core, and nothing is written", async ({ page }) => {
    const dialog = await openForm(page);
    const before = await hostFiles(page);
    await dialog.getByLabel("Slug", { exact: true }).fill("Not Kebab");
    await dialog.getByLabel("Title", { exact: true }).fill("Whatever");
    await expect(dialog.getByRole("alert")).toContainText("kebab-case");
    await expect(dialog.getByRole("button", { name: "Start pass" })).toBeDisabled();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("button", { name: "New pass" })).toBeFocused();
    expect(await hostFiles(page)).toEqual(before);
  });
});
