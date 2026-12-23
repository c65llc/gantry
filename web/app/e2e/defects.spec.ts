// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The defects board: one column per status in the schema's order, the
// platform, class and severity filters, and those filters held in the
// URL's query, both ways.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openExample, openFiles } from "./helpers.ts";
import { withDefects } from "./fixtures/defects.ts";
import { expect, test } from "./test.ts";

async function openBoard(page: Page) {
  await page.goto("./");
  await openFiles(page, withDefects(), "board");
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Defects" })).toBeVisible();
}

/** column is the board's column for status, by its heading. */
function column(page: Page, status: string) {
  return page.getByRole("region", { name: new RegExp(`^${status}\\b`, "i") });
}

/** cards is the IDs of the cards in a column, in order. */
async function cards(page: Page, status: string): Promise<string[]> {
  return (await column(page, status).getByRole("article").locator(".defect-card__id").allTextContents()).map((t) => t.trim());
}

test.describe("Defects board", () => {
  test("has a column per status, in the schema's order, each card in its own", async ({ page }) => {
    await openBoard(page);
    const headings = await page.locator(".defects__column h2").allTextContents();
    expect(headings.map((h) => h.replace(/\s+/g, " ").trim())).toEqual(["Open 1", "Fixed 1", "Closed 1", "Won't fix 1"]);
    expect(await cards(page, "Open")).toEqual(["D-043"]);
    expect(await cards(page, "Fixed")).toEqual(["D-044"]);
    expect(await cards(page, "Closed")).toEqual(["D-042"]);
    expect(await cards(page, "Won't fix")).toEqual(["D-045"]);
    const card = column(page, "Open").getByRole("article", { name: /D-043/ });
    await expect(card).toContainText("The tab bar's New button has no label");
    await expect(card).toContainText("polish");
    await expect(card).toContainText("unruled");
    await expect(card.getByRole("link", { name: "mobile-tab-bar" })).toHaveAttribute("href", "#/ruling/mobile-tab-bar");
    await expect(column(page, "Won't fix")).toContainText("nothing in the app can stop it");
    await expectNoAxeViolations(page);
  });

  test("opens in a grouped list and can switch to the board", async ({ page }) => {
    await openBoard(page);
    const list = page.getByRole("button", { name: "List", exact: true });
    const board = page.getByRole("button", { name: "Board", exact: true });
    await expect(list).toHaveAttribute("aria-pressed", "true");
    await board.click();
    await expect(board).toHaveAttribute("aria-pressed", "true");
    await expect(column(page, "Won't fix").getByRole("article", { name: /D-045/ })).toBeVisible();
    await list.click();
    await expect(list).toHaveAttribute("aria-pressed", "true");
  });

  test("filters by platform, class and severity, and keeps them in the URL", async ({ page }) => {
    await openBoard(page);
    const filters = page.getByRole("group", { name: "Filter defects" });
    await filters.getByRole("group", { name: "Platform" }).getByRole("button", { name: /^iOS\b/ }).click();
    await expect(page).toHaveURL(/#\/defects\?platform=ios$/);
    expect(await cards(page, "Open")).toEqual(["D-043"]);
    expect(await cards(page, "Closed")).toEqual(["D-042"]);
    expect(await cards(page, "Fixed")).toEqual([]);
    await expect(page.locator(".defects__count")).toHaveText("2 of 4 defects");

    await filters.getByRole("group", { name: "Class" }).getByRole("button", { name: /^unseen\b/ }).click();
    await expect(page).toHaveURL(/#\/defects\?platform=ios&class=unseen$/);
    expect(await cards(page, "Open")).toEqual([]);
    expect(await cards(page, "Closed")).toEqual(["D-042"]);

    await filters.getByRole("group", { name: "Platform" }).getByRole("button", { name: /^All / }).click();
    await filters.getByRole("group", { name: "Class" }).getByRole("button", { name: /^All / }).click();
    await filters.getByRole("group", { name: "Severity" }).getByRole("button", { name: /^blocking\b/ }).click();
    await expect(page).toHaveURL(/#\/defects\?severity=blocking$/);
    expect(await cards(page, "Fixed")).toEqual(["D-044"]);
    expect(await cards(page, "Closed")).toEqual(["D-042"]);
    expect(await cards(page, "Open")).toEqual([]);
    await expectNoAxeViolations(page);
  });

  test("reads the filters from the URL", async ({ page }) => {
    await openBoard(page);
    await page.evaluate(() => {
      location.hash = "#/defects?platform=android&class=unread&severity=future";
    });
    const filters = page.getByRole("group", { name: "Filter defects" });
    await expect(filters.getByRole("group", { name: "Platform" }).getByRole("button", { name: /^Android\b/ })).toHaveAttribute("aria-pressed", "true");
    await expect(filters.getByRole("group", { name: "Class" }).getByRole("button", { name: /^unread\b/ })).toHaveAttribute("aria-pressed", "true");
    await expect(filters.getByRole("group", { name: "Severity" }).getByRole("button", { name: /^future\b/ })).toHaveAttribute("aria-pressed", "true");
    expect(await cards(page, "Won't fix")).toEqual(["D-045"]);
    await expect(page.locator(".defects__count")).toHaveText("1 of 4 defects");
    // Back to the unfiltered board, as history has it.
    await page.goBack();
    await expect(page).toHaveURL(/#\/defects$/);
    await expect(page.locator(".defects__count")).toHaveText("4 of 4 defects");
  });

  test("says why a defect will not be fixed, and opens it again", async ({ page }) => {
    await openBoard(page);
    await page.getByRole("button", { name: "D-043", exact: true }).click();
    const record = page.getByRole("region", { name: "Defect", exact: true });
    await record.getByRole("button", { name: "Won't fix…" }).click();
    const why = record.getByLabel("Why it will not be fixed");
    await expect(why).toBeFocused();
    const mark = record.getByRole("button", { name: "Mark as won't fix" });
    await expect(mark).toBeDisabled();
    await why.fill("The bar goes away in the next version.");
    await expectNoAxeViolations(page);
    await mark.click();
    await expect(page.getByRole("status").filter({ hasText: "Marked D-043 as won't fix." })).toBeVisible();
    const file = "docs/design/defects/D-043.md";
    expect((await hostFiles(page))[file]).toMatch(/status: wontfix[\s\S]*The bar goes away in the next version\./);
    await record.getByRole("button", { name: "Open again" }).click();
    await expect.poll(async () => (await hostFiles(page))[file]).toContain("status: open");
    expect((await hostFiles(page))[file]).not.toContain("wontfixReason");
  });

  test("axe passes in dark too, and a close dialog opens and shuts by keyboard", async ({ page }) => {
    await openBoard(page);
    // Reduced motion first, and on its own: WebKit starts a transition from the

    // style before a change, so a button flipped to dark in the same step as

    // motion is turned off still eases its background, and axe reads it part way.

    await page.emulateMedia({ reducedMotion: "reduce" });

    await page.emulateMedia({ colorScheme: "dark" });
    await expectNoAxeViolations(page);
    const button = page.getByRole("button", { name: "Close D-043" });
    await button.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Close D-043" });
    await expect(dialog).toBeVisible();
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(button).toBeFocused();
  });

  test("?focus=<id> scrolls that card into view and focuses it; an unknown one does nothing", async ({ page }) => {
    await openBoard(page);
    await page.evaluate(() => (location.hash = "#/defects?focus=D-045"));
    const card = page.getByRole("article", { name: /D-045/ });
    await expect(card).toBeFocused();
    await expect(card).toBeInViewport();
    await page.evaluate(() => (location.hash = "#/defects?focus=D-999"));
    await expect(page.getByRole("heading", { level: 1, name: "Defects" })).toBeVisible();
    await expect(page.locator(".defects__count")).toHaveText("4 of 4 defects");
  });
});

test("a defect's account is read, changed and marked as fixed in the Inspector", async ({ page }) => {
  await openExample(page);
  await page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Defects" }).click();
  const inspector = page.getByRole("region", { name: "Inspector" });
  const card = page.locator("[data-defect='D-042']");
  await card.getByRole("button", { name: "D-042", exact: true }).click();
  await expect(inspector.getByRole("heading", { name: "What is wrong" })).toBeVisible();
  await inspector.getByRole("button", { name: "Edit defect" }).click();
  const dialog = page.getByRole("dialog", { name: "Edit D-042" });
  await expect(dialog.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await dialog.getByLabel("What is wrong").fill("The bar covers the last row.");
  await expectNoAxeViolations(page);
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved D-042.")).toBeVisible();
  await expect(inspector.getByText("The bar covers the last row.")).toBeVisible();
  await expect(card.getByText("The bar covers the last row.")).toBeVisible();
  await inspector.getByRole("button", { name: /Open again|Mark as fixed/ }).click();
  await expect(page.getByText(/Marked D-042 as fixed|Opened D-042 again/)).toBeVisible();
});
