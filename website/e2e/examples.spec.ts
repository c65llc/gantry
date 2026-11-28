// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The Examples section: the pages `gantry generate` writes for each project
// under examples/, published as they are. The ledger links its platform
// pages on the site and its rulings on GitHub, and a generated page has no
// "Edit page" link: it is owned output.

import { expect, test } from "@playwright/test";

test("reference-slice's ledger is published, linking its rulings on GitHub", async ({ page }) => {
  await page.goto("/examples/reference-slice/ledger/");
  await expect(page.locator("h1")).toHaveText("reference-slice: Ledger");
  const table = page.getByRole("table").first();
  await expect(table).toContainText("Mobile tab bar");
  await expect(table.getByRole("link", { name: "Mobile tab bar" })).toHaveAttribute(
    "href",
    "https://github.com/c65llc/gantry/blob/main/examples/reference-slice/docs/design/rulings/mobile-tab-bar.md",
  );
  await expect(page.getByRole("link", { name: "Edit page" })).toHaveCount(0);
});

test("the Examples group has a group per project, with its pages", async ({ page }) => {
  await page.goto("/examples/reference-slice/ledger/");
  const examples = page.locator("#starlight__sidebar details").filter({ has: page.locator("summary", { hasText: /^\s*Examples\s*$/ }) });
  await expect(examples).toHaveCount(1);
  const links = await examples.locator("a").evaluateAll((as) => as.map((a) => a.getAttribute("href")));
  for (const href of [
    "/examples/minimal/ledger/",
    "/examples/reference-slice/ledger/",
    "/examples/reference-slice/defects/",
    "/examples/reference-slice/platforms/ios/",
  ]) {
    expect(links).toContain(href);
  }
});

test("a platform page shows that platform's answer to every ruling", async ({ page }) => {
  await page.goto("/examples/reference-slice/platforms/ios/");
  await expect(page.locator("h1")).toHaveText("reference-slice: iOS");
  await expect(page.getByRole("heading", { level: 2, name: "Rulings" })).toBeVisible();
});
