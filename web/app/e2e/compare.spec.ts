// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Compare: both URL forms, side by side and the onion skin, the slider by
// keyboard, a pair of different sizes, a frame not pulled, and a query that
// names nothing real. The PNGs are built here, of two sizes.

import type { Page } from "@playwright/test";

import { cspViolations, expectNoAxeViolations, openFiles } from "./helpers.ts";
import { blobPath, lfsPointer, png, sha256 } from "./fixtures/png.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const SMALL = png(4, 3);
const LARGE = png(8, 6);
const UNREADABLE = Uint8Array.of(137, 80, 78, 71);
const POINTER = "c".repeat(64);

function project(secondId = "038-ios-light-home") {
  const files = referenceSlice();
  const frame = (id: string, pass: string, oid: string, bytes: number, appearance: string, size: string) =>
    `  - id: ${id}\n    sha256: "${oid}"\n    bytes: ${bytes}\n    mime: image/png\n    platform: ios\n    device: iPhone SE\n` +
    `    app: edit\n    appearance: ${appearance}\n    pass: "${pass}"\n${size}`;
  files["docs/design/evidence/manifest.yaml"] =
    "frames:\n" +
    frame("037-ios-light-home", "037", sha256(SMALL), SMALL.length, "light", "    width: 4\n    height: 3\n") +
    frame(secondId, "038", sha256(LARGE), LARGE.length, "light", "    width: 8\n    height: 6\n") +
    frame("038-ios-dark-home", "038", POINTER, 99, "dark", "") +
    frame("038-ios-light-unreadable", "038", sha256(UNREADABLE), UNREADABLE.length, "light", "    width: 4\n    height: 3\n");
  files[blobPath(POINTER)] = lfsPointer(POINTER, 99);
  files["docs/design/passes/038-later/pass.md"] =
    '---\nid: "038"\ntitle: Later\ndate: 2026-10-01\nstatus: landed\napps: [edit]\nplatforms: [ios]\n' +
    "appearances: [light, dark]\nrulings: [mobile-tab-bar]\ndefects: []\n---\nA later look.\n";
  return { files, blobs: { [blobPath(sha256(SMALL))]: SMALL, [blobPath(sha256(LARGE))]: LARGE, [blobPath(sha256(UNREADABLE))]: UNREADABLE } };
}

async function open(page: Page, hash: string, secondId?: string) {
  const { files, blobs } = project(secondId);
  await page.goto("./");
  await openFiles(page, files, "frames", blobs);
  await page.evaluate((h) => (location.hash = h), hash);
  return page.getByRole("main");
}

const decoded = (img: ReturnType<Page["locator"]>) => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth);

