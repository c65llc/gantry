// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { cspViolations, expectNoAxeViolations, lintPill } from "./helpers.ts";
import { expect, test } from "./test.ts";

test.describe("Open a project", () => {
  test("shows the open screen, and axe finds nothing", async ({ page }) => {
    await page.goto("./");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
    await expect(page.getByRole("button", { name: "Open Example Project" })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  test("the dark theme passes axe too", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto("./");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  test("a drag over the page's children keeps the drop highlight until it leaves the page", async ({ page }) => {
    await page.goto("./");
    const main = page.locator("main.start");
    const heading = page.getByRole("heading", { level: 1 });
    await main.dispatchEvent("dragenter");
    await main.dispatchEvent("dragover");
    await expect(main).toHaveClass(/start--dragging/);
    // Moving onto a child: the child's dragenter comes before main's dragleave.
    await heading.dispatchEvent("dragenter");
    await main.dispatchEvent("dragleave");
    await expect(main).toHaveClass(/start--dragging/);
    await heading.dispatchEvent("dragleave"); // and off the page
    await expect(main).not.toHaveClass(/start--dragging/);
  });

  test("offers editing in place only where showDirectoryPicker exists", async ({ page, browserName }) => {
    await page.goto("./");
    const inPlace = page.getByRole("button", { name: "Open Folder…" });
    const viewOnly = page.getByRole("button", { name: "Open Folder (View Only)…" });
    if (browserName === "chromium") {
      await expect(inPlace).toBeVisible();
      await expect(viewOnly).toHaveCount(0);
    } else {
      await expect(viewOnly).toBeVisible();
      await expect(inPlace).toHaveCount(0);
    }
  });

  test("the capability copy follows feature detection, not the user agent", async ({ page }) => {
    await page.addInitScript(() => {
      // As a Chromium without the API (or a policy that removed it) would be.
      delete (window as unknown as Record<string, unknown>)["showDirectoryPicker"];
    });
    await page.goto("./");
    await expect(page.getByRole("button", { name: "Open Folder (View Only)…" })).toBeVisible();
    await expect(page.getByText("This browser opens projects view only")).toBeVisible();
  });

  test("Open Example Project opens reference-slice with 0 errors, under the CSP", async ({ page }) => {
    const csp = cspViolations(page);
    await page.goto("./");
    await page.getByRole("button", { name: "Open Example Project" }).click();
    await expect(page).toHaveURL(/#\/ledger$/);
    await expect(page.getByRole("banner")).toContainText("reference-slice");
    await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ledger");
    await expect(page.getByRole("main").getByRole("table", { name: "Rulings" })).toBeVisible();
    await expectNoAxeViolations(page);
    expect(csp).toEqual([]);
  });

  test("every route has a page, the lint panel names the skipped history rules, and Home goes back", async ({ page }) => {
    await page.goto("./");
    await page.getByRole("button", { name: "Open Example Project" }).click();
    await expect(lintPill(page, /0 errors/)).toBeVisible({ timeout: 30_000 });
    for (const [hash, heading] of [
      ["#/ledger", "Ledger"],
      ["#/ruling/naming-labels", "Naming labels naming-labels"],
      ["#/defects", "Defects"],
      ["#/pass/037-editor-iphone", "Pass 037-editor-iphone"],
      ["#/compare", "Compare"],
      ["#/lint", "Problems"],
      ["#/nowhere", "Not found"],
    ] as const) {
      // A hash change, not a load: the open project lives in this page.
      await page.evaluate((h) => {
        location.hash = h;
      }, hash);
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(heading);
    }
    // The header's lint pill leads to the lint panel.
    await page.evaluate(() => {
      location.hash = "#/ledger";
    });
    await lintPill(page, /0 errors/).click();
    await expect(page).toHaveURL(/#\/lint$/);
    await expect(page.getByRole("main")).toContainText("No findings from the checks that ran.");
    const skipped = page.getByRole("region", { name: "Skipped (needs git)" });
    await expect(skipped).toContainText("ruling-edited-without-amendment");
    await expect(skipped).toContainText("defect-id-collision");
    await expectNoAxeViolations(page);
    await page.getByRole("button", { name: /^reference-slice/ }).click();
    await page.getByRole("menuitem", { name: "Close Project" }).click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  });

  test("works by keyboard: Open Example Project is reachable with Tab and opens with Enter", async ({ page, browserName }) => {
    // Safari's Tab skips buttons unless the user turns on "Press Tab to
    // highlight each item"; Option-Tab is its key for every control.
    const tab = browserName === "webkit" ? "Alt+Tab" : "Tab";
    await page.goto("./");
    const example = page.getByRole("button", { name: "Open Example Project" });
    for (let i = 0; i < 10 && !(await example.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press(tab);
    }
    await expect(example).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/#\/ledger$/);
  });
});
