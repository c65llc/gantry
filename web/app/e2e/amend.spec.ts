// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Amend through the form, with an evidence frame: the file the app writes
// equals the one `gantry amend --evidence` writes for the same input
// (test/fixtures/amend-golden.json, which internal/cli's
// TestAppAmendGolden generates and checks). The browser's clock is set to
// the golden's date, since the form dates the amendment from it.

import { readFileSync } from "node:fs";

import type { Page } from "@playwright/test";

import { addAssertions, expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

interface Golden {
  date: string;
  manifest: Record<string, string>;
  op: { summary: string; replaces: string; change: string; by: string; pass: string; assertions: string[]; evidence: string[] };
  file: string;
  want: string;
}

const golden = JSON.parse(readFileSync(new URL("../test/fixtures/amend-golden.json", import.meta.url), "utf8")) as Golden;

async function openForm(page: Page) {
  // Noon local time, so the browser's local date is the golden's whatever its zone.
  await page.clock.setFixedTime(new Date(`${golden.date}T12:00:00`));
  await page.goto("./");
  await openFiles(page, { ...referenceSlice(), ...golden.manifest }, "amend");
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  await page.getByRole("button", { name: "Amend this ruling" }).click();
  return page.getByRole("form", { name: "Amend mobile-tab-bar" });
}

test.describe("Amend", () => {
  test("writes what gantry amend --evidence writes", async ({ page }) => {
    const form = await openForm(page);
    const { op } = golden;
    await form.getByLabel("Summary", { exact: true }).fill(op.summary);
    await form.getByLabel("Replaces", { exact: true }).selectOption(op.replaces);
    await form.getByLabel("Kind of change", { exact: true }).selectOption(op.change);
    await form.getByLabel("Decided by", { exact: true }).fill(op.by);
    await form.getByLabel("Pass", { exact: true }).selectOption(op.pass);
    await addAssertions(form, op.assertions);
    for (const id of op.evidence) await form.getByRole("checkbox", { name: new RegExp(id) }).check();

    const preview = form.getByRole("region", { name: "Preview" });
    await expect(preview).toContainText(golden.file);
    await expect(preview).toContainText("+    evidence: [f-tabbar-light]");
    await expect(preview).toContainText(`+    summary: ${op.summary}`);
    await expectNoAxeViolations(page);

    const save = form.getByRole("button", { name: "Save amendment" });
    await expect(save).toBeEnabled();
    await save.click();
    await expect(page.getByRole("status").filter({ hasText: "Amendment saved." })).toBeVisible();

    const files = await hostFiles(page);
    expect(files[golden.file]).toBe(golden.want);
    const first = page.getByRole("list", { name: "Amendments, newest first" }).getByRole("listitem").first();
    await expect(first).toContainText(op.summary);
    await expect(first.getByRole("link", { name: /f-tabbar-light/ })).toBeVisible();
  });

  test("an amendment with no summary says what is missing, and Save stays disabled until it has one", async ({ page }) => {
    const form = await openForm(page);
    const before = (await hostFiles(page))[golden.file];
    await form.getByLabel("Replaces", { exact: true }).selectOption("none");
    await expect(form.getByRole("button", { name: "Save amendment" })).toBeDisabled();
    await form.getByRole("button", { name: "Add a summary to save" }).click();
    await expect(form.getByLabel("Summary", { exact: true })).toBeFocused();
    await page.keyboard.type("s");
    await expect(form.getByRole("button", { name: "Add a summary to save" })).toHaveCount(0);
    await expect(form.getByRole("button", { name: "Save amendment" })).toBeEnabled();
    expect((await hostFiles(page))[golden.file]).toBe(before);
  });
});
