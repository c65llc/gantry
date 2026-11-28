// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 1: a folder with frames that are not pulled. Pass 037 holds
// three frames of mobile-tab-bar: one pulled (a real PNG, built here), one
// an LFS pointer, one with no file. The pulled one is an image; the others
// are labelled placeholders with their state, size and the command that
// pulls them, never a broken image; the lint panel says what the CLI says.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, hostFiles, openFiles, putFile } from "./helpers.ts";
import { blobPath, lfsPointer, png, sha256 } from "./fixtures/png.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const IMAGE = png(4, 3);
const PULLED = sha256(IMAGE);
const POINTER = "c".repeat(64);
const MISSING = "d".repeat(64);

function project(extraPass = false) {
  const files = referenceSlice();
  const frame = (id: string, oid: string, bytes: number, platform: string, appearance: string, device: string, more = "") =>
    `  - id: ${id}\n    sha256: "${oid}"\n    bytes: ${bytes}\n    mime: image/png\n    platform: ${platform}\n` +
    `    device: ${device}\n    appearance: ${appearance}\n    pass: "037"\n${more}`;
  files["docs/design/evidence/manifest.yaml"] =
    "frames:\n" +
    frame("f-missing", MISSING, 3, "macos", "dark", "MacBook Air") +
    frame("f-pointer", POINTER, 99, "ios", "dark", "iPhone SE", "    width: 750\n    height: 1334\n") +
    frame("f-pulled", PULLED, IMAGE.length, "ios", "light", "iPhone SE", "    width: 4\n    height: 3\n    note: The bar at rest.\n");
  files[blobPath(POINTER)] = lfsPointer(POINTER, 99);
  if (extraPass) {
    files["docs/design/passes/038-later/pass.md"] =
      '---\nid: "038"\ntitle: Later\ndate: 2026-10-01\nstatus: landed\napps: [edit]\nplatforms: [ios]\n' +
      "appearances: [light, dark]\nrulings: [mobile-tab-bar]\ndefects: []\n---\nA later look.\n";
  }
  return { files, blobs: { [blobPath(PULLED)]: IMAGE } };
}

async function openStrip(page: Page, extraPass = false) {
  const { files, blobs } = project(extraPass);
  await page.goto("./");
  await openFiles(page, files, "frames", blobs);
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();
  return page.getByRole("region", { name: "Evidence" });
}

test.describe("Evidence states", () => {
  test("a pulled frame is its image; a pointer and a missing frame are labelled placeholders", async ({ page }) => {
    const strip = await openStrip(page);
    const grid = strip.getByRole("table", { name: /Evidence from pass 037/ });

    const image = grid.getByRole("img", { name: /f-pulled/ });
    await expect(image).toHaveAttribute("src", /^blob:/);
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(4);

    const pointer = grid.locator("figure", { hasText: "f-pointer" });
    await expect(pointer).toContainText("Not pulled: a Git LFS pointer");
    await expect(pointer).toContainText("99 bytes, 750 × 1334");
    await expect(pointer).toContainText("Run gantry evidence pull --pass 037");

    const missing = grid.locator("figure", { hasText: "f-missing" });
    await expect(missing).toContainText("Missing: no file in the folder");
    await expect(missing).toContainText("3 bytes");
    await expect(missing).toContainText("Run gantry evidence pull --pass 037");

    // Captions: ID, platform/appearance, device, note.
    await expect(grid).toContainText("ios / light");
    await expect(grid).toContainText("iPhone SE");
    await expect(grid).toContainText("The bar at rest.");

    // No broken image anywhere: every img has decoded.
    const broken = await page.locator("img").evaluateAll((imgs) =>
      (imgs as HTMLImageElement[]).filter((i) => i.complete && i.naturalWidth === 0).length,
    );
    expect(broken).toBe(0);
    // No light capture for macos is an empty cell, not a message: light has one.
    await expect(strip).not.toContainText("has no light capture");
    await expectNoAxeViolations(page);
  });

  test("a frame opens full size in a dialog, and Escape closes it", async ({ page }) => {
    const strip = await openStrip(page);
    const open = strip.getByRole("button", { name: /Open f-pulled full size/ });
    await open.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: /f-pulled/ });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("img", { name: /f-pulled/ })).toHaveAttribute("src", /^blob:/);
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(open).toBeFocused();

    // A placeholder opens too, saying the same as in the strip.
    await strip.getByRole("button", { name: /Open f-pointer full size/ }).click();
    await expect(page.getByRole("dialog", { name: /f-pointer/ })).toContainText("Run gantry evidence pull --pass 037");
    await page.getByRole("button", { name: "Close" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("after a reload from disk, a frame still on screen shows its image, not a revoked URL", async ({ page }) => {
    const strip = await openStrip(page);
    const thumb = strip.getByRole("img", { name: /f-pulled/ });
    await expect.poll(() => thumb.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(4);
    const before = await thumb.getAttribute("src");

    // Something outside the app changes a ruling; on focus the app reads the
    // project afresh, which revokes every object URL it had handed out.
    const ruling = "docs/design/rulings/naming-labels.md";
    await putFile(page, ruling, `${((await hostFiles(page))[ruling] ?? "").trimEnd()}\n\nChanged outside.\n`);
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expect(page.getByRole("status").filter({ hasText: "Reloaded: changed on disk" })).toBeVisible();

    await expect(thumb).not.toHaveAttribute("src", before ?? "");
    await expect.poll(() => thumb.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(4);
    await strip.getByRole("button", { name: /Open f-pulled full size/ }).click();
    const full = page.getByRole("dialog", { name: /f-pulled/ }).getByRole("img", { name: /f-pulled/ });
    await expect.poll(() => full.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(4);
  });

  test("the slider steps back from the latest pass to an earlier one", async ({ page }) => {
    const strip = await openStrip(page, true);
    await expect(strip).toContainText("Pass 038 has no light capture.");
    await expect(strip).toContainText("Pass 038 has no dark capture.");
    const slider = strip.getByRole("slider", { name: "Pass" });
    await expect(slider).toHaveAttribute("aria-valuetext", /038/);
    await slider.focus();
    await page.keyboard.press("ArrowLeft");
    await expect(slider).toHaveAttribute("aria-valuetext", /037/);
    await expect(strip.getByRole("table", { name: /Evidence from pass 037/ }).getByRole("img", { name: /f-pulled/ })).toBeVisible();
  });

  test("the lint panel shows the evidence findings the CLI gives", async ({ page }) => {
    await openStrip(page);
    await page.evaluate(() => (location.hash = "#/lint"));
    await expect(page.getByText("evidence-not-pulled").first()).toBeVisible();
    await expect(page.getByText(/f-pointer/).first()).toBeVisible();
  });
});
