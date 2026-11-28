// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Review Focus 2: a file changed on disk while the app is open (gantry
// lint --fix, an editor, an agent). On focus the app reloads and says
// "Reloaded: changed on disk". An edit made from what the app read before
// the change is never written over the newer file: the save reloads
// instead, and the next edit, made from the file as it now is, keeps the
// outside change.

import { applyOps, cspViolations, hostFiles, lintPill, openFiles, putFile } from "./helpers.ts";
import type { EditOp } from "./helpers.ts";
import { referenceSlice, RULING } from "./fixtures/reference-slice.ts";
import { expect, test } from "./test.ts";

const OUTSIDE = "Added outside the app.";

const amend = (summary: string): EditOp => ({
  op: "amend",
  ruling: "naming-labels",
  summary,
  replaces: "none",
  change: "answer",
  by: "e2e",
  date: "2026-11-28",
});

const reloaded = (page: import("@playwright/test").Page) =>
  page.getByRole("status").filter({ hasText: "Reloaded: changed on disk" });

test("a ruling changed on disk is reloaded, never overwritten, and the next edit keeps the change", async ({ page }) => {
  const csp = cspViolations(page);
  await page.goto("./");
  await openFiles(page, referenceSlice(), "reference-slice");
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });

  // Someone else changes the ruling, after the app read it.
  const before = (await hostFiles(page))[RULING] ?? "";
  const outside = `${before.trimEnd()}\n\n${OUTSIDE}\n`;
  await putFile(page, RULING, outside);

  // An edit made from the old text: the stamp check sees the change and
  // reloads instead of writing.
  expect(await applyOps(page, [amend("Stale amendment")])).toBe("reloaded");
  await expect(reloaded(page)).toBeVisible();
  expect((await hostFiles(page))[RULING]).toBe(outside);

  // The next edit starts from the file as it now is: both survive.
  await page.getByRole("button", { name: "Dismiss", exact: true }).click();
  expect(await applyOps(page, [amend("Fresh amendment")])).toBe("saved");
  const saved = (await hostFiles(page))[RULING] ?? "";
  expect(saved).toContain(OUTSIDE);
  expect(saved).toContain("Fresh amendment");
  expect(saved).not.toContain("Stale amendment");
  await expect(reloaded(page)).toHaveCount(0);
  expect(csp).toEqual([]);
});

test("on focus, a change on disk reloads the project, says so, and relints", async ({ page }) => {
  await page.goto("./");
  await openFiles(page, referenceSlice(), "reference-slice");
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });

  // An editor leaves the ruling out of canonical form.
  const before = (await hostFiles(page))[RULING] ?? "";
  await putFile(page, RULING, `${before}\n\n\n`);
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(reloaded(page)).toBeVisible();
  await expect(lintPill(page, /1 error, 0 warnings/)).toBeVisible({ timeout: 30_000 });

  // And a focus with nothing changed says nothing.
  await page.getByRole("button", { name: "Dismiss", exact: true }).click();
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(lintPill(page, /1 error/)).toBeVisible();
  await expect(reloaded(page)).toHaveCount(0);
});
