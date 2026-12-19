// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Project → Run Sweep…, Run Doctor…, Pull Evidence…, Verify Evidence… and the base runs in
// the desktop app: the real tauri host over the e2e hook's stand-in for
// Rust (src/e2e-tauri.ts), which stands in for Rust's confirmation and the
// CLI it carries: doctor passes, sweep fails a gate, evidence pull is
// declined. The browser app offers none of them.

import type { Locator, Page } from "@playwright/test";

import { cspViolations, expectNoAxeViolations, openExample } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

type HookWindow = { __gantryE2E: { openDesktop(files: Record<string, string>, name: string, commit: string): Promise<void>; open(files: Record<string, string>, name: string): Promise<void> } };

async function openDesktop(page: Page, files: Record<string, string> = referenceSlice()): Promise<void> {
  await page.goto("./");
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  await page.evaluate((files) => (globalThis as unknown as HookWindow).__gantryE2E.openDesktop(files, "reference-slice", "0123456789abcdef0123456789abcdef01234567"), files);
}

async function projectMenu(page: Page): Promise<Locator> {
  await page.getByRole("banner").getByRole("button", { name: /^reference-slice/ }).click();
  return page.getByRole("menu", { name: "Project reference-slice" });
}

async function run(page: Page, item: string): Promise<void> {
  await (await projectMenu(page)).getByRole("menuitem", { name: item }).click();
}

test.describe("CLI runs in the desktop app", () => {
  test("Escape dismisses the project menu even before focus leaves its trigger", async ({ page }) => {
    await openDesktop(page);
    const trigger = page.getByRole("banner").getByRole("button", { name: /^reference-slice/ });
    const menu = await projectMenu(page);
    await expect(menu).toBeVisible();
    await trigger.focus();
    await expect(trigger).toBeFocused();
    await trigger.press("Escape");
    await expect(menu).toBeHidden();
    await expect(trigger).toBeFocused();
    await run(page, "Run Doctor…");
    const dialog = page.getByRole("dialog", { name: "Run Doctor" });
    await expect(dialog.getByRole("status")).toHaveText("gantry doctor finished.");
  });

  test("Run Doctor… shows what the CLI printed and that it finished", async ({ page }) => {
    const csp = cspViolations(page);
    await openDesktop(page);
    const menu = await projectMenu(page);
    const names = (await menu.getByRole("menuitem").allInnerTexts()).map((t) => t.trim());
    for (const name of ["Run Sweep…", "Run Doctor…", "Pull Evidence…", "Verify Evidence…"]) expect(names).toContain(name);
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    await run(page, "Run Doctor…");
    const dialog = page.getByRole("dialog", { name: "Run Doctor" });
    await expect(dialog.getByRole("status")).toHaveText("gantry doctor finished.");
    await expect(dialog.getByLabel("Output")).toHaveText("gantry.yaml: ok");
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Close" }).click();
    await expect(dialog).toBeHidden();
    expect(csp).toEqual([]);
  });

  test("Run Sweep… says a failed run's exit code and shows both streams", async ({ page }) => {
    await openDesktop(page);
    await run(page, "Run Sweep…");
    const dialog = page.getByRole("dialog", { name: "Run Sweep" });
    await expect(dialog.getByRole("status")).toContainText("gantry sweep ended with exit code 1");
    await expect(dialog.getByLabel("Output")).toHaveText("gate web-build: fail\n\n1 gate failed");
  });

  test("a run declined in Rust's dialog shows nothing", async ({ page }) => {
    await openDesktop(page);
    await run(page, "Pull Evidence…");
    await expect(page.getByRole("dialog", { name: "Pull Evidence" })).toBeHidden();
  });

  test("the run's dialog closes when another project opens", async ({ page }) => {
    await openDesktop(page);
    await run(page, "Run Doctor…");
    const dialog = page.getByRole("dialog", { name: "Run Doctor" });
    await expect(dialog).toBeVisible();
    await page.evaluate((files) => (globalThis as unknown as HookWindow).__gantryE2E.open(files, "other"), referenceSlice());
    await expect(dialog).toBeHidden();
  });

  test("the base runs wait for gantry.yaml to extend a base, then run like the others", async ({ page }) => {
    await openDesktop(page);
    let menu = await projectMenu(page);
    // The toolbar's menu leaves out what is disabled (the native menu greys it).
    for (const name of ["Base Status…", "Check Base for Updates…", "Vendor Base…", "Update Base…"]) await expect(menu.getByRole("menuitem", { name })).toHaveCount(0);
    await page.keyboard.press("Escape");
    const files = referenceSlice();
    files["gantry.yaml"] = `${files["gantry.yaml"] ?? ""}extends:\n  name: house\n  repo: https://example.test/house.git\n  commit: 0123456789abcdef0123456789abcdef01234567\n`;
    await openDesktop(page, files);
    menu = await projectMenu(page);
    await expect(menu.getByRole("menuitem", { name: "Update Base…" })).toBeVisible();
    await menu.getByRole("menuitem", { name: "Base Status…" }).click();
    const dialog = page.getByRole("dialog", { name: "Base Status" });
    await expect(dialog.getByRole("status")).toHaveText("gantry extends status finished.");
  });

  test("the browser app offers no CLI runs", async ({ page }) => {
    await openExample(page);
    await page.getByRole("banner").getByRole("button", { name: /^reference-slice/ }).click();
    const names = await page.getByRole("menu", { name: "Project reference-slice" }).getByRole("menuitem").allInnerTexts();
    expect(names.join("\n")).not.toMatch(/Run Sweep|Run Doctor|Pull Evidence|Verify Evidence|Base Status|Update Base/);
  });
});
