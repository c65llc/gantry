// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The blog: website/blog/, published by starlight-blog at /blog/ with its
// feed at /blog/rss.xml. The sidebar's Blog group lists every published post
// (scripts/blog-sidebar.mjs) and each post's "Edit page" opens its source.

import { fileURLToPath } from "node:url";

import { expect, test } from "@playwright/test";

import { blogPosts } from "../scripts/blog-sidebar.mjs";

const blogDir = fileURLToPath(new URL("../blog/", import.meta.url));
const posts: { slug: string; title: string }[] = blogPosts(blogDir);

test("the Blog group links every published post, newest first", async ({ page }) => {
  expect(posts.length).toBeGreaterThan(0);
  await page.goto("/getting-started/install/");
  const group = page.locator("#starlight__sidebar details").filter({ has: page.locator("summary", { hasText: /^\s*Blog\s*$/ }) });
  await expect(group).toHaveCount(1);
  const hrefs = await group.getByRole("link").evaluateAll((links) => links.map((a) => a.getAttribute("href") ?? ""));
  expect(hrefs).toEqual(["/blog/", ...posts.map((p) => `/blog/${p.slug}/`)]);
});

test("every post is published, and its Edit page link opens its source", async ({ page }) => {
  for (const post of posts) {
    await page.goto(`/blog/${post.slug}/`);
    await expect(page.locator("h1")).toHaveText(post.title);
    await expect(page.getByRole("link", { name: "Edit page" })).toHaveAttribute(
      "href",
      `https://github.com/c65llc/gantry/edit/main/website/blog/${post.slug}/index.md`,
    );
  }
});

test("the blog feed is RSS with an item per post", async ({ request }) => {
  const res = await request.get("/blog/rss.xml");
  expect(res.ok()).toBe(true);
  const xml = await res.text();
  for (const post of posts) expect(xml).toContain(`<link>https://gantry.uijig.com/blog/${post.slug}/</link>`);
});
