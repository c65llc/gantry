// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// From frame to defect in one gesture: select a frame, "Disagrees with…",
// pick a ruling, save. The defect file carries the frame, its platform and
// app and the ruling, and the app lands on the defect, scrolled to and
// focused. Cancelling either dialog writes nothing.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles } from "./helpers.ts";
import { withPassFrames } from "./fixtures/pass-frames.ts";
import { expect, test } from "./test.ts";

async function openPass(page: Page) {
  await page.goto("./");
  await openFiles(page, withPassFrames(), "disagrees");
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await page.getByRole("region", { name: "Passes" }).getByRole("link", { name: /^037\b/ }).click();
  await expect(page.getByRole("heading", { level: 1, name: /Editor on iPhone/ })).toBeVisible();
}

test.describe("Disagrees with…", () => {
  test("a frame becomes a pre-filled defect, and the app lands on it", async ({ page }) => {
    await openPass(page);
    // Only a selected frame offers the action.
    await expect(page.getByRole("button", { name: /Disagrees with/ })).toHaveCount(0);
    await page.getByRole("button", { name: "Select f-ios-dark-edit" }).click();
    await expect(page.getByRole("button", { name: "Selected f-ios-dark-edit" })).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("button", { name: /Disagrees with/ }).click();

    // The picker: the pass's rulings first, then the other active ones.
    const picker = page.getByRole("dialog", { name: /f-ios-dark-edit disagrees with/ });
    await expect(picker.getByRole("region", { name: "Rulings of this pass" }).getByRole("button")).toHaveText([/mobile-tab-bar/]);
    const others = await picker.getByRole("region", { name: "Other rulings" }).getByRole("button").allTextContents();
    const idsOf = others.map((t) => t.trim().split(" ")[0]);
    expect(idsOf).toEqual(["editability", "naming-labels"]);
    await expectNoAxeViolations(page);
    await picker.getByRole("button", { name: /mobile-tab-bar/ }).click();

    // NewDefect, pre-filled.
    const form = page.getByRole("dialog", { name: "New defect" });
    await expect(form.getByLabel("Title", { exact: true })).toHaveValue("Mobile tab bar on ios (dark)");
    await expect(form.getByRole("group", { name: "Rulings" }).getByRole("checkbox", { name: /^mobile-tab-bar\b/ })).toBeChecked();
    await expect(form.getByRole("group", { name: "Platforms" }).getByRole("checkbox", { name: "ios" })).toBeChecked();
    await expect(form.getByRole("group", { name: "Apps" }).getByRole("checkbox", { name: "edit" })).toBeChecked();
    await expect(form.getByRole("group", { name: "Frames" }).getByRole("checkbox", { name: /^f-ios-dark-edit\b/ })).toBeChecked();
    await expect(form.getByRole("region", { name: "Preview" })).toContainText("D-043");
    await form.getByLabel("Class", { exact: true }).selectOption("unseen");
    await form.getByLabel("Severity", { exact: true }).selectOption("polish");
    await form.getByRole("button", { name: "File defect" }).click();

    // Saved, then on the defect.
    await expect(page).toHaveURL(/#\/defects\?focus=D-043$/);
    const card = page.getByRole("article", { name: /D-043/ });
    await expect(card).toBeFocused();
    await expect(card).toContainText("Mobile tab bar on ios (dark)");
    const files = await hostFiles(page);
    const file = files["docs/design/defects/D-043.md"] ?? "";
    for (const line of [
      "title: Mobile tab bar on ios (dark)",
      "platforms: [ios]",
      "apps: [edit]",
      "rulings: [mobile-tab-bar]",
      "frames: [f-ios-dark-edit]",
      "status: open",
    ]) {
      expect(file).toContain(`\n${line}\n`);
    }
  });

  test("a frame of no app pre-fills no app", async ({ page }) => {
    await openPass(page);
    await page.getByRole("button", { name: "Select f-macos-light" }).click();
    await page.getByRole("button", { name: /Disagrees with/ }).click();
    await page.getByRole("dialog", { name: /disagrees with/ }).getByRole("button", { name: /mobile-tab-bar/ }).click();
    const form = page.getByRole("dialog", { name: "New defect" });
    await expect(form.getByLabel("Title", { exact: true })).toHaveValue("Mobile tab bar on macos (light)");
    await expect(form.getByRole("group", { name: "Apps" }).getByRole("checkbox", { checked: true })).toHaveCount(0);
  });

  test("cancelling the picker or the form writes nothing and gives focus back", async ({ page }) => {
    await openPass(page);
    const before = await hostFiles(page);
    await page.getByRole("button", { name: "Select f-web-dark-edit" }).click();
    const open = page.getByRole("button", { name: /Disagrees with/ });
    await open.click();
    await expect(page.getByRole("dialog", { name: /disagrees with/ })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(open).toBeFocused();

    await open.click();
    await page.getByRole("dialog", { name: /disagrees with/ }).getByRole("button", { name: /naming-labels/ }).click();
    const form = page.getByRole("dialog", { name: "New defect" });
    const cancel = form.getByRole("button", { name: "Cancel" });
    await expect(form.getByLabel("Title", { exact: true })).toBeFocused();
    await expect(cancel).toBeInViewport({ ratio: 1 });
    await cancel.click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(open).toBeFocused();
    await expect(page).toHaveURL(/#\/pass\/037$/);
    expect(await hostFiles(page)).toEqual(before);
  });
});
