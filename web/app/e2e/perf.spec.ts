// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The ledger of a 300-ruling project renders in under 2 s, at the CI
// runner's speed (e2e/cpu.ts), on Starboard's model (its perf.spec.ts): the
// clock runs from opening the project to every ruling's row in the table.
// The project is generated here: examples/reference-slice with 300 copies
// of its naming-labels ruling, each under its own ID. CPU throttling is a
// Chromium (CDP) feature, so the spec runs there, in its own project
// (playwright.config.ts), after the others and alone.

import { expect, test } from "./test.ts";
import { runAtRunnerSpeed } from "./cpu.ts";
import { appModel, openFiles } from "./helpers.ts";
import type { Files } from "./helpers.ts";
import { referenceSlice, RULING } from "./fixtures/reference-slice.ts";

const RULINGS = 300;
const BUDGET_MS = 2_000;

/** largeLedger is reference-slice with RULINGS more rulings, made from naming-labels. */
function largeLedger(): Files {
  const files = referenceSlice();
  const template = files[RULING];
  if (template === undefined) throw new Error(`${RULING} is missing from examples/reference-slice`);
  for (let i = 1; i <= RULINGS; i++) {
    const id = `generated-${String(i).padStart(3, "0")}`;
    files[`docs/design/rulings/${id}.md`] = template
      .replace(/^id: naming-labels$/m, `id: ${id}`)
      .replace(/^noun: Naming labels$/m, `noun: Generated ruling ${i}`);
  }
  return files;
}

test.skip(({ browserName }) => browserName !== "chromium", "CPU throttling to the runner's speed is Chromium's (CDP)");

test(`the ledger of a ${RULINGS}-ruling project renders in under 2 s`, async ({ page }) => {
  await page.goto("./");
  await page.waitForFunction(() => "__gantryE2E" in globalThis);
  await runAtRunnerSpeed(page, test.info());
  const files = largeLedger();
  const total = RULINGS + 3; // and reference-slice's own three

  const started = Date.now();
  await openFiles(page, files, "large");
  // Found by CSS selector while the clock runs: resolving role locators on a
  // page of some thousands of cells is Playwright's work, not the app's.
  await expect(page.locator("table.ledger__table tbody tr")).toHaveCount(total, { timeout: 30_000 });
  const ms = Date.now() - started;
  test.info().annotations.push({ type: "perf", description: `ledger of ${total} rulings in ${ms} ms` });
  expect(ms, `ledger of ${total} rulings rendered in ${ms} ms`).toBeLessThan(BUDGET_MS);

  // What was measured is the ledger, with every ruling the model holds.
  expect((await appModel(page))?.rulings).toHaveLength(total);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ledger");
  await expect(page.getByRole("link", { name: "generated-300", exact: true })).toBeVisible();
});
