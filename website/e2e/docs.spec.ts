// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The docs (Starlight, synced from docs/ by scripts/sync-content.sh): the
// sidebar's top-level groups in order, a synced page's title, "Edit page" link and
// rewritten links, the brand's logo in each scheme, and the theme switch
// and sidebar working from the keyboard.

import { existsSync } from "node:fs";

import { expect, test, type Page } from "@playwright/test";

const repo = (file: string) => existsSync(new URL(`../../${file}`, import.meta.url));

/** The sidebar's top-level group labels, in order. */
async function groups(page: Page): Promise<string[]> {
  return page.locator("#starlight__sidebar .top-level > li > details > summary").evaluateAll((s) => s.map((e) => e.textContent?.trim() ?? ""));
}

/** The hrefs of the links in the sidebar group with this label. */
async function groupLinks(page: Page, label: string): Promise<string[]> {
  const group = page.locator("#starlight__sidebar details").filter({ has: page.locator("summary", { hasText: new RegExp(`^\\s*${label}\\s*$`) }) });
  await expect(group).toHaveCount(1);
  return group.getByRole("link").evaluateAll((links) => links.map((a) => a.getAttribute("href") ?? ""));
}

test("the sidebar's groups: Getting Started, Use with agents, Tutorials, Concepts, Reference, Rules, Guides, Examples, Blog, then the community pages and More", async ({ page }) => {
  await page.goto("/getting-started/install/");
  const community = ["contributing", "security", "code-of-conduct"].filter((_, i) => repo(["CONTRIBUTING.md", "SECURITY.md", "CODE_OF_CONDUCT.md"][i]!));
  expect(await groups(page)).toEqual(["Getting Started", "Use with agents", "Tutorials", "Concepts", "Reference", "Rules", "Guides", "Examples", "Blog", ...(community.length > 0 ? ["Community"] : []), "More"]);
  expect(await groupLinks(page, "Getting Started")).toEqual(["/getting-started/install/", "/getting-started/first-project/", "/getting-started/ci/"]);
  expect(await groupLinks(page, "Use with agents")).toEqual(
    ["get-started", "command-line", "skills", "mcp", "walkthrough"].map((slug) => `/agents/${slug}/`),
  );
  expect(await groupLinks(page, "Tutorials")).toEqual([
    "/tutorials/",
    ...["ledger", "rulings", "amend", "passes", "compare", "defects", "gates", "motion"].map((slug) => `/tutorials/${slug}/`),
  ]);
  expect(await groupLinks(page, "Concepts")).toEqual([
    "/concepts/rulings-and-cells/",
    "/concepts/defects-and-owes/",
    "/concepts/passes-and-evidence/",
    "/concepts/primers/",
    "/concepts/lint-rungs-and-gates/",
    "/concepts/siblings/",
  ]);
  expect(await groupLinks(page, "Reference")).toEqual(expect.arrayContaining(["/reference/github-action/", "/reference/mcp/", "/reference/core/"]));
  expect(await groupLinks(page, "Guides")).toEqual(expect.arrayContaining(["/guides/agents/", "/guides/app/", "/guides/evidence/", "/guides/vscode/"]));
  expect(await groupLinks(page, "More")).toEqual(["/releases/", "/app/", "/agpl/"]);
});

test("a page synced without front matter takes its # title, once", async ({ page }) => {
  await page.goto("/guides/app/");
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveText("The Gantry app");
  await expect(page).toHaveTitle(/^The Gantry app \| Gantry$/);
});

test("a synced page's Edit page link opens its source under docs/", async ({ page }) => {
  await page.goto("/guides/agents/");
  await expect(page.getByRole("link", { name: "Edit page" })).toHaveAttribute("href", "https://github.com/c65llc/gantry/edit/main/docs/guides/agents.md");
});

