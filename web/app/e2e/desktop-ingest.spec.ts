// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Captures dropped onto the desktop app's window, recorded through the
// Ingest prompt. The PWA runs its desktop path here in a plain browser:
// the real tauri host, its guards and core.capture, over the e2e hook's
// stand-in for the Rust side (src/e2e-tauri.ts), which sends the
// capture-dropped event a drop makes. Two PNGs, built here, are dropped
// with a folder Rust refused; the manifest and blobs the app writes equal
// what `gantry evidence add` writes for the same inputs
// (test/fixtures/capture-golden-pngs.json, from internal/cli's
// TestAppCaptureGolden).

import { readFileSync } from "node:fs";

import type { Page } from "@playwright/test";

import { cspViolations, lintPill } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { png, storedPng } from "./fixtures/png.ts";
import { expect, test } from "./test.ts";

interface Golden {
  inputs: { name: string; data: string }[];
  options: { platform: string; appearance: string; pass: string; device: string; app: string; note: string };
  head: { commit: string };
  manifest: string;
  want: string;
  blobs: Record<string, string>;
  frames: string[];
  warnings: string[];
}

const golden = JSON.parse(readFileSync(new URL("../test/fixtures/capture-golden-pngs.json", import.meta.url), "utf8")) as Golden;

/** The warning the desktop app adds to every capture, as it runs no git (host/tauri.ts). */
const DIRTY_UNCHECKED = "uncommitted changes were not checked: the desktop app does not run git";

interface DesktopHook {
  openDesktop(files: Record<string, string>, name: string, commit: string, studio?: boolean): Promise<void>;
  desktopOpenScreen(): Promise<void>;
  desktopEmit(event: string, payload: unknown): void;
  desktopWrites(): { files: Record<string, string>; blobs: Record<string, string> } | null;
}

type HookWindow = { __gantryE2E: DesktopHook };

async function openDesktop(page: Page, studio = false): Promise<void> {
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  await page.evaluate(
    ([files, commit, showStudio]) => (globalThis as unknown as HookWindow).__gantryE2E.openDesktop(files, "reference-slice", commit, showStudio),
    [referenceSlice(), golden.head.commit, studio] as const,
  );
}

const emit = (page: Page, event: string, payload: unknown) =>
  page.evaluate(([e, p]) => (globalThis as unknown as HookWindow).__gantryE2E.desktopEmit(e, p), [event, payload] as const);

const writes = (page: Page) => page.evaluate(() => (globalThis as unknown as HookWindow).__gantryE2E.desktopWrites());

const b64 = (bytes: Uint8Array) => Buffer.from(bytes).toString("base64");

test("native controls use the studio's dark surfaces and text when the system appearance is light", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("./");
  await openDesktop(page, true);
  await expect(page.getByText("/Projects/reference-slice", { exact: true })).toBeVisible();
  const studio = page.locator(".window--studio");
  const studioBackground = await studio.evaluate(element => getComputedStyle(element).backgroundColor);
  await expect(studio.getByRole("banner")).toHaveCSS("background-color", studioBackground);

  const leakedAliases = await studio.evaluate(element => {
    const style = getComputedStyle(element);
    return Object.entries({
      "--button-plain-label": "--label-secondary",
      "--group-box-bg": "--bg-window",
      "--inspector-form-row-label": "--label-secondary",
      "--search-field-bg": "--fill-quiet",
      "--search-field-glyph": "--label-secondary",
      "--sidebar-heading": "--label-secondary",
      "--source-list-row-bg-selected": "--fill-selected",
      "--status-warn-text": "--suite-status-warn-text",
    }).filter(([alias, source]) => style.getPropertyValue(alias).trim() !== style.getPropertyValue(source).trim());
  });
  expect(leakedAliases).toEqual([]);
});

