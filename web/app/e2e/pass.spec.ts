// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The pass view: its front matter and account, and a grid of the pass's
// frames grouped by platform, then appearance, then app, and only this
// pass's. The command that adds evidence is shown, with a Copy button.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, openFiles } from "./helpers.ts";
import { withPassFrames } from "./fixtures/pass-frames.ts";
import { expect, test } from "./test.ts";

async function openPass(page: Page, id = "037") {
  await page.goto("./");
  await openFiles(page, withPassFrames(), "pass");
  await page.getByRole("link", { name: "Ledger" }).first().click();
  await page.getByRole("region", { name: "Passes" }).getByRole("link", { name: new RegExp(`^${id}\\b`) }).click();
}

/** ids are the frame IDs shown in a list of frames. */
async function ids(page: Page, name: string): Promise<string[]> {
  const list = page.getByRole("list", { name });
  await expect(list).toBeVisible();
  return (await list.locator(".frame__id").allTextContents()).map((t) => t.trim());
}

test.describe("Pass view", () => {
  test("opens review passes from top-level project navigation", async ({ page }) => {
    await page.goto("./");
    await openFiles(page, withPassFrames(), "passes");
    const passes = page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Passes", exact: true });
    await passes.click();
    const main = page.getByRole("main");
    await expect(main.getByRole("heading", { name: "Passes", exact: true })).toBeVisible();
    await main.getByRole("link", { name: /^037\b/ }).click();
    await expect(passes).toHaveAttribute("aria-current", "page");
  });

  test("shows the front matter, the account, its rulings and defects", async ({ page }) => {
    await openPass(page);
    await expect(page.getByRole("heading", { level: 1, name: /Editor on iPhone/ })).toBeVisible();
    await expect(page).toHaveURL(/#\/pass\/037$/);
    const facts = page.locator(".pass__facts");
    await expect(facts).toContainText("landed");
    await expect(facts).toContainText("2026-09-15");
    await expect(facts).toContainText("edit");
    await expect(page.getByRole("region", { name: "Account" })).toContainText("A review of the editor on a small iPhone");
    await expect(page.getByRole("region", { name: "Rulings" }).getByRole("link", { name: /mobile-tab-bar/ })).toHaveAttribute(
      "href",
      "#/ruling/mobile-tab-bar",
    );
    await expect(page.getByRole("region", { name: "Defects" }).getByRole("link", { name: /D-042/ })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  test("groups the frames by platform, then appearance, then app, and only this pass's", async ({ page }) => {
    await openPass(page);
    const grid = page.getByRole("region", { name: "Frames" });
    // Platforms in the project's order (web, macos, ios); not tvos or others, which have no frame.
    await expect(grid.locator("h3")).toHaveText(["Web", "macOS", "iOS"]);
    // iOS: light then dark; within light, apps by name.
    const ios = grid.getByRole("region", { name: "iOS", exact: true });
    await expect(ios.locator("h4")).toHaveText(["light", "dark"]);
    await expect(ios.locator("h5")).toHaveText(["edit", "tasks", "edit"]);
    expect(await ids(page, "Frames: iOS, light, edit")).toEqual(["f-ios-light-edit"]);
    expect(await ids(page, "Frames: iOS, light, tasks")).toEqual(["f-ios-light-tasks"]);
    expect(await ids(page, "Frames: iOS, dark, edit")).toEqual(["f-ios-dark-edit"]);
    expect(await ids(page, "Frames: macOS, light, no app")).toEqual(["f-macos-light"]);
    expect(await ids(page, "Frames: Web, dark, edit")).toEqual(["f-web-dark-edit"]);
    await expect(grid.locator(".frame__id", { hasText: "f-later-ios" })).toHaveCount(0);
    await expect(grid.locator(".frame")).toHaveCount(5);
  });

  test("a design frame appears beside captures with its pinned Figma provenance and defect citation", async ({ page }) => {
    const files = withPassFrames();
    files["docs/design/evidence/manifest.yaml"] +=
      `  - id: f-design\n    sha256: "${"a".repeat(64)}"\n    bytes: 2048\n    mime: image/png\n` +
      `    pass: "037"\n    appearance: dark\n    source: figma\n    figma: {file: DesignKey, node: "1:2", version: "rev-123", scale: 2}\n`;
    const defect = "docs/design/defects/D-042.md";
    const defectSource = files[defect];
    if (defectSource === undefined) throw new Error("Expected reference defect fixture");
    files[defect] = defectSource.replace("status: closed\n", "status: closed\nframes: [f-design, f-ios-dark-edit]\n");
    await page.goto("./");
    await openFiles(page, files, "design-evidence");
    await page.evaluate(() => (location.hash = "#/pass/037"));
    const group = page.getByRole("region", { name: "Figma design", exact: true });
    await expect(group.getByText("Figma design / dark")).toBeVisible();
    await group.getByRole("button", { name: /Open f-design full size/ }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("@figma:DesignKey/1:2");
    await expect(dialog).toContainText("rev-123");
    await expect(dialog).toContainText("2×");
    await dialog.getByRole("button", { name: "Close" }).click();
    await page.evaluate(() => (location.hash = "#/ruling/mobile-tab-bar"));
    await expect(page.getByRole("region", { name: "Figma design evidence" }).getByText("Figma design / dark")).toBeVisible();
    await page.evaluate(() => (location.hash = "#/defects"));
    const card = page.getByRole("article", { name: /D-042/ });
    await card.getByRole("link", { name: /f-design/ }).click();
    await expect(page).toHaveURL(/compare\?a=f-design/);
    await page.getByLabel("Frame B").selectOption("f-ios-dark-edit");
    await expect(page.getByRole("main")).toContainText("Figma design / dark");
    await expect(page.getByRole("main")).toContainText("ios / dark");
    await expectNoAxeViolations(page);
  });

  test("a pass with no frame says so, and another pass shows its own", async ({ page }) => {
    await openPass(page, "038");
    await expect(page.getByRole("heading", { level: 1, name: /A later look/ })).toBeVisible();
    const grid = page.getByRole("region", { name: "Frames" });
    await expect(grid.locator(".frame")).toHaveCount(1);
    await expect(grid.locator(".frame__id")).toHaveText("f-later-ios");
  });

  test("shows the command that adds evidence, with a Copy button", async ({ page, browserName, context }) => {
    if (browserName === "chromium") await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await openPass(page);
    await expect(page.locator(".pass__command code")).toHaveText(/^gantry evidence add --pass 037 --platform \w+ --appearance \w+ screenshot\.png$/);
    await page.getByRole("button", { name: "Copy the command" }).click();
    await expect(page.locator(".pass__copied")).toHaveText(/Copied\.|the command is selected/);
    if (browserName === "chromium") {
      expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^gantry evidence add --pass 037 --platform /);
    }
  });

  test("a pass the project does not hold is said, not a crash", async ({ page }) => {
    await openPass(page);
    await page.evaluate(() => (location.hash = "#/pass/999"));
    await expect(page.getByText("This project has no pass 999.")).toBeVisible();
  });
});