test("links between docs pages are site links; links elsewhere in the repository go to GitHub", async ({ page }) => {
  await page.goto("/reference/mcp/");
  await expect(page.locator(".sl-markdown-content a[href='/guides/agents/']").first()).toBeVisible();
  await page.goto("/guides/app/");
  await expect(page.locator(".sl-markdown-content a[href='https://github.com/c65llc/gantry/blob/main/README.md#evidence']")).toHaveCount(1);
  const relative = await page.locator(".sl-markdown-content a[href$='.md'], .sl-markdown-content a[href*='.md#']").evaluateAll((as) =>
    as.map((a) => a.getAttribute("href") ?? "").filter((h) => !h.startsWith("https://")),
  );
  expect(relative).toEqual([]);
});

for (const scheme of ["light", "dark"] as const) {
  test(`the docs show the brand's ${scheme} lockup in the ${scheme} scheme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto("/getting-started/install/");
    const logo = page.locator(".site-title img:visible");
    await expect(logo).toHaveCount(1);
    await expect(logo).toHaveAttribute("alt", "Gantry");
    const src = (await logo.getAttribute("src")) ?? "";
    const body = await (await page.request.get(src)).text();
    // The light lockup draws the word in Midnight, the dark one in mist.
    expect(body).toContain(scheme === "light" ? 'fill="#101e30"' : 'fill="#f5f7f8"');
  });
}

test("the docs use the brand's fonts", async ({ page }) => {
  await page.goto("/getting-started/install/");
  await page.evaluate(() => document.fonts.ready);
  const family = await page.evaluate(() => getComputedStyle(document.body).fontFamily);
  // The shared stack names "Inter Variable" first, then the brand's own "Inter", self-hosted.
  expect(family.split(",").map((f) => f.trim().replace(/"/g, ""))).toContain("Inter");
  const loaded = await page.evaluate(() => [...document.fonts].filter((f) => f.status === "loaded").map((f) => f.family.replace(/"/g, "")));
  expect(loaded).toContain("Inter");
});

test("the theme switch works from the keyboard", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/getting-started/install/");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  const select = page.getByRole("combobox", { name: "Select theme" }).first();
  await select.focus();
  await select.selectOption("dark");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});

test("the keyboard walks the docs page past the header into the sidebar and the content, with visible focus", async ({ page }) => {
  await page.goto("/getting-started/install/");
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeFocused();
  const reached = new Set<string>();
  for (let i = 0; i < 80 && !(reached.has("sidebar") && reached.has("content")); i += 1) {
    await page.keyboard.press("Tab");
    const focus = await page.evaluate(() => {
      const el = document.activeElement as HTMLElement | null;
      if (!el || el === document.body) return { where: "none", outline: "none", what: "" };
      const s = getComputedStyle(el);
      const where = el.closest("header") ? "header" : el.closest("#starlight__sidebar") ? "sidebar" : el.closest(".sl-markdown-content") ? "content" : "other";
      return { where, outline: s.outlineStyle === "none" || s.outlineWidth === "0px" ? "none" : "visible", what: el.outerHTML.slice(0, 80) };
    });
    reached.add(focus.where);
    expect(focus.outline, `focus is visible on ${focus.what}`).toBe("visible");
  }
  expect([...reached]).toEqual(expect.arrayContaining(["header", "sidebar", "content"]));
});

test("docs/specs and docs/superpowers are not published", async ({ request }) => {
  for (const path of ["/specs/", "/superpowers/", "/specs/2026-11-27-gantry-design/"]) {
    expect((await request.get(path)).status()).toBe(404);
  }
});

test("a missing page is the site's not-found page, with status 404", async ({ page }) => {
  const response = await page.goto("/no-such-page/");
  expect(response?.status()).toBe(404);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("404");
  await expect(page).toHaveTitle(/^Page not found \| Gantry$/);
  await expect(page.getByRole("link", { name: "Install Gantry" })).toHaveAttribute("href", "/getting-started/install/");
});
