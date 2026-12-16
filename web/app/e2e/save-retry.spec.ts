// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A save the folder refuses leaves the change applied in memory and its
// write kept (state.ts). The form that made it then holds it and offers
// Retry save, which writes the kept change: saving again must never run
// the op a second time, which would file a second defect under the next
// ID, start a second pass or append a second amendment. And a new record's
// ID comes from the folder as it is now: one an agent or the CLI filed
// after the app read the project is counted, so the app takes the next
// free ID instead of that one again.

import type { Page } from "@playwright/test";

import { failWrites, hostFiles, openFiles, putFile } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const REFUSED = "The folder refused the write.";
const DEFECTS = "docs/design/defects/";
const PASSES = "docs/design/passes/";
const RULING = "docs/design/rulings/mobile-tab-bar.md";

/** under is the paths of files under dir. */
const under = (files: Record<string, string>, dir: string) => Object.keys(files).filter((p) => p.startsWith(dir)).sort();

const reloaded = (page: Page) => page.getByRole("status").filter({ hasText: "Reloaded: changed on disk" });

async function newDefect(page: Page) {
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects", exact: true }).click();
  await page.getByRole("button", { name: "New defect", exact: true }).click();
  return page.getByRole("dialog", { name: "New defect" });
}

async function newPass(page: Page) {
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Ledger", exact: true }).click();
  await page.getByRole("button", { name: "New pass", exact: true }).click();
  return page.getByRole("dialog", { name: "New pass" });
}

