// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 5: hostile record text. A ruling body, an amendment summary
// and a frame note holding <script>, <img onerror> and a javascript: link
// render as text: nothing runs, nothing loads, no link leads to script.

import { cspViolations, openFiles } from "./helpers.ts";
import { blobPath, lfsPointer } from "./fixtures/png.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

// Double quotes only, so each sits in a single-quoted YAML string as is.
const SCRIPT = `<script>window.__pwned = "script"</script>`;
const IMG = `<img src="x" onerror="window.__pwned = 1">`;
const LINK = "[take me](javascript:window.__pwned=3)";

test("hostile body, summary and frame note render as text", async ({ page }) => {
  const csp = cspViolations(page);
  const files = referenceSlice();
  const ruling = "docs/design/rulings/mobile-tab-bar.md";
  files[ruling] = (files[ruling] ?? "")
    .replace("summary: New is a prominent control to the right of the capsule.", `summary: '${IMG} ${SCRIPT}'`)
    .replace("The bar is one row of destinations.", `The bar is one row.\n\n${SCRIPT}\n\nInline ${IMG} and ${LINK} and <javascript:alert(1)>.\n`);
  const oid = "e".repeat(64);
  files["docs/design/evidence/manifest.yaml"] =
    `frames:\n  - id: f-hostile\n    sha256: "${oid}"\n    bytes: 10\n    mime: image/png\n    platform: ios\n` +
    `    appearance: light\n    pass: "037"\n    note: '${IMG} ${SCRIPT}'\n`;
  files[blobPath(oid)] = lfsPointer(oid, 10);

  await page.goto("./");
  await openFiles(page, files, "hostile");
  await page.getByRole("link", { name: "mobile-tab-bar", exact: true }).click();

  const answer = page.getByRole("region", { name: "Current answer" });
  await expect(answer).toContainText(SCRIPT);
  await expect(answer).toContainText(IMG);
  await expect(answer).toContainText("take me");
  await expect(page.getByRole("list", { name: "Amendments, newest first" })).toContainText(IMG);
  const strip = page.getByRole("region", { name: "Evidence" });
  await expect(strip).toContainText(IMG);
  await strip.getByRole("button", { name: /Open f-hostile full size/ }).click();
  await expect(page.getByRole("dialog")).toContainText(SCRIPT);

  expect(await page.evaluate(() => (globalThis as { __pwned?: string }).__pwned)).toBeUndefined();
  expect(await page.locator("main script, dialog script").count()).toBe(0);
  expect(await page.locator('img[src="x"], [onerror], [onclick]').count()).toBe(0);
  const hrefs = await page.locator("main a[href], dialog a[href]").evaluateAll((as) => as.map((a) => a.getAttribute("href") ?? ""));
  expect(hrefs.filter((h) => /^\s*(javascript|data|vbscript):/i.test(h))).toEqual([]);
  expect(csp).toEqual([]);
});