test("native Compare keeps capture dimensions visible when its toolbar wraps", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 860 });
  await page.goto("./");
  await openDesktop(page, true);
  await expect(page.getByText("/Projects/reference-slice", { exact: true })).toBeVisible();
  await emit(page, "capture-dropped", {
    files: [
      { name: "First comparison frame.png", base64: b64(png(1600, 1000, 0x40)) },
      { name: "Second comparison frame.png", base64: b64(png(1600, 1000, 0xc0)) },
    ],
    refused: [],
  });
  const prompt = page.getByRole("dialog", { name: "Record captures" });
  await prompt.getByLabel("Platform", { exact: true }).selectOption("macos");
  await prompt.getByLabel("Appearance", { exact: true }).selectOption("dark");
  await prompt.getByRole("button", { name: /^Record 2 captures/ }).click();
  await prompt.getByRole("button", { name: "Compare Now" }).click();

  const compare = page.getByRole("main");
  await expect(compare.getByRole("heading", { name: "Compare", level: 1 })).toBeVisible();
  const dimensions = compare.getByText("1600 × 1000 px", { exact: true });
  const workspace = page.locator(".window--studio .window-main");
  for (const viewport of [{ width: 1280, height: 860 }, { width: 960, height: 700 }]) {
    await page.setViewportSize(viewport);
    const workspaceBottom = await workspace.evaluate(element => element.getBoundingClientRect().bottom);
    for (const mode of ["Split wipe", "Onion skin", "Side by side"]) {
      await test.step(`${mode} in a ${viewport.width} × ${viewport.height} window`, async () => {
        await compare.getByRole("radio", { name: mode }).check();
        await expect(dimensions).toHaveCount(2);
        for (const caption of await dimensions.all()) {
          await expect(caption).toBeInViewport({ ratio: 1 });
          const captionBottom = await caption.evaluate(element => element.getBoundingClientRect().bottom);
          expect(captionBottom).toBeLessThanOrEqual(workspaceBottom);
        }
        const canvas = compare.locator(".compare__box").first();
        await expect(canvas).toBeInViewport({ ratio: 1 });
        expect((await canvas.boundingBox())?.height).toBeGreaterThan(viewport.height / 2);
      });
    }
    await compare.getByRole("radio", { name: "Pixel diff" }).check();
    await expect(compare.getByRole("status", { name: "Pixel difference" })).toBeInViewport({ ratio: 1 });
    const pixelCanvas = compare.getByLabel("Changed pixels highlighted in red");
    await expect(pixelCanvas).toBeInViewport({ ratio: 0.99 });
    const canvasBottom = await pixelCanvas.evaluate(element => element.getBoundingClientRect().bottom);
    expect(canvasBottom).toBeLessThanOrEqual(workspaceBottom + 1);
  }
});

test("two dropped PNGs are recorded as gantry evidence add records them, and a dropped folder is refused", async ({ page }) => {
  const csp = cspViolations(page);
  // The two PNGs, built here, are the golden's inputs.
  const pngs = [
    { name: "Sidebar.png", base64: b64(storedPng(3, 2, 0x40)) },
    { name: "Toolbar Overflow.png", base64: b64(storedPng(4, 3, 0xc0)) },
  ];
  expect(pngs.map((p) => ({ name: p.name, data: p.base64 }))).toEqual(golden.inputs);

  await page.goto("./");
  await openDesktop(page);
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await page.getByRole("button", { name: /^reference-slice/ }).click();
  await expect(page.getByRole("menuitem", { name: "Watch Folder…" })).toBeVisible();
  await page.keyboard.press("Escape");

  await emit(page, "capture-dropped", {
    files: pngs,
    refused: [{ name: "screenshots", reason: "is a folder; Gantry records files, so drop the files in it instead" }],
  });

  const dialog = page.getByRole("dialog", { name: "Record captures" });
  await expect(dialog).toBeVisible();
  const files = dialog.getByRole("list", { name: "2 files" });
  await expect(files.getByRole("listitem")).toContainText(["Sidebar.png 76 bytes", "Toolbar Overflow.png 83 bytes"]);
  await expect(dialog.getByRole("list", { name: "Not taken" }).getByRole("listitem")).toHaveText([
    "screenshots is a folder; Gantry records files, so drop the files in it instead.",
  ]);

  const o = golden.options;
  await dialog.getByLabel("Platform", { exact: true }).selectOption(o.platform);
  await dialog.getByLabel("Appearance", { exact: true }).selectOption(o.appearance);
  await dialog.getByLabel("Pass").selectOption(o.pass);
  await dialog.getByLabel("Device").fill(o.device);
  await dialog.getByLabel("App", { exact: true }).fill(o.app);
  await dialog.getByLabel("Note").fill(o.note);
  await dialog.getByRole("button", { name: "Record 2 captures" }).click();

  await expect(dialog.getByRole("heading", { name: `Recorded 2 frames: ${golden.frames.join(", ")}.` })).toBeVisible({ timeout: 30_000 });
  await expect(dialog.getByRole("list", { name: "New frames" }).getByRole("listitem")).toHaveText(golden.frames);
  await expect(dialog.getByRole("list", { name: "Warnings" }).getByRole("listitem")).toHaveText([...golden.warnings, DIRTY_UNCHECKED]);

  // Byte for byte what the CLI writes: the manifest text, and the blobs.
  const written = await writes(page);
  expect(written?.files).toEqual({ [golden.manifest]: golden.want });
  expect(written?.blobs).toEqual(golden.blobs);

  // Done: the prompt shuts, and the project, read afresh, holds the frames.
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(lintPill(page, /0 errors/)).toBeVisible({ timeout: 30_000 });
  expect(csp).toEqual([]);
});

