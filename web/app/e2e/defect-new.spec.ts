// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// File a defect through the form: the file the app writes equals the one
// `gantry new defect` writes for the same input
// (test/fixtures/defect-new-golden.json, which internal/cli's
// TestAppNewDefectGolden generates and checks).

import { readFileSync } from "node:fs";

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

interface Golden {
  manifest: Record<string, string>;
  op: { title: string; class: string; severity: string; rulings: string[]; platforms: string[]; apps: string[]; frames: string[] };
  file: string;
  want: string;
}

const golden = JSON.parse(readFileSync(new URL("../test/fixtures/defect-new-golden.json", import.meta.url), "utf8")) as Golden;

async function openForm(page: Page) {
  await page.goto("./");
  await openFiles(page, { ...referenceSlice(), ...golden.manifest }, "new-defect");
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  await page.getByRole("button", { name: "New defect" }).click();
  return page.getByRole("dialog", { name: "New defect" });
}

test.describe("New defect", () => {
  test("writes what gantry new defect writes", async ({ page }) => {
    const dialog = await openForm(page);
    const { op } = golden;
    await expect(dialog.getByLabel("Title", { exact: true })).toBeFocused();
    await dialog.getByLabel("Title", { exact: true }).fill(op.title);
    await dialog.getByLabel("Class", { exact: true }).selectOption(op.class);
    await dialog.getByLabel("Severity", { exact: true }).selectOption(op.severity);
    for (const [group, values] of [
      ["Rulings", op.rulings],
      ["Platforms", op.platforms],
      ["Apps", op.apps],
      ["Frames", op.frames],
    ] as const) {
      for (const v of values) await dialog.getByRole("group", { name: group }).getByRole("checkbox", { name: new RegExp(`\\b${v}\\b`, "i") }).check();
    }

    const preview = dialog.getByRole("region", { name: "Preview" });
    await expect(preview).toContainText(golden.file);
    await expect(preview).toContainText(`+title: ${op.title}`);
    await expectNoAxeViolations(page);

    const save = dialog.getByRole("button", { name: "File defect" });
    await expect(save).toBeEnabled();
    await save.click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Filed D-043." })).toBeVisible();
    await expect(page.getByRole("button", { name: "New defect" })).toBeFocused();
    await expect(page.locator('[data-defect="D-043"]')).toHaveAttribute("data-selected", "");

    const files = await hostFiles(page);
    expect(files[golden.file]).toBe(golden.want);
    await expect(page.getByRole("region", { name: /^Open\b/ }).getByRole("article", { name: /D-043/ })).toContainText(op.title);
  });

  test("Escape keeps what was typed, and Cancel drops it", async ({ page }) => {
    const dialog = await openForm(page);
    // What the form still needs is said beside its button, from the start.
    await expect(dialog.getByText("Give it a title before filing.")).toBeInViewport();
    await dialog.getByLabel("Title", { exact: true }).fill("Half a defect");
    await expect(dialog.getByText("Choose a class and severity before filing.")).toBeInViewport();
    await dialog.getByRole("group", { name: "Platforms" }).getByRole("checkbox").first().check();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "What you typed is kept" })).toBeVisible();

    const open = page.getByRole("button", { name: /^New defect/ });
    await expect(open).toHaveText("New defect · not saved");
    await expect(open).toBeFocused();
    await open.click();
    await expect(dialog.getByLabel("Title", { exact: true })).toHaveValue("Half a defect");
    await expect(dialog.getByRole("group", { name: "Platforms" }).getByRole("checkbox").first()).toBeChecked();

    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(open).toHaveText("New defect");
    await open.click();
    await expect(dialog.getByLabel("Title", { exact: true })).toHaveValue("");
  });

  test("requires class and severity and previews the whole project's lint findings", async ({ page }) => {
    const dialog = await openForm(page);
    await dialog.getByLabel("Title", { exact: true }).fill(golden.op.title);
    await expect(dialog.getByLabel("Class", { exact: true })).toHaveAttribute("aria-invalid", "true");
    await expect(dialog.getByLabel("Severity", { exact: true })).toHaveAttribute("aria-invalid", "true");
    await expect(dialog.getByRole("button", { name: "File defect" })).toBeDisabled();
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText("defect-ruling-missing");
    await expect(dialog.getByRole("region", { name: "Preview" })).toContainText("Also refreshes");
  });

  test("a defect with no title is refused, and nothing is written", async ({ page }) => {
    const dialog = await openForm(page);
    const before = await hostFiles(page);
    await dialog.getByLabel("Severity", { exact: true }).selectOption("polish");
    await expect(dialog.getByRole("alert")).toContainText("A defect needs a title");
    await expect(dialog.getByRole("button", { name: "File defect" })).toBeDisabled();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    expect(await hostFiles(page)).toEqual(before);
  });
});
