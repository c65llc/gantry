// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Accessibility (Global Constraints): axe finds no violation on any route,
// in the light theme and the dark, in every browser. The project is
// examples/reference-slice with two frames of real PNGs and one LFS
// pointer, and a second pass, so the evidence strip, the pass grid and the
// compare view all have something to show.

import type { Page } from "@playwright/test";

import { expectNoAxeViolations, lintPill, openFiles } from "./helpers.ts";
import { blobPath, lfsPointer, png, sha256 } from "./fixtures/png.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const LIGHT = png(4, 3);
const LATER = png(8, 6);
const POINTER = "d".repeat(64);

function project() {
  const files = referenceSlice();
  const frame = (id: string, pass: string, oid: string, bytes: number, appearance: string) =>
    `  - id: ${id}\n    sha256: "${oid}"\n    bytes: ${bytes}\n    mime: image/png\n    platform: ios\n    device: iPhone SE\n` +
    `    app: edit\n    appearance: ${appearance}\n    pass: "${pass}"\n`;
  files["docs/design/evidence/manifest.yaml"] =
    "frames:\n" +
    frame("037-ios-light-home", "037", sha256(LIGHT), LIGHT.length, "light") +
    frame("038-ios-light-home", "038", sha256(LATER), LATER.length, "light") +
    frame("038-ios-dark-home", "038", POINTER, 99, "dark");
  files[blobPath(POINTER)] = lfsPointer(POINTER, 99);
  files["docs/design/passes/038-later/pass.md"] =
    '---\nid: "038"\ntitle: Later\ndate: 2026-10-01\nstatus: landed\napps: [edit]\nplatforms: [ios]\n' +
    "appearances: [light, dark]\nrulings: [mobile-tab-bar]\ndefects: []\n---\nA later look.\n";
  return { files, blobs: { [blobPath(sha256(LIGHT))]: LIGHT, [blobPath(sha256(LATER))]: LATER } };
}

/** Every route of the app inside a project, with the query forms that change what a view shows. */
const ROUTES = [
  "#/ledger",
  "#/ruling/naming-labels",
  "#/ruling/mobile-tab-bar",
  "#/ruling/editability",
  "#/defects",
  "#/defects?platform=ios&class=unread",
  "#/pass/037-editor-iphone",
  "#/pass/038",
  "#/compare",
  "#/compare?a=037-ios-light-home&b=038-ios-light-home",
  "#/compare?label=ios-light-home&passes=037,038",
  "#/lint",
  "#/nowhere",
];

async function checkEveryRoute(page: Page): Promise<void> {
  await page.goto("./");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Open a Gantry project");
  await expectNoAxeViolations(page);
  const { files, blobs } = project();
  await openFiles(page, files, "a11y", blobs);
  await expect(lintPill(page, /^Lint: /)).toBeVisible({ timeout: 30_000 });
  for (const hash of ROUTES) {
    await test.step(hash, async () => {
      await page.evaluate((h) => (location.hash = h), hash);
      await expect(page.getByRole("main")).toBeVisible();
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      // Images decode before axe judges their contrast and names.
      await page.waitForFunction(() => [...document.images].every((i) => i.complete));
      await expectNoAxeViolations(page);
    });
  }
}

test("every route passes axe in the light theme", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await checkEveryRoute(page);
});

test("every route passes axe in the dark theme", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await checkEveryRoute(page);
});
