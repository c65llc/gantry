// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The uijig sites' shared rulings, from ui-jig's site-design base
// (website/gantry.yaml extends it). Each test's title is the ruling's
// assertion, word for word, so `gantry lint` finds it. a11y.spec.ts and
// footer.spec.ts check the same ground across more pages; these are the
// checks every uijig site runs alike.

import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

// The landing page, a docs page, a blog post and the release history: one
// page from each of the site's page kinds.
const PAGES = ["/", "/getting-started/install/", "/blog/introducing-gantry/", "/releases/"];
const SIBLINGS = ["https://starboard.uijig.com/", "https://airframe.uijig.com/"];

test("every page's footer links the two sibling tools and C65", async ({ page }) => {
  for (const path of PAGES) {
    await page.goto(path);
    // The landing page's <footer>, or the docs footer's sibling and credit block.
    for (const href of [...SIBLINGS, "https://c65llc.com"]) {
      const link = page.locator(`:is(body > footer, footer.site-footer, .c65-footer) a[href^="${href}"]`).first();
      await expect(link, `${path} links ${href}`).toBeVisible();
    }
  }
});

test("the calls to action meet their minimum heights", async ({ page }) => {
  await page.goto("/");
  // site-button-height and site-button-compact-height (3.25rem and 2.75rem).
  for (const [selector, min] of [["main a.button:not(.button-small)", 52], ["header a.button-small", 44]] as const) {
    const buttons = page.locator(selector);
    expect(await buttons.count(), selector).toBeGreaterThan(0);
    for (const box of await buttons.evaluateAll((all) => all.map((b) => b.getBoundingClientRect().height))) {
      expect(box, selector).toBeGreaterThanOrEqual(min - 0.5);
    }
  }
});

test("axe finds no violations in dark and light", async ({ browser }) => {
  for (const colorScheme of ["dark", "light"] as const) {
    const context = await browser.newContext({ colorScheme });
    const page = await context.newPage();
    for (const path of PAGES.slice(0, 2)) {
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
        .exclude("site-search button[data-open-modal]")
        .analyze();
      expect(results.violations.map((v) => `${colorScheme} ${path} ${v.id}`)).toEqual([]);
    }
    await context.close();
  }
});

test("the related tools mark this tool and link the other two", async ({ page }) => {
  await page.goto("/");
  const cards = page.locator(".suite-relations a.relation-card");
  await expect(cards).toHaveCount(3);
  await expect(page.locator('.suite-relations a.relation-card[aria-current="page"]')).toHaveClass(/\bgantry\b/);
  for (const href of SIBLINGS) {
    await expect(page.locator(`.suite-relations a.relation-card[href="${href}"]`)).not.toHaveAttribute("aria-current", "page");
  }
});

test("every page has its markdown copy", async ({ request }) => {
  for (const path of PAGES) {
    const response = await request.get(`${path}index.md`);
    expect(response.status(), `${path}index.md`).toBe(200);
    const text = await response.text();
    expect(text, `${path}index.md is markdown`).toMatch(/^(---\n|# )/);
    expect(text).not.toContain("<html");
  }
});

// Pages whose front matter has `art` share their own 1200 by 630 card
// (scripts/content-art.mjs); every other page shares the site's.
const ART_PAGES = new Set(["/blog/introducing-gantry/"]);

test("every page has a 1200 by 630 social card", async ({ page, request }) => {
  for (const path of PAGES) {
    await page.goto(path);
    const image = await page.locator('meta[property="og:image"]').getAttribute("content");
    if (ART_PAGES.has(path)) {
      expect(image, path).toBe(`https://gantry.uijig.com/art/docs${path}card.jpg`);
      await expect(page.locator('meta[property="og:image:width"]')).toHaveAttribute("content", "1200");
      await expect(page.locator('meta[property="og:image:height"]')).toHaveAttribute("content", "630");
    } else expect(image, path).toMatch(/\/social-card\.png$/);
    await expect(page.locator('meta[name="twitter:card"]')).toHaveAttribute("content", "summary_large_image");
  }
  // The card itself, served from this site: its PNG header holds the size.
  const png = await (await request.get("/social-card.png")).body();
  expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([1200, 630]);
});