test.describe("Compare", () => {
  test("a= and b= show two frames side by side, each with its size, fitted to one box", async ({ page }) => {
    const csp = cspViolations(page);
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-light-home");
    const a = main.getByRole("img", { name: "Frame 037-ios-light-home" });
    const b = main.getByRole("img", { name: "Frame 038-ios-light-home" });
    await expect.poll(() => decoded(a)).toBe(4);
    await expect.poll(() => decoded(b)).toBe(8);
    // Different sizes, said beneath each; both fitted, not stretched.
    await expect(main).toContainText("4 × 3 px");
    await expect(main).toContainText("8 × 6 px");
    await expect(a).toHaveCSS("object-fit", "contain");
    await expect(b).toHaveCSS("object-fit", "contain");
    const [boxA, boxB] = await Promise.all([a.boundingBox(), b.boundingBox()]);
    expect(boxA?.width).toBeCloseTo(boxB?.width ?? -1, 0);
    expect(boxA?.height).toBeCloseTo(boxB?.height ?? -1, 0);
    await expectNoAxeViolations(page);
    expect(csp).toEqual([]);
  });

  test("comes back to the frames last compared, until one is cleared", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-light-home");
    await expect(main.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();
    const views = page.getByRole("navigation", { name: "Project" });
    await views.getByRole("link", { name: "Defects" }).click();
    await views.getByRole("link", { name: "Compare" }).click();
    await expect(page).toHaveURL(/a=037-ios-light-home&b=038-ios-light-home$/);
    await expect(main.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();

    await main.getByRole("combobox", { name: "Frame B" }).selectOption("");
    await expect(main).toContainText("Choose the other frame");
    await views.getByRole("link", { name: "Defects" }).click();
    await views.getByRole("link", { name: "Compare" }).click();
    await expect(main).toContainText("Choose two frames to compare.");
  });

  test("a wrapped caption keeps the desktop image canvases aligned and mobile canvases stacked", async ({ page }) => {
    const csp = cspViolations(page);
    const longID = "038-ios-light-home-long-capture-label-that-must-wrap-across-several-lines";
    await page.setViewportSize({ width: 960, height: 800 });
    const main = await open(page, `#/compare?a=037-ios-light-home&b=${longID}`, longID);
    const a = main.getByRole("img", { name: "Frame 037-ios-light-home" });
    const b = main.getByRole("img", { name: `Frame ${longID}` });
    await expect.poll(() => decoded(a)).toBe(4);
    await expect.poll(() => decoded(b)).toBe(8);
    await expect(main).toContainText("4 × 3 px");
    await expect(main).toContainText("8 × 6 px");
    const [boxA, boxB] = await Promise.all([a.boundingBox(), b.boundingBox()]);
    expect(boxA?.y).toBeCloseTo(boxB?.y ?? -1, 0);
    expect(boxA?.height).toBeCloseTo(boxB?.height ?? -1, 0);
    expect(boxA?.width).toBeCloseTo(boxB?.width ?? -1, 0);
    await expectNoAxeViolations(page);
    await page.setViewportSize({ width: 600, height: 800 });
    const [mobileA, mobileB] = await Promise.all([a.boundingBox(), b.boundingBox()]);
    expect(mobileB?.y ?? 0).toBeGreaterThan((mobileA?.y ?? 0) + (mobileA?.height ?? 0));
    expect(csp).toEqual([]);
  });

  test("label= and passes= match a label across two passes", async ({ page }) => {
    const main = await open(page, "#/compare?label=ios-light-home&passes=037,038");
    await expect(main.getByRole("img", { name: "Frame 037-ios-light-home" })).toBeVisible();
    await expect(main.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();
    await expect(main.getByRole("alert")).toHaveCount(0);
  });

  test("the onion skin puts B over A, and its slider moves by keyboard", async ({ page }) => {
    const csp = cspViolations(page);
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-light-home");
    await main.getByRole("radio", { name: "Onion skin" }).check();
    const slider = main.getByRole("slider", { name: "Opacity of B over A" });
    await expect(slider).toHaveAttribute("min", "0");
    await expect(slider).toHaveAttribute("max", "100");
    await expect(slider).toHaveValue("50");
    const top = main.getByRole("img", { name: "Frame 038-ios-light-home" });
    await expect.poll(() => decoded(top)).toBe(8);
    await expect(top).toHaveCSS("opacity", "0.5");

    await slider.focus();
    await page.keyboard.press("ArrowRight");
    await expect(slider).toHaveValue("51");
    await expect(top).toHaveCSS("opacity", "0.51");
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowLeft");
    await expect(slider).toHaveValue("49");
    await page.keyboard.press("PageUp");
    await expect(slider).toHaveValue("59");
    await page.keyboard.press("PageDown");
    await page.keyboard.press("PageDown");
    await expect(slider).toHaveValue("39");
    await page.keyboard.press("Home");
    await expect(slider).toHaveValue("0");
    await expect(top).toHaveCSS("opacity", "0");
    await page.keyboard.press("End");
    await expect(main.locator(".onion__value")).toHaveText("100%");

    // Different sizes: both layers fill the same box, and each size is said.
    await expect(main).toContainText("4 × 3 px");
    await expect(main).toContainText("8 × 6 px");
    await expectNoAxeViolations(page);
    // Back to side by side.
    await main.getByRole("radio", { name: "Side by side" }).check();
    await expect(main.getByRole("slider")).toHaveCount(0);
    expect(csp).toEqual([]);
  });

  test("uses Compare accelerators only in the focused workspace", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-light-home");
    const defaultMode = main.getByRole("radio", { name: "Side by side" });
    const toolbarLink = page.getByRole("navigation", { name: "Project" }).getByRole("link", { name: "Compare" });
    await expect(defaultMode).toBeChecked();
    await toolbarLink.press("w");
    await expect(defaultMode).toBeChecked();

    for (const [key, mode] of [["w", "Split wipe"], ["o", "Onion skin"], ["s", "Side by side"]] as const) {
      await main.press(key);
      await expect(main.getByRole("radio", { name: mode })).toBeChecked();
    }
    // These two differ in size, so Pixel diff says why it cannot run, and its key does nothing.
    await expect(main.getByRole("radio", { name: "Pixel diff" })).toBeDisabled();
    await expect(main.getByText(/Pixel diff needs one size/)).toBeVisible();
    await main.press("x");
    await expect(defaultMode).toBeChecked();
    await main.press("b");
    await expect(main.getByRole("button", { name: "Mid-gray" })).toHaveAttribute("aria-pressed", "true");
    await main.press("d");
    await expect(page.getByRole("dialog", { name: "New defect" })).toBeVisible();
  });

  test("split wipe supports the keyboard and warns when frame viewports differ", async ({ page }) => {
    const csp = cspViolations(page);
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-light-home");
    await expect(main.getByLabel("Frame compatibility")).toContainText("Different viewport");
    await main.getByRole("radio", { name: "Split wipe" }).check();
    const wipe = main.getByRole("slider", { name: "Split wipe position" });
    await expect(wipe).toHaveValue("50");
    await wipe.focus();
    await page.keyboard.press("ArrowRight");
    await expect(wipe).toHaveValue("51");
    await expect(main.getByRole("img", { name: "Frame 037-ios-light-home" })).toBeVisible();
    await expect(main.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();
    await expectNoAxeViolations(page);
    expect(csp).toEqual([]);
  });

  test("two motion traces are one table of timings, and no picture mode is offered", async ({ page }) => {
    const { files, blobs } = project();
    const trace = (duration: number) =>
      new TextEncoder().encode(JSON.stringify({ version: 1, animations: [{ target: "p", token: "sheet-enter", property: "opacity", duration, delay: 0 }] }));
    for (const [pass, duration] of [["037", 280], ["038", 320]] as const) {
      const bytes = trace(duration);
      files["docs/design/evidence/manifest.yaml"] +=
        `  - id: ${pass}-ios-sheet\n    kind: trace\n    sha256: "${sha256(bytes)}"\n    bytes: ${bytes.length}\n    mime: application/json\n    platform: ios\n    app: edit\n    appearance: light\n    pass: "${pass}"\n`;
      blobs[blobPath(sha256(bytes)).replace(/\.png$/, ".json")] = bytes;
    }
    await page.goto("./");
    await openFiles(page, files, "traces", blobs);
    await page.evaluate(() => (location.hash = "#/compare?a=037-ios-sheet&b=038-ios-sheet"));
    const main = page.getByRole("main");
    const row = main.getByRole("table").getByRole("row", { name: /sheet-enter/ });
    await expect(row).toContainText("280 ms");
    await expect(row).toContainText("320 ms");
    await expect(main.getByRole("radio")).toHaveCount(0);
    await expectNoAxeViolations(page);
  });

  test("pixel diff counts changed pixels and carries comparison evidence into a defect", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=037-ios-light-home");
    await expect(main.getByLabel("Frame compatibility")).toContainText("Match");
    await main.getByRole("radio", { name: "Pixel diff" }).check();
    await expect(main.getByRole("status", { name: "Pixel difference" })).toHaveText("0 of 12 pixels changed");
    await main.getByRole("button", { name: "Flag Discrepancy → Defect" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText("037-ios-light-home", { exact: true })).toBeVisible();
    await expect(dialog.getByRole("checkbox", { name: "iOS", exact: true })).toBeChecked();
  });

  test("hides an old pixel diff when a newly selected capture cannot decode", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=037-ios-light-home");
    await main.getByRole("radio", { name: "Pixel diff" }).check();
    const status = main.getByRole("status", { name: "Pixel difference" });
    const difference = main.locator("canvas");
    await expect(status).toHaveText("0 of 12 pixels changed");
    await expect(difference).toBeVisible();
    await main.getByLabel("Frame B").selectOption("038-ios-light-unreadable");
    await expect(status).toContainText("Could not decode");
    await expect(difference).toBeHidden();
  });

  test("a frame not pulled is its placeholder, in both modes", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=038-ios-dark-home");
    await expect(main.getByRole("img", { name: "Frame 037-ios-light-home" })).toBeVisible();
    await expect(main).toContainText("Not pulled: a Git LFS pointer");
    await expect(main).toContainText("Run gantry evidence pull --pass 038");
    await main.getByRole("radio", { name: "Onion skin" }).check();
    await expect(main).toContainText("Not pulled: a Git LFS pointer");
    await expect(main.getByRole("img", { name: "Frame 037-ios-light-home" })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  test("a query naming nothing real is a message naming the parameter, as text", async ({ page }) => {
    const main = await open(page, "#/compare?a=037-ios-light-home&b=%3Cimg%20src%3Dx%20onerror%3Dalert(1)%3E");
    await expect(main.getByRole("alert")).toContainText("The b parameter names the frame");
    await expect(main.getByRole("alert")).toContainText("<img src=x onerror=alert(1)>");
    await expect(main.locator("img[src='x']")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "Compare", level: 1 })).toBeVisible();

    await page.evaluate(() => (location.hash = "#/compare?label=ios-light-home"));
    await expect(main.getByRole("alert")).toContainText("The passes parameter is missing");
    await page.evaluate(() => (location.hash = "#/compare?label=ios-light-home&passes=037,999"));
    await expect(main.getByRole("alert")).toContainText("The passes parameter names the pass");
    await page.evaluate(() => (location.hash = "#/compare"));
    await expect(main).toContainText("Choose two frames to compare.");
    await expectNoAxeViolations(page);
  });

  test("a capture of a Starboard screen shows its score against the comp", async ({ page }) => {
    const { files, blobs } = project();
    const frame = (id: string) =>
      `  - id: ${id}\n    sha256: "${sha256(SMALL)}"\n    bytes: ${SMALL.length}\n    mime: image/png\n    platform: ios\n    device: phone\n` +
      `    app: edit\n    appearance: light\n    pass: "037"\n    width: 4\n    height: 3\n`;
    files["docs/design/evidence/manifest.yaml"] += frame("037-ios-home-phone") + frame("037-ios-map-phone");
    files["starboard.yaml"] = "version: 1\n";
    files["docs/flows/screens.yaml"] = "screens:\n  home:\n    comp: comps/home.png\n  map:\n    comp: comps/map.png\n";
    await page.goto("./");
    // The comp is the capture at twice the size: the same screen, no drift.
    await openFiles(page, files, "frames", { ...blobs, "comps/home.png": LARGE });
    await page.evaluate(() => (location.hash = "#/compare?a=037-ios-home-phone&b=037-ios-map-phone"));
    const main = page.getByRole("main");
    await expect(main.locator(".compare__score").first()).toContainText("Comp drift 0.000, within the threshold 0.15");
    await expect(main.locator(".compare__score").first()).toHaveAttribute("title", "Perceptual 0.000, structural 0.000, against comps/home.png");
    await expect(main.locator(".compare__score").nth(1)).toContainText("Not scored against a comp: map's comp cannot be read");
    const a = main.getByRole("img", { name: "Frame 037-ios-home-phone" });
    const b = main.getByRole("img", { name: "Frame 037-ios-map-phone" });
    const [boxA, boxB] = await Promise.all([a.boundingBox(), b.boundingBox()]);
    expect(boxA?.y).toBeCloseTo(boxB?.y ?? -1, 0);
    expect(boxA?.height).toBeCloseTo(boxB?.height ?? -1, 0);
    // A frame of no comp says nothing.
    await page.evaluate(() => (location.hash = "#/compare?a=037-ios-light-home&b=037-ios-home-phone"));
    await expect(main.locator(".compare__score")).toHaveCount(1);
    await expectNoAxeViolations(page);
  });

  test("the pickers choose frames, and the address follows", async ({ page }) => {
    const main = await open(page, "#/compare");
    await main.getByLabel("Frame A").selectOption("037-ios-light-home");
    await main.getByLabel("Frame B").selectOption("038-ios-light-home");
    await expect(main.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();
    expect(page.url()).toContain("a=037-ios-light-home");
    expect(page.url()).toContain("b=038-ios-light-home");
  });

  test("a ruling's evidence strip compares a frame with the previous pass", async ({ page }) => {
    await open(page, "#/ruling/mobile-tab-bar");
    const strip = page.getByRole("region", { name: "Evidence" });
    await strip.getByRole("link", { name: /Compare with the previous pass \(038-ios-light-home\)/ }).click();
    await expect(page).toHaveURL(/#\/compare\?a=037-ios-light-home&b=038-ios-light-home/);
    await expect(page.getByRole("img", { name: "Frame 037-ios-light-home" })).toBeVisible();
    // The frame with no match in the previous pass offers nothing to compare with.
    await page.goBack();
    await expect(strip.getByRole("link", { name: /Compare 038-ios-dark-home/ })).toHaveCount(0);
  });

  test("a frame's dialog has a Compare action", async ({ page }) => {
    await open(page, "#/ruling/mobile-tab-bar");
    await page.getByRole("button", { name: /Open 038-ios-light-home full size/ }).click();
    await page.getByRole("dialog").getByRole("link", { name: "Compare" }).click();
    await expect(page).toHaveURL(/#\/compare\?a=038-ios-light-home/);
    await expect(page.getByRole("main")).toContainText("Choose the other frame to compare it with.");
    await expect(page.getByRole("img", { name: "Frame 038-ios-light-home" })).toBeVisible();
  });
});
