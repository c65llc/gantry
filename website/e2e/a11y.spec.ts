// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// WCAG 2.2 AA: axe finds no violation on the landing page, one page of each
// docs section (a rule page and an example's ledger among them), the licence
// page and the not-found page, in the light and the dark colour scheme
// (the docs follow the visitor's preference; the landing page is dark in
// both).

import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const PAGES = [
  "/",
  "/getting-started/install/",
  "/concepts/rulings-and-cells/",
  "/reference/github-action/",
  "/guides/agents/",
  "/rules/ruling-cell-blank/",
  "/examples/reference-slice/ledger/",
  "/blog/",
  "/blog/introducing-gantry/",
  "/releases/",
  "/agpl/",
  "/no-such-page/",
];
// Starlight's search button is left out, and only it: axe's experimental
// label-content-name-mismatch rule flags it because its name, "Search", the
// word it shows, does not also hold the ⌘K shortcut hint beside it. The
// button is Starlight's own component.
const STARLIGHT_SEARCH = "site-search button[data-open-modal]";
const TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22a", "wcag22aa"];

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`${colorScheme} scheme`, () => {
    test.use({ colorScheme });
    for (const path of PAGES) {
      test(`${path} has no axe violations`, async ({ page }) => {
        await page.goto(path);
        await page.waitForLoadState("networkidle");
        // Expressive Code's script makes a code block that scrolls focusable
        // when the browser is idle, which a busy machine puts off until after
        // the network is quiet. A block it never reaches still fails here.
        await expect
          .poll(() => page.locator(".expressive-code pre").evaluateAll((blocks) =>
            blocks.filter((pre) => pre.scrollWidth > pre.clientWidth && !pre.hasAttribute("tabindex")).length), { message: "code blocks that scroll and take no focus" })
          .toBe(0);
        const results = await new AxeBuilder({ page }).withTags(TAGS).exclude(STARLIGHT_SEARCH).analyze();
        const summary = results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`);
        expect(summary).toEqual([]);
      });
    }
  });
}