test("imports a capture from a pass, requires confirmed metadata and opens the recorded pass", async ({ page }) => {
  await page.goto("./");
  await openDesktop(page);
  await page.evaluate(() => (location.hash = "#/pass/037"));
  const main = page.getByRole("main");
  await expect(main.getByRole("button", { name: /Watch Folder: Active/ })).toBeVisible();
  await main.getByLabel("Import captures").setInputFiles({
    name: "Studio.png",
    mimeType: "image/png",
    buffer: Buffer.from(storedPng(3, 2, 0x40)),
  });
  const dialog = page.getByRole("dialog", { name: "Record captures" });
  await expect(dialog.getByLabel("Platform", { exact: true })).toHaveValue("");
  await expect(dialog.getByLabel("Appearance", { exact: true })).toHaveValue("");
  await expect(dialog.getByLabel("Pass")).toHaveValue("037");
  await expect(dialog.getByRole("button", { name: /^Record 1 capture/ })).toBeDisabled();
  await dialog.getByLabel("Platform", { exact: true }).selectOption("macos");
  await dialog.getByLabel("Appearance", { exact: true }).selectOption("dark");
  await dialog.getByRole("button", { name: /^Record 1 capture/ }).click();
  await dialog.getByRole("button", { name: "Open in Pass" }).click();
  await expect(main.getByRole("button", { name: "Select 037-macos-dark-studio" })).toBeVisible();
});

test("the Pass watch control can pause and resume file intake", async ({ page }) => {
  await page.goto("./");
  await openDesktop(page);
  await page.evaluate(() => (location.hash = "#/pass/037"));
  const watch = page.getByRole("main").getByRole("button", { name: /Watch Folder/ });
  await expect(watch).toHaveAttribute("aria-pressed", "true");
  await watch.click();
  await expect(watch).toHaveText("Watch Folder: Set up…");
  await expect(watch).toHaveAttribute("aria-pressed", "false");
  await watch.click();
  await expect(watch).toHaveText("Watch Folder: Active");
});

test("Cancel drops the files, and the next drop starts afresh", async ({ page }) => {
  await page.goto("./");
  await openDesktop(page);
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await emit(page, "capture-dropped", { files: [{ name: "one.png", base64: b64(storedPng(1, 1, 0)) }], refused: [] });
  const dialog = page.getByRole("dialog", { name: "Record captures" });
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toHaveCount(0);
  expect((await writes(page))?.files).toEqual({});

  // A file settled in the watch folder, then a second drop: only those two.
  await emit(page, "capture-ready", { rootId: 0, files: [{ name: "two.png", base64: b64(storedPng(2, 2, 0)) }], refused: [] });
  await expect(dialog.getByRole("list", { name: "1 file" }).getByRole("listitem")).toContainText(["two.png 74 bytes"]);
  await emit(page, "capture-dropped", { files: [{ name: "three.png", base64: b64(storedPng(1, 2, 0)) }], refused: [] });
  await expect(dialog.getByRole("list", { name: "2 files" }).getByRole("listitem")).toHaveText([/^two\.png/, /^three\.png/]);
  // Another root's watch folder, and a payload naming a path, are ignored.
  await emit(page, "capture-ready", { rootId: 5, files: [{ name: "other.png", base64: b64(storedPng(1, 1, 0)) }], refused: [] });
  await emit(page, "capture-dropped", { files: [{ name: "/Users/x/evil.png", base64: "AAAA" }], refused: [] });
  await expect(dialog.getByRole("list", { name: "2 files" }).getByRole("listitem")).toHaveCount(2);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toHaveCount(0);
});

test("a file the watch folder could not take is listed as not taken", async ({ page }) => {
  await page.goto("./");
  await openDesktop(page);
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await emit(page, "capture-ready", { rootId: 0, files: [], refused: [{ name: "huge.mov", reason: "is over 64 MiB, the most one capture takes" }] });
  const dialog = page.getByRole("dialog", { name: "Record captures" });
  await expect(dialog.getByRole("list", { name: "Not taken" }).getByRole("listitem")).toHaveText(["huge.mov is over 64 MiB, the most one capture takes."]);
  await expect(dialog.getByRole("button", { name: /^Record/ })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toHaveCount(0);
});

test("a drop with no project open says to open one, and a dropped folder how to open it", async ({ page }) => {
  await page.goto("./");
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  await page.evaluate(() => (globalThis as unknown as HookWindow).__gantryE2E.desktopOpenScreen());
  await emit(page, "capture-dropped", { files: [{ name: "shot.png", base64: b64(storedPng(1, 1, 0)) }], refused: [] });
  await expect(page.getByRole("status").filter({ hasText: "Open a project, then drop captures." })).toBeVisible();
  await emit(page, "capture-dropped", { files: [], refused: [{ name: "my-app", reason: "is a folder; Gantry records files, so drop the files in it instead" }] });
  await expect(page.getByRole("status").filter({ hasText: "my-app is a folder: to open one as a project, choose Open Folder… and pick it." })).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
});
