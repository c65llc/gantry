// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The rule pages (scripts/rule-pages.mjs) and the JSON Schemas: a rule page
// is titled by its ID and described by its summary, heads with its rung,
// kind and default, and edits its docs/rules source; the Rules group in the
// sidebar starts collapsed; a docs link to a rule reaches its page; the
// docs URL a finding carries resolves; and each schema is served at its $id.

import { execFileSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { expect, test } from "@playwright/test";

const repo = fileURLToPath(new URL("../../", import.meta.url));
const bin = process.env["GANTRY_BIN"] ?? `${repo}bin/gantry`;

type Rule = { id: string; rung: string; kind: string; default: string; summary: string; docs: string };
const rules = (JSON.parse(execFileSync(bin, ["rules", "--json"], { encoding: "utf8" })) as { rules: Rule[] }).rules;
const rule = rules.find((r) => r.id === "ruling-cell-blank")!;

test("a rule page is titled by its ID and described by its summary", async ({ page }) => {
  await page.goto("/rules/ruling-cell-blank/");
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveText("ruling-cell-blank");
  await expect(page).toHaveTitle("ruling-cell-blank | Gantry");
  await expect(page.locator('meta[name="description"]')).toHaveAttribute("content", rule.summary);
  await expect(page.locator(".sl-markdown-content")).toContainText(`Rung ${rule.rung} · ${rule.kind} · default ${rule.default}`);
  for (const h of ["What it catches", "Why", "Fix", "Example"]) await expect(page.getByRole("heading", { level: 2, name: h })).toBeVisible();
  await expect(page.getByRole("link", { name: "Edit page" })).toHaveAttribute("href", "https://github.com/c65llc/gantry/edit/main/docs/rules/ruling-cell-blank.md");
});

test("a finding's docs URL is a page on the site", async ({ request }) => {
  const docs = new URL(rule.docs);
  expect(docs.origin).toBe("https://gantry.c65llc.com");
  expect((await request.get(docs.pathname)).status()).toBe(200);
});

test("the Rules group lists every rule and starts collapsed", async ({ page }) => {
  await page.goto("/getting-started/install/");
  const group = page.locator("#starlight__sidebar details").filter({ has: page.locator("summary", { hasText: /^\s*Rules\s*$/ }) });
  await expect(group).toHaveCount(1);
  await expect(group).not.toHaveAttribute("open", /.*/);
  const links = await group.locator("a").evaluateAll((as) => as.map((a) => a.getAttribute("href")));
  for (const r of rules) expect(links).toContain(`/rules/${r.id}/`);
  // On a rule's own page the group is open, with that rule current.
  await page.goto("/rules/ruling-cell-blank/");
  await expect(group).toHaveAttribute("open", "");
  await expect(group.getByRole("link", { name: "ruling-cell-blank" })).toHaveAttribute("aria-current", "page");
});

test("a docs link to a rule reaches its page", async ({ page }) => {
  await page.goto("/concepts/rulings-and-cells/");
  const link = page.locator(".sl-markdown-content a[href='/rules/ruling-cell-blank/']").first();
  await link.click();
  await expect(page.locator("h1")).toHaveText("ruling-cell-blank");
});

const schemas = readdirSync(`${repo}internal/schema`).filter((f) => f.endsWith(".schema.json"));

for (const file of schemas) {
  const kind = file.replace(/\.schema\.json$/, "");
  test(`the ${kind} schema is served at its $id, byte for byte`, async ({ request }) => {
    const source = readFileSync(`${repo}internal/schema/${file}`);
    const id = new URL((JSON.parse(source.toString("utf8")) as { $id: string }).$id);
    const response = await request.get(id.pathname);
    expect(response.status()).toBe(200);
    expect(response.headers()["content-type"]).toContain("application/json");
    expect(Buffer.from(await response.body()).equals(source)).toBe(true);
  });
}
