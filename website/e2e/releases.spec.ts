// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The release history (/releases/) and its feed (/releases/rss.xml), both
// built from the repository's GitHub releases (scripts/releases.mjs): every
// entry links to its release on GitHub.

import { expect, test } from "@playwright/test";

const RELEASE = /^https:\/\/github\.com\/c65llc\/gantry\/releases\/tag\/v\d+\.\d+\.\d+/;

test("the release history links every release to GitHub, newest first", async ({ page }) => {
  await page.goto("/releases/");
  await expect(page.locator("h1")).toHaveText("Release history");
  const headings = page.locator("section.release h2 a");
  expect(await headings.count()).toBeGreaterThan(0);
  for (const href of await headings.evaluateAll((links) => links.map((a) => a.getAttribute("href") ?? ""))) {
    expect(href).toMatch(RELEASE);
  }
  const dates = await page.locator("section.release time").evaluateAll((times) => times.map((t) => t.getAttribute("datetime") ?? ""));
  expect(dates).toEqual([...dates].sort().reverse());
  await expect(page.getByRole("link", { name: "release feed (RSS)" })).toHaveAttribute("href", "/releases/rss.xml");
});

test("the release feed is RSS whose items link to GitHub releases", async ({ request }) => {
  const res = await request.get("/releases/rss.xml");
  expect(res.ok()).toBe(true);
  const xml = await res.text();
  expect(xml).toContain("<title>Gantry releases</title>");
  const links = [...xml.matchAll(/<item>[\s\S]*?<link>([^<]+)<\/link>/g)].map((m) => m[1]);
  expect(links.length).toBeGreaterThan(0);
  for (const link of links) expect(link).toMatch(RELEASE);
});

test("the landing page and the docs advertise both feeds", async ({ page }) => {
  for (const path of ["/", "/getting-started/install/"]) {
    await page.goto(path);
    await expect(page.locator('link[rel="alternate"][type="application/rss+xml"][href$="/releases/rss.xml"]')).toHaveCount(1);
    await expect(page.locator('link[rel="alternate"][type="application/rss+xml"][href$="/blog/rss.xml"]')).toHaveCount(1);
  }
});
