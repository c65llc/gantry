// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Amend through the form, with an evidence frame: the file the app writes
// equals the one `gantry amend --evidence` writes for the same input
// (test/fixtures/amend-golden.json, which internal/cli's
// TestAppAmendGolden generates and checks). The browser's clock is set to
// the golden's date, since the form dates the amendment from it.

import { readFileSync } from "node:fs";

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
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
    await form.getByLabel("Assertions", { exact: true }).fill(op.assertions.join("\n"));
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

  test("an amend core refuses shows why, and Save stays disabled", async ({ page }) => {
    const form = await openForm(page);
    const before = (await hostFiles(page))[golden.file];
    await form.getByLabel("Replaces", { exact: true }).selectOption("none");
    // No summary yet: core says it is required.
    await expect(form.getByRole("alert")).toContainText("Summary and replaces are required");
    await expect(form.getByRole("button", { name: "Save amendment" })).toBeDisabled();
    await form.getByLabel("Assertions", { exact: true }).fill("not an assertion");
    await form.getByLabel("Summary", { exact: true }).fill("s");
    await expect(form.getByRole("alert")).toContainText("assertion");
    await expect(form.getByRole("button", { name: "Save amendment" })).toBeDisabled();
    expect((await hostFiles(page))[golden.file]).toBe(before);
  });
});
