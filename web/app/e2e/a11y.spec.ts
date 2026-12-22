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

type RouteView = readonly [hash: string, heading: string];

const ROUTE_GROUPS = {
  workspace: [
    ["#/ledger", "Ledger"],
    ["#/defects", "Defects"],
    ["#/defects?platform=ios&class=unread", "Defects"],
    ["#/passes", "Passes"],
    ["#/compare", "Compare"],
    ["#/lint", "Problems"],
    ["#/nowhere", "Not found"],
  ],
  evidence: [
    ["#/ruling/naming-labels", "Naming labels naming-labels"],
    ["#/ruling/mobile-tab-bar", "Mobile tab bar mobile-tab-bar"],
    ["#/ruling/editability", "Editability editability"],
    ["#/pass/037", "Editor on iPhone 037"],
    ["#/pass/038", "Later 038"],
    ["#/pass/037-editor-iphone", "Pass 037-editor-iphone"],
    ["#/compare?a=037-ios-light-home&b=038-ios-light-home", "Compare"],
    ["#/compare?label=ios-light-home&passes=037,038", "Compare"],
  ],
} as const satisfies Record<string, readonly RouteView[]>;

async function checkRoutes(page: Page, routes: readonly RouteView[]): Promise<void> {
  await page.goto("./");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Gantry");
  await expectNoAxeViolations(page);
  const { files, blobs } = project();
  await openFiles(page, files, "a11y", blobs);
  await expect(lintPill(page, /^Lint: /)).toBeVisible({ timeout: 30_000 });
  for (const [hash, heading] of routes) {
    await test.step(hash, async () => {
      await page.evaluate((h) => (location.hash = h), hash);
      const main = page.getByRole("main");
      await expect(main.getByRole("heading", { level: 1 })).toHaveText(heading);
      // Images decode before axe judges their contrast and names.
      await page.waitForFunction(() => [...document.images].every((i) => i.complete));
      await expectNoAxeViolations(page);
    });
  }
}

for (const scheme of ["light", "dark"] as const) {
  for (const [group, routes] of Object.entries(ROUTE_GROUPS)) {
    test(`${group} routes pass axe in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await checkRoutes(page, routes);
    });
  }
}
