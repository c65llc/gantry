// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The window's chrome (web/app/src/components/AppShell.tsx), as the
// docs/design rulings chrome-* rule it: neutral and native, no colour
// accent, no footer, the brand on the start screen alone, the version in
// About. Each test is a ruling's assertion (gantry lint checks the titles).

import type { Locator, Page } from "@playwright/test";

import { expectNoAxeViolations, openExample } from "./helpers.ts";
import { expect, test } from "./test.ts";

/** isGrey says a colour ("r,g,b,a" from colourOf) has no hue: its channels differ by at most 2 (rounding). */
function isGrey(rgba: string): boolean {
  const [r = 0, g = 0, b = 0] = rgba.split(",").map(Number);
  return Math.max(r, g, b) - Math.min(r, g, b) <= 2;
}

const style = (el: Locator, prop: string) => el.evaluate((n, p) => getComputedStyle(n).getPropertyValue(p), prop);

/**
 * colourOf is el's computed colour property as sRGB "r,g,b,a": the browser
 * reports oklch() as written, so a canvas converts it.
 */
const colourOf = (el: Locator, prop: string) =>
  el.evaluate((n, p) => {
    const ctx = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    if (!ctx) throw new Error("no 2d canvas");
    ctx.fillStyle = getComputedStyle(n).getPropertyValue(p);
    ctx.fillRect(0, 0, 1, 1);
    return [...ctx.getImageData(0, 0, 1, 1).data].join(",");
  }, prop);

/** widthInFrame is the window's width as an animation frame sees it: by then that frame has evaluated the media queries. */
const widthInFrame = (page: Page) => page.evaluate(() => new Promise<number>((resolve) => requestAnimationFrame(() => resolve(innerWidth))));

/** projectMenu opens the toolbar's project menu, the open project's name. */
async function projectMenu(page: Page): Promise<Locator> {
  await page.getByRole("banner").getByRole("button", { name: /^reference-slice/ }).click();
  return page.getByRole("menu", { name: "Project reference-slice" });
}

/** filters is the Ledger's sidebar list of statuses and apps. */
const filters = (page: Page) => page.getByRole("complementary", { name: "Navigator" }).getByRole("group", { name: "Filter rulings" });

test("the chrome has no colour accent: the primary button, the selection and the focus ring are grey, light and dark", async ({ page }) => {
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
    await page.goto("./");
    const primary = page.locator(".start .button--primary");
    expect(isGrey(await colourOf(primary, "background-color"))).toBe(true);
    await primary.focus();
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Tab");
    expect(isGrey(await colourOf(primary, "outline-color"))).toBe(true);
    await page.getByRole("button", { name: "Open Example Project" }).click();
    await expect(page.getByRole("link", { name: /0 errors, 0 warnings/ })).toBeVisible({ timeout: 30_000 });
    const selected = filters(page).locator('[aria-pressed="true"]').first();
    await expect(selected).toBeVisible();
    expect(isGrey(await colourOf(selected, "background-color"))).toBe(true);
    const current = page.getByRole("navigation", { name: "Project" }).locator('[aria-current="page"]');
    expect(isGrey(await colourOf(current, "background-color"))).toBe(true);
    const row = page.locator(".ledger__row--selected > *").first();
    expect(isGrey(await colourOf(row, "background-color"))).toBe(true);
    // Links are told by their underline, not a colour.
    const link = page.getByRole("link", { name: "mobile-tab-bar", exact: true });
    expect(await style(link, "text-decoration-line")).toBe("underline");
    expect(isGrey(await colourOf(link, "color"))).toBe(true);
  }
});

test("the chrome uses the system's fonts and ships none", async ({ page }) => {
  const fonts: string[] = [];
  page.on("request", (r) => {
    if (r.resourceType() === "font" || /\.woff2?$/.test(r.url())) fonts.push(r.url());
  });
  await openExample(page);
  const family = await style(page.locator("body"), "font-family");
  expect(family).toMatch(/system-ui/);
  expect(family).not.toMatch(/Inter/);
  expect(fonts).toEqual([]);
});