test.describe("A failed save", () => {
  test("of a new defect retries the kept write and files exactly one defect", async ({ page }) => {
    await page.goto("./");
    await openFiles(page, referenceSlice(), "retry-defect");
    const before = under(await hostFiles(page), DEFECTS);
    await failWrites(page, REFUSED);

    const dialog = await newDefect(page);
    await dialog.getByLabel("Title", { exact: true }).fill("Filed once, saved on retry");
    await dialog.getByLabel("Class", { exact: true }).selectOption("unseen");
    await dialog.getByLabel("Severity", { exact: true }).selectOption("polish");
    await dialog.getByRole("button", { name: "File defect", exact: true }).click();

    // The dialog holds the defect: the reason, Retry save, the fields shut.
    await expect(dialog.getByRole("status")).toContainText(`Not saved: ${REFUSED}`);
    await expect(dialog.getByRole("status")).toContainText("Retry save writes D-043 again");
    await expect(dialog.getByLabel("Title", { exact: true })).toBeDisabled();
    await expect(dialog.getByRole("button", { name: "File defect", exact: true })).toHaveCount(0);
    expect(under(await hostFiles(page), DEFECTS)).toEqual(before);

    await dialog.getByRole("button", { name: "Retry save", exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Filed D-043." })).toBeVisible();
    const after = await hostFiles(page);
    expect(under(after, DEFECTS)).toEqual([...before, `${DEFECTS}D-043.md`].sort());
    expect(after[`${DEFECTS}D-043.md`]).toContain("title: Filed once, saved on retry");
  });

  test("of an amendment retries the kept write and appends exactly one amendment", async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-11-28T12:00:00"));
    await page.goto("./");
    await openFiles(page, referenceSlice(), "retry-amend");
    await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
    await page.getByRole("button", { name: "Amend this ruling", exact: true }).click();
    const form = page.getByRole("form", { name: "Amend mobile-tab-bar" });
    const summary = "Amended once, saved on retry";
    await form.getByLabel("Summary", { exact: true }).fill(summary);
    await form.getByLabel("Replaces", { exact: true }).selectOption("none");
    await form.getByLabel("Change", { exact: true }).selectOption("none");
    await form.getByLabel("By", { exact: true }).fill("e2e");
    await expect(form.getByRole("region", { name: "Preview" })).toContainText(RULING);
    const before = (await hostFiles(page))[RULING] ?? "";
    await failWrites(page, REFUSED);

    await form.getByRole("button", { name: "Save amendment", exact: true }).click();
    const status = page.locator(".amend__status");
    await expect(status).toContainText(`Not saved: ${REFUSED}`);
    await expect(form.getByLabel("Summary", { exact: true })).toBeDisabled();
    expect((await hostFiles(page))[RULING]).toBe(before);

    await form.getByRole("button", { name: "Retry save", exact: true }).click();
    await expect(status).toHaveText("Amendment saved.");
    const after = (await hostFiles(page))[RULING] ?? "";
    expect(after.split(summary).length - 1).toBe(1);
    expect(before).not.toContain(summary);
  });

  test("of a new pass retries the kept write and starts exactly one pass", async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-11-28T12:00:00"));
    await page.goto("./");
    await openFiles(page, referenceSlice(), "retry-pass");
    const before = under(await hostFiles(page), PASSES);
    await failWrites(page, REFUSED);

    const dialog = await newPass(page);
    await dialog.getByLabel("Slug", { exact: true }).fill("retry-once");
    await dialog.getByLabel("Title", { exact: true }).fill("Started once, saved on retry");
    await dialog.getByRole("button", { name: "Start pass", exact: true }).click();
    await expect(dialog.getByRole("status")).toContainText(`Not saved: ${REFUSED}`);
    await expect(dialog.getByLabel("Slug", { exact: true })).toBeDisabled();

    await dialog.getByRole("button", { name: "Retry save", exact: true }).click();
    await expect(page).toHaveURL(/#\/pass\/038$/);
    expect(under(await hostFiles(page), PASSES)).toEqual([...before, `${PASSES}038-retry-once/pass.md`].sort());
  });
});

test.describe("A new record's ID", () => {
  test("counts a pass filed outside the app after it read the project", async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-11-28T12:00:00"));
    await page.goto("./");
    const files = referenceSlice();
    await openFiles(page, files, "outside-pass");
    const template = files[`${PASSES}037-editor-iphone/pass.md`] ?? "";
    const outside = template.replace(/^id: "037"$/m, 'id: "038"').replace(/^title: .*$/m, "title: Filed outside");
    await putFile(page, `${PASSES}038-outside/pass.md`, outside);

    const dialog = await newPass(page);
    await dialog.getByLabel("Slug", { exact: true }).fill("inside");
    await dialog.getByLabel("Title", { exact: true }).fill("Filed in the app");
    await dialog.getByLabel("Class", { exact: true }).selectOption("unseen");
    await dialog.getByLabel("Severity", { exact: true }).selectOption("polish");
    // The app read the project before the outside pass: its preview says 038.
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText(`${PASSES}038-inside/pass.md`);
    await dialog.getByRole("button", { name: "Start pass", exact: true }).click();

    // Filing lists passes/ afresh, reads the project again, and takes 039.
    await expect(page).toHaveURL(/#\/pass\/039$/);
    await expect(reloaded(page)).toBeVisible();
    const after = await hostFiles(page);
    expect(after[`${PASSES}038-outside/pass.md`]).toBe(outside);
    expect(after[`${PASSES}039-inside/pass.md`]).toContain('id: "039"');
    expect(Object.keys(after)).not.toContain(`${PASSES}038-inside/pass.md`);
  });

  test("counts a defect filed outside the app after it read the project", async ({ page }) => {
    await page.goto("./");
    const files = referenceSlice();
    await openFiles(page, files, "outside-defect");
    const template = files[`${DEFECTS}D-042.md`] ?? "";
    const outside = template.replace(/^id: D-042$/m, "id: D-043").replace(/^title: .*$/m, "title: Filed outside");
    await putFile(page, `${DEFECTS}D-043.md`, outside);

    const dialog = await newDefect(page);
    await dialog.getByLabel("Title", { exact: true }).fill("Filed in the app");
    await dialog.getByLabel("Class", { exact: true }).selectOption("unseen");
    await dialog.getByLabel("Severity", { exact: true }).selectOption("polish");
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText(`${DEFECTS}D-043.md`);
    await dialog.getByRole("button", { name: "File defect", exact: true }).click();

    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Filed D-044." })).toBeVisible();
    await expect(reloaded(page)).toBeVisible();
    const after = await hostFiles(page);
    expect(after[`${DEFECTS}D-043.md`]).toBe(outside);
    expect(after[`${DEFECTS}D-044.md`]).toContain("title: Filed in the app");
  });
});
