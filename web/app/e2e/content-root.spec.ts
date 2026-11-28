// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A project whose content directory is kb, not docs/design, opens with its
// frames: the app scopes twice (docs/reference/core.md), so it finds
// kb/evidence/manifest.yaml and reads the head of each blob it names. Each
// frame has its state (pulled, pointer, missing), and the lint panel shows
// the CLI's evidence findings: evidence-not-pulled for the pointer,
// evidence-blob-missing for the frame with no file.

import { appModel, cspViolations, expectNoAxeViolations, lintPill, openFiles } from "./helpers.ts";
import { kbProject } from "./fixtures/kb-project.ts";
import { expect, test } from "./test.ts";

test("a content: kb project opens with its frames, each in its state", async ({ page }) => {
  const csp = cspViolations(page);
  const { files, blobs } = kbProject();
  await page.goto("./");
  await openFiles(page, files, "kb-project", blobs);
  await expect(lintPill(page, /1 error, 3 warnings/)).toBeVisible({ timeout: 30_000 });

  const model = await appModel(page);
  expect(model?.config.content).toBe("kb");
  expect(model?.rulings.map((r) => r.file)).toEqual(["kb/rulings/safe-area.md", "kb/rulings/tabs.md"]);
  expect(model?.frames.map((f) => [f.id, f.state])).toEqual([
    ["f-missing", "missing"],
    ["f-pointer", "pointer"],
    ["f-pulled", "pulled"],
  ]);

  await page.evaluate(() => {
    location.hash = "#/lint";
  });
  const info = page.getByRole("region", { name: /^Info/ });
  await expect(info.getByRole("listitem").filter({ hasText: "evidence-not-pulled" })).toContainText("f-pointer");
  const errors = page.getByRole("region", { name: /^Errors/ });
  await expect(errors.getByRole("listitem").filter({ hasText: "evidence-blob-missing" })).toContainText("f-missing");
  await expectNoAxeViolations(page);
  expect(csp).toEqual([]);
});
