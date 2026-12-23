// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The Ruling view on examples/reference-slice: the current answer, the
// cells, the assertions, the amendment timeline (newest first) and the
// defects that cite the ruling.

import type { Page } from "@playwright/test";

import { applyOps, expectNoAxeViolations, openExample, openFiles } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

async function openRuling(page: Page, id: string) {
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await page.getByRole("link", { name: id, exact: true }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(id);
}

test.describe("Ruling", () => {
  test("shows the example ruling's answer, cells, assertions, timeline and defects", async ({ page }) => {
    await openExample(page);
    await openRuling(page, "mobile-tab-bar");
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Mobile tab bar");

    const answer = page.getByRole("region", { name: "Current answer" });
    await expect(answer).toContainText("The bar is one row of destinations.");

    const cells = page.getByRole("table", { name: /Cells/ });
    await expect(cells.getByRole("row", { name: /^iOS\b/ })).toContainText("App-drawn capsule of five destinations");
    await expect(cells.getByRole("row", { name: /^Web\b/ })).toContainText("n/a: the phone-width web app");

    await expect(page.getByRole("region", { name: "Assertions" })).toContainText("TabBarIOSTests.testFiveDestinationsInOrder");

    const timeline = page.getByRole("list", { name: "Amendments, newest first" });
    const first = timeline.getByRole("listitem").first();
    await expect(first).toContainText("2026-09-15");
    await expect(first).toContainText("New is a prominent control to the right of the capsule.");
    await expect(first).toContainText("Replaces: nothing earlier on record");
    await expect(first).toContainText("Change: answer");
    await expect(first).toContainText("By: design");
    await expect(first.getByRole("link", { name: /037/ })).toHaveAttribute("href", "#/pass/037");

    const defects = page.getByRole("region", { name: "Defects citing this ruling" });
    await expect(defects.getByRole("link", { name: /D-042/ })).toBeVisible();

    // The example has no frames: the strip says what pass 037 lacks.
    const strip = page.getByRole("region", { name: "Evidence" });
    await expect(strip).toContainText("Pass 037 has no light capture.");
    await expect(strip).toContainText("Pass 037 has no dark capture.");
  });

  test("lists amendments newest first", async ({ page }) => {
    await page.goto("./");
    await openFiles(page, referenceSlice(), "variant");
    await expect(page.getByRole("heading", { level: 1, name: "Ledger" })).toBeVisible();
    expect(
      await applyOps(page, [
        { op: "amend", ruling: "mobile-tab-bar", summary: "A later word.", replaces: "none", date: "2026-10-01" },
      ]),
    ).toBe("saved");
    await openRuling(page, "mobile-tab-bar");
    // The timeline's own items, not the chips nested in them.
    const items = page.getByRole("list", { name: "Amendments, newest first" }).locator(":scope > li");
    await expect(items).toHaveCount(2);
    await expect(items.nth(0)).toContainText("2026-10-01");
    await expect(items.nth(1)).toContainText("2026-09-15");
  });

  test("says so for a ruling the project does not hold", async ({ page }) => {
    await openExample(page);
    await page.evaluate(() => (location.hash = "#/ruling/nope"));
    await expect(page.getByRole("heading", { level: 1 })).toContainText("nope");
    await expect(page.getByText("This project has no ruling nope.")).toBeVisible();
  });

  test("axe passes, light and dark", async ({ page }) => {
    await openExample(page);
    await openRuling(page, "mobile-tab-bar");
    await expectNoAxeViolations(page);
    // Reduced motion first, and on its own: WebKit starts a transition from the

    // style before a change, so a button flipped to dark in the same step as

    // motion is turned off still eases its background, and axe reads it part way.

    await page.emulateMedia({ reducedMotion: "reduce" });

    await page.emulateMedia({ colorScheme: "dark" });
    await expectNoAxeViolations(page);
    // The amend form and its preview, too.
    await page.getByRole("button", { name: "Amend this ruling" }).click();
    await page.getByLabel("Summary", { exact: true }).fill("A word.");
    await page.getByLabel("Replaces", { exact: true }).selectOption("none");
    await expect(page.getByRole("region", { name: "Preview" })).toContainText("+    summary: A word.");
    await expectNoAxeViolations(page);
  });

  test("keyboard alone reaches the amend form and saves", async ({ page }) => {
    await page.goto("./");
    await openFiles(page, referenceSlice(), "keys");
    await openRuling(page, "mobile-tab-bar");
    const toggle = page.getByRole("button", { name: "Amend this ruling" });
    await toggle.focus();
    await page.keyboard.press("Enter");
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await page.keyboard.press("Tab");
    await expect(page.getByLabel("Summary", { exact: true })).toBeFocused();
    await page.keyboard.type("Typed by keyboard.");
    await page.keyboard.press("Tab");
    await expect(page.getByLabel("Replaces", { exact: true })).toBeFocused();
    await page.getByLabel("Replaces", { exact: true }).selectOption("none");
    await expect(page.getByRole("region", { name: "Preview" })).toContainText("+    summary: Typed by keyboard.");
    await page.getByLabel("Summary", { exact: true }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("status").filter({ hasText: "Amendment saved." })).toBeVisible();
    await expect(toggle).toBeFocused();
  });
});