test("the start screen alone shows the app's icon, name and tagline", async ({ page }) => {
  await page.goto("./");
  const start = page.getByRole("main");
  await expect(start.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  await expect(start.getByText("Design decisions and defects, as plain files.")).toBeVisible();
  await expect(start.locator("img.brand__icon")).toBeVisible();
  await page.getByRole("button", { name: "Open Example Project" }).click();
  await expect(page.getByRole("link", { name: /0 errors, 0 warnings/ })).toBeVisible({ timeout: 30_000 });
  // The project window: the toolbar leads with the project, never the app.
  const toolbar = page.getByRole("banner");
  await expect(toolbar).toContainText("reference-slice");
  await expect(toolbar).not.toContainText("Gantry");
  await expect(page.locator("img.brand__icon")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Gantry home" })).toHaveCount(0);
});

test("there is no footer: no version, docs or offline line in the window", async ({ page }) => {
  await page.goto("./");
  await expect(page.getByRole("contentinfo")).toHaveCount(0);
  await expect(page.locator("footer")).toHaveCount(0);
  await openExample(page);
  await expect(page.getByRole("contentinfo")).toHaveCount(0);
  await expect(page.locator("footer")).toHaveCount(0);
  // About (closed) holds the version; nothing shown does.
  expect(await page.locator("body").innerText()).not.toMatch(/\bv\d+\.\d+\.\d+|Version|works offline/i);
});

test("About, from the project menu, shows the version, the license and the docs and source", async ({ page }) => {
  await openExample(page);
  const menu = await projectMenu(page);
  await menu.getByRole("menuitem", { name: "About Gantry" }).click();
  const about = page.getByRole("dialog", { name: "Gantry" });
  await expect(about).toBeVisible();
  await expect(about).toContainText(/Version \S+/);
  await expect(about).toContainText("AGPL-3.0-only");
  await expect(about.getByRole("link", { name: "Documentation" })).toBeVisible();
  await expect(about.getByRole("link", { name: "Source code" })).toBeVisible();
  await expectNoAxeViolations(page);
  await about.getByRole("button", { name: "OK" }).click();
  await expect(about).toBeHidden();
});

test("the project menu has gantry init and new and the CLI's project commands: Format Files and Generate Pages", async ({ page, browserName }) => {
  await openExample(page);
  const menu = await projectMenu(page);
  const names = (await menu.getByRole("menuitem").allInnerTexts()).map((t) => t.replace(/\s+/g, " ").trim());
  // New Project… writes a folder, so it shows only where the browser can (Chromium's File System Access API).
  const creation = browserName === "chromium" ? ["New Project…"] : [];
  expect(names.slice(0, 6 + creation.length)).toEqual([...creation, "New Ruling…", "New Defect…", "New Pass…", "New Primer Line…", "Rename Primer Line…", "Open Folder…"]);
  for (const name of ["Format Files", "Generate Pages"]) expect(names).toContain(name);
  expect(names.at(-1)).toMatch(/^Close Project/);
  await expectNoAxeViolations(page);
});

test("New Ruling…, from the project menu, previews the proposed ruling and opens it once written", async ({ page }) => {
  await openExample(page);
  const menu = await projectMenu(page);
  await menu.getByRole("menuitem", { name: "New Ruling…" }).click();
  const dialog = page.getByRole("dialog", { name: "New ruling" });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel("ID").fill("menu-made-ruling");
  await dialog.getByLabel("Noun").fill("Menu-made ruling");
  await expectNoAxeViolations(page);
  await dialog.getByRole("button", { name: /Propose ruling|Queue ruling for download/ }).click();
  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(/#\/rulings?\/menu-made-ruling/);
});

test("Close Project, in the project menu, goes back to the start screen", async ({ page }) => {
  await openExample(page);
  const menu = await projectMenu(page);
  await expect(menu.getByRole("menuitem", { name: /Close Project/ })).toBeVisible();
  await menu.getByRole("menuitem", { name: /Close Project/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  await expect(page.getByRole("button", { name: "Open Example Project" })).toBeVisible();
});

test("the toolbar holds the project menu, the view switcher, problems and the pane toggles", async ({ page }) => {
  await openExample(page);
  const toolbar = page.getByRole("banner");
  await expect(toolbar.getByRole("button", { name: /^reference-slice/ })).toHaveAttribute("aria-haspopup", "menu");
  const views = toolbar.getByRole("navigation", { name: "Project" });
  await expect(views.getByRole("link")).toHaveText(["Ledger", "Defects", "Passes", "Compare"]);
  // Lint is no tab: the problems indicator opens it.
  const problems = toolbar.getByRole("link", { name: /^Lint: 0 errors, 0 warnings, 6 git checks skipped$/ });
  await expect(problems).toBeVisible();
  await problems.click();
  await expect(page).toHaveURL(/#\/lint$/);
  const inspector = toolbar.getByRole("button", { name: "Inspector" });
  await expect(inspector).toHaveAttribute("aria-pressed", /true|false/);
  await expectNoAxeViolations(page);
});

test("the sidebar is a source list: the view's navigator, its selected row grey, and it hides and shows", async ({ page }) => {
  await openExample(page);
  const sidebar = page.getByRole("complementary", { name: "Navigator" });
  const ruled = filters(page).getByRole("button", { name: /^Ruled\b/ });
  await ruled.click();
  await expect(ruled).toHaveAttribute("aria-pressed", "true");
  expect(isGrey(await colourOf(ruled, "background-color"))).toBe(true);
  expect(Math.round((await ruled.boundingBox())?.height ?? 0)).toBeGreaterThanOrEqual(24);
  const sidebarBg = await style(sidebar, "background-color");
  const main = await style(page.locator(".window-main"), "background-color");
  expect(sidebarBg).not.toBe(main);
  await sidebar.getByRole("button", { name: "Hide sidebar" }).click();
  await expect(sidebar).toBeHidden();
  await page.getByRole("button", { name: "Show sidebar" }).click();
  await expect(sidebar).toBeVisible();
});

test("the inspector is a form of right-aligned labels in the right pane", async ({ page }) => {
  await openExample(page);
  const pane = page.locator(".pane");
  await expect(pane).toBeVisible();
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).focus();
  const record = pane.getByRole("region", { name: "Ruling" });
  await expect(record).toBeVisible();
  await expect(record).toContainText("mobile-tab-bar");
  const label = record.locator("dt").first();
  expect(await style(label, "text-align")).toMatch(/right|end/);
});

test("controls are the system's: buttons, segmented controls, search fields and selects at the control heights", async ({ page }) => {
  await openExample(page);
  const height = async (el: Locator) => Math.round((await el.boundingBox())?.height ?? 0);
  // The segmented view switcher, the sidebar's search field and a dialog's selects share one height.
  const segmented = page.getByRole("navigation", { name: "Project" });
  expect(await height(segmented)).toBeGreaterThanOrEqual(22);
  expect(await height(segmented)).toBeLessThanOrEqual(30);
  const search = page.getByRole("searchbox", { name: "Search rulings" });
  expect(await height(search)).toBeGreaterThanOrEqual(22);
  expect(await height(search)).toBeLessThanOrEqual(30);
  await search.fill("mobile");
  await expect(page.locator(".ledger__count")).toHaveText("1 of 3 rulings");
  await search.fill("");
  await segmented.getByRole("link", { name: "Defects" }).click();
  // A button: neutral fill, a hairline, the control's radius; the one primary is neutral too.
  const button = page.getByRole("button", { name: "New defect" });
  expect(isGrey(await colourOf(button, "background-color"))).toBe(true);
  expect(Number.parseFloat(await style(button, "border-top-left-radius"))).toBeGreaterThan(0);
  await button.click();
  const select = page.getByRole("dialog").locator("select").first();
  expect(await height(select)).toBeGreaterThanOrEqual(22);
  expect(await height(select)).toBeLessThanOrEqual(30);
  expect(isGrey(await colourOf(select, "background-color"))).toBe(true);
});

test("the start screen's toolbar row is the window's ground, not a band, in dark as in light", async ({ page }) => {
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
    await page.goto("./");
    // Open Example Project, not Open Folder…: that is Open Folder (View Only)… where there is no showDirectoryPicker (WebKit).
    await expect(page.getByRole("button", { name: "Open Example Project" })).toBeVisible();
    expect(await style(page.locator(".window--start .window-toolbar"), "background-color")).toBe("rgba(0, 0, 0, 0)");
  }
});

test("after Close Project with the sidebar hidden, the start screen shows Recent, and on a narrow window shows it from the toolbar", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 700 });
  await openExample(page);
  await page.getByRole("complementary", { name: "Navigator" }).getByRole("button", { name: "Hide sidebar" }).click();
  const menu = await projectMenu(page);
  await menu.getByRole("menuitem", { name: /Close Project/ }).click();
  await expect(page.getByRole("button", { name: "Open Example Project" })).toBeVisible();
  // The hidden navigator was the project's: the start screen's sidebar, Recent, shows on a wide window.
  const recent = page.getByRole("complementary", { name: "Recent projects" });
  await expect(recent).toBeVisible();
  await expect(page.getByRole("button", { name: "Show sidebar" })).toHaveCount(0);
  // On a narrow window it starts hidden, as a project's does, and the toolbar shows and hides it.
  await page.setViewportSize({ width: 800, height: 700 });
  await expect(recent).toBeHidden();
  await page.getByRole("button", { name: "Show sidebar" }).click();
  await expect(recent).toBeVisible();
  await recent.getByRole("button", { name: "Hide sidebar" }).click();
  await expect(recent).toBeHidden();
  await expect(page.getByRole("button", { name: "Show sidebar" })).toBeVisible();
});

test("on a narrow window the sidebar starts hidden, so the project menu is not under it, and shows from the toolbar", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 700 });
  await openExample(page);
  const sidebar = page.getByRole("complementary", { name: "Navigator" });
  await expect(sidebar).toBeHidden();
  const menu = await projectMenu(page);
  await expect(menu).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Show sidebar" }).click();
  await expect(sidebar).toBeVisible();
  await page.setViewportSize({ width: 1280, height: 700 });
  await expect(sidebar).toBeVisible();
  // The page must render a frame at the wide size before narrowing again: media queries are
  // evaluated (and their change events fired) once a frame, so WebKit, which may render none
  // between the two resizes, never sees the window cross the breakpoint.
  await expect.poll(() => widthInFrame(page)).toBe(1280);
  await page.setViewportSize({ width: 800, height: 700 });
  await expect(sidebar).toBeHidden();
});
