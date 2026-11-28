// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A ruling whose front matter does not parse still opens: the project
// loads, the header counts the error, and the lint panel shows yaml-syntax
// at the ruling's file and line, as `gantry lint` does. Mended on disk, the
// next focus reloads it clean.

import { appModel, cspViolations, expectNoAxeViolations, lintPill, openFiles, putFile } from "./helpers.ts";
import { referenceSlice } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const BROKEN = "docs/design/rulings/editability.md";

test("a ruling with broken YAML opens, and the lint panel says where it breaks", async ({ page }) => {
  const csp = cspViolations(page);
  const files = referenceSlice();
  const good = files[BROKEN] ?? "";
  files[BROKEN] = good.replace("noun: Editability", "noun: [broken");
  expect(files[BROKEN]).not.toBe(good);

  await page.goto("./");
  await openFiles(page, files, "broken");
  await expect(lintPill(page, /Lint: [1-9]\d* errors?/)).toBeVisible({ timeout: 30_000 });
  // The other rulings still load.
  const model = await appModel(page);
  expect(model?.rulings.map((r) => r.id)).toEqual(expect.arrayContaining(["mobile-tab-bar", "naming-labels"]));

  await lintPill(page, /errors?/).click();
  const errors = page.getByRole("region", { name: /^Errors/ });
  const finding = errors.getByRole("listitem").filter({ hasText: "yaml-syntax" });
  await expect(finding).toBeVisible();
  await expect(finding).toContainText(`${BROKEN}:`);
  await expect(finding.getByRole("link", { name: "Docs for yaml-syntax" })).toHaveAttribute(
    "href",
    "https://gantry.c65llc.com/rules/yaml-syntax/",
  );
  await expectNoAxeViolations(page);

  // Mended outside the app: the focus check reloads it, and it lints clean.
  await putFile(page, BROKEN, good);
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("main")).toContainText("No findings: the project lints clean.");
  expect(csp).toEqual([]);
});
