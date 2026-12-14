// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The C65 credit (@uijig/site-kit C65Credit): the landing page's
// footer and every Starlight page's footer link to https://c65llc.com with
// C65's mark, the mark hidden from assistive technology and the link named
// for C65 LLC. At rest the mark is monochrome, in the link's colour; on hover
// and keyboard focus its "65" turns ember. Both are non-text graphics, so
// each needs 3:1 against the ground behind it (WCAG 1.4.11) in both colour
// schemes.

import { expect, test, type Page } from "@playwright/test";

// C65's ember (#b8653d), c65llc.com's --color-rust.
const EMBER = [184, 101, 61];

const PAGES = ["/", "/getting-started/install/", "/guides/agents/", "/agpl/"];

function luminance([r, g, b]: number[]): number {
  const [R, G, B] = [r, g, b].map((c) => {
    const v = c / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * R + 0.7152 * G + 0.0722 * B;
}

function contrast(a: number[], b: number[]): number {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

/** The fill of one of the mark's shapes and the first opaque background behind the credit, as RGB. */
async function fillAndGround(page: Page, shape: string): Promise<{ fill: number[]; ground: number[] }> {
  return page.evaluate((shape) => {
    const rgb = (s: string) => {
      // Any CSS colour (the site tokens are OKLCH) as sRGB, through a canvas.
      const ctx = Object.assign(document.createElement("canvas"), { width: 1, height: 1 }).getContext("2d")!;
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = s;
      ctx.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
      return a === 255 ? [r!, g!, b!] : [r!, g!, b!, a! / 255];
    };
    const link = document.querySelector('a.c65-credit[href="https://c65llc.com"]')!;
    const fill = rgb(getComputedStyle(link.querySelector(shape)!).fill);
    let el: Element | null = link;
    let ground = [255, 255, 255];
    while (el) {
      const bg = rgb(getComputedStyle(el).backgroundColor);
      if (bg.length === 3 || (bg.length === 4 && bg[3] === 1)) {
        ground = bg.slice(0, 3);
        break;
      }
      el = el.parentElement;
    }
    return { fill: fill.slice(0, 3), ground };
  }, shape);
}

for (const path of PAGES) {
  test(`${path} credits C65 LLC in its footer, with the mark`, async ({ page }) => {
    await page.goto(path);
    const credit = page.locator('a.c65-credit[href="https://c65llc.com"]');
    await expect(credit).toHaveCount(1);
    await expect(credit).toBeVisible();
    await expect(credit).toHaveAccessibleName(/C65 LLC/);
    await expect(credit).toHaveAttribute("rel", /noopener/);
    const mark = credit.locator("svg.c65-mark");
    await expect(mark).toBeVisible();
    await expect(mark).toHaveAttribute("aria-hidden", "true");
    await expect(mark).toHaveAttribute("viewBox", "89.8 156 280.4 148.4");
  });

  for (const colorScheme of ["light", "dark"] as const) {
    test(`${path}'s C65 mark is monochrome at rest, with 3:1 contrast in the ${colorScheme} scheme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
      await page.goto(path);
      const c = await fillAndGround(page, ".c65-mark path:not(.c65-ember)");
      const ember = await fillAndGround(page, ".c65-ember");
      expect(ember.fill).toEqual(c.fill);
      expect(contrast(c.fill, c.ground)).toBeGreaterThanOrEqual(3);
    });

    test(`${path}'s C65 mark shows its colours on hover and focus, with 3:1 contrast in the ${colorScheme} scheme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
      await page.goto(path);
      const credit = page.locator('a.c65-credit[href="https://c65llc.com"]');
      await credit.hover();
      const hovered = await fillAndGround(page, ".c65-ember");
      expect(hovered.fill).toEqual(EMBER);
      expect(contrast(hovered.fill, hovered.ground)).toBeGreaterThanOrEqual(3);
      await page.mouse.move(0, 0);
      await credit.focus();
      await page.keyboard.press("Shift+Tab");
      await page.keyboard.press("Tab");
      await expect(credit).toBeFocused();
      expect((await fillAndGround(page, ".c65-ember")).fill).toEqual(EMBER);
    });
  }
}

test("the landing page's footer links the siblings, the blog, releases, GitHub and llms.txt", async ({ page }) => {
  await page.goto("/");
  const footer = page.getByRole("contentinfo");
  const siblings = footer.getByRole("navigation", { name: "Footer navigation" }).getByRole("link");
  await expect(siblings).toHaveText(["Starboard", "Airframe", "Blog", "Releases", "GitHub", "llms.txt"]);
});

// The sibling uijig tools (src/components/Siblings.astro): every docs page's
// footer and the landing page's footer navigation link both siblings' sites.
const SIBLINGS: [string, string][] = [
  ["Starboard", "https://starboard.uijig.com/"],
  ["Airframe", "https://airframe.uijig.com/"],
];

for (const path of PAGES.filter((p) => p !== "/")) {
  test(`${path} links the sibling tools' sites in its footer`, async ({ page }) => {
    await page.goto(path);
    const links = page.getByRole("navigation", { name: "Sibling tools" }).getByRole("link");
    await expect(links).toHaveText(SIBLINGS.map(([name]) => name));
    for (const [name, href] of SIBLINGS) {
      await expect(links.filter({ hasText: name })).toHaveAttribute("href", href);
    }
    await expect(page.getByRole("link", { name: "See all three tools on one project" })).toHaveAttribute(
      "href",
      "https://uijig.com/walkthroughs/end-to-end/",
    );
  });
}

test("the landing page's footer links the sibling tools' sites", async ({ page }) => {
  await page.goto("/");
  const nav = page.getByRole("contentinfo").getByRole("navigation", { name: "Footer navigation" });
  for (const [name, href] of SIBLINGS) {
    await expect(nav.getByRole("link", { name, exact: true })).toHaveAttribute("href", href);
  }
});
