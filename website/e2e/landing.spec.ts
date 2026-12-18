// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The landing page (src/pages/index.astro), PR #1's design: its sections and
// copy, the release its quick start names, the navigation into the docs and
// the web app, the copy button, no horizontal scrolling from 320 to 1440 px,
// visible keyboard focus, and nothing that moves under reduced motion.

import { readFileSync } from "node:fs";

import { expect, test } from "@playwright/test";

// Written by scripts/version.mjs during the build: the release the site shows.
const { version } = JSON.parse(readFileSync(new URL("../src/generated/version.json", import.meta.url), "utf8")) as { version: string };
const released = version !== "dev";
const install = `go install github.com/c65llc/gantry/cmd/gantry@${released ? version : "latest"}`;
const COMMANDS = [install, "gantry init --profile minimal", "gantry lint --strict", "gantry generate"];

test("the landing page keeps the design's sections and copy", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle("Gantry — Design decisions that hold");
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Design decisions that hold.", { useInnerText: true });
  await expect(page.locator("main > section:not(.suite-relations) h2")).toHaveText(["One record of what was decided.", "Shipped means seen.", "Moving means measured.", "Review in the app. Or ask an agent.", "From ruling to check.", "Use with your agent.", "Download Gantry."]);
  const h3 = await page.locator("main > section:not(.suite-relations) h3").allInnerTexts();
  expect(h3.slice(0, 19)).toEqual([
    "Keep decisions in Git",
    "Make fixes stick",
    "Run checks in CI",
    "Gate on the comps",
    "Ship only what was seen",
    "Show it in the pull request",
    "Catch drift on a schedule",
    "Gate on the tokens",
    "Trace it from a test",
    "Rule every gesture",
    "Watch it in review",
    "Every ruling on every platform",
    "An agent that drafts the records",
    "A native desktop app",
    "The command line, from the app",
    // The agent section's three steps and its example prompts.
    "Install the command",
    "Install the skills",
    "Connect the MCP server",
    "Then ask",
  ]);
  // The Download section's cards (the visitor's OS comes first), then the
  // command line step.
  expect(h3.slice(19, 22).sort()).toEqual(["Linux", "Windows", "macOS"]);
  expect(h3.slice(22)).toEqual(["Then set up the command line tools"]);
  await expect(page.getByRole("img", { name: /^Gantry's Ledger view/ })).toBeAttached();
  for (const id of ["main", "features", "fidelity", "motion", "app", "workflow", "agents", "download"]) await expect(page.locator(`#${id}`)).toHaveCount(1);
  await expect(page.getByRole("banner")).toHaveCount(1);
  await expect(page.getByRole("main")).toHaveCount(1);
  await expect(page.getByRole("contentinfo")).toHaveCount(1);
  await expect(page.locator("[data-home-visual] .editor img")).toBeVisible();
  await expect(page.locator(".home-checks")).toContainText("gantry lint --strict");
});

test("the landing page's fonts are the brand's, and load", async ({ page }) => {
  await page.goto("/");
  await page.evaluate(() => document.fonts.ready);
  const loaded = await page.evaluate(() => [...document.fonts].filter((f) => f.status === "loaded").map((f) => f.family.replace(/"/g, "")));
  expect(loaded).toEqual(expect.arrayContaining(["Inter", "JetBrains Mono"]));
});

test("the quick start names the release the site was built for", async ({ page }) => {
  await page.goto("/");
  const quickstart = page.locator(".quickstart");
  await expect(quickstart.locator("[data-site-version]")).toHaveText(version);
  await expect(page.getByRole("list", { name: "Quick start commands" }).locator("code")).toHaveText(COMMANDS);
  const download = page.getByRole("link", { name: "Download Gantry" });
  await expect(download).toHaveAttribute("href", "#download");
});

test("the desktop app's downloads are the release's bundles", async ({ page }) => {
  await page.goto("/");
  const bare = version.replace(/^v/, "");
  const files: Record<string, string> = {
    macos: `Gantry_${bare}_aarch64.dmg`,
    windows: `Gantry_${bare}_x64-setup.exe`,
    linux: `Gantry_${bare}_amd64.AppImage`,
  };
  for (const [os, file] of Object.entries(files)) {
    await expect(page.locator(`.download-card[data-os="${os}"] .download-button`)).toHaveAttribute(
      "href",
      released ? `https://github.com/c65llc/gantry/releases/download/${version}/${file}` : "https://github.com/c65llc/gantry/releases/latest",
    );
  }
});

test("the main navigation links into the docs and the web app", async ({ page }) => {
  await page.goto("/");
  const nav = page.getByRole("navigation", { name: "Main navigation" });
  await expect(nav.getByRole("link")).toHaveText(["Features", "Workflow", "Download", "Docs", "App", "GitHub"]);
  await expect(nav.getByRole("link", { name: "Docs" })).toHaveAttribute("href", "/getting-started/install/");
  await expect(nav.getByRole("link", { name: "App" })).toHaveAttribute("href", "/app/");
  await nav.getByRole("link", { name: "Docs" }).click();
  await expect(page).toHaveURL(/\/getting-started\/install\/$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Install");
});

test("the hero opens the app and keeps the install and quick-start routes", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator(".hero .actions").getByRole("link", { name: "Open the app" })).toHaveAttribute("href", "/app/");
  await expect(page.locator(".hero .actions").getByRole("link", { name: "Get started" })).toHaveAttribute("href", "/getting-started/install/");
  await expect(page.locator(".site-header").getByRole("link", { name: "Get started" })).toHaveAttribute("href", "#workflow");
});

test("the copy button copies every quick start command and says so", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  // Located by class: its accessible name changes as it reports.
  const button = page.locator(".quickstart button.copy");
  await expect(button).toHaveAccessibleName("Copy commands");
  await expect(button).toBeVisible();
  await button.click();
  await expect(button).toHaveText("Copied");
  await expect(page.getByRole("status")).toHaveText("Quick start commands copied.");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(COMMANDS.join("\n"));
});

for (const width of [320, 375, 768, 800, 850, 900, 1024, 1440]) {
  for (const path of ["/", "/getting-started/install/"]) {
    test(`${path} has no horizontal scroll at ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(path);
      await page.evaluate(() => document.fonts.ready);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    });
  }
}

test("on a phone every navigation link is visible", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto("/");
  for (const link of await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link").all()) await expect(link).toBeInViewport();
});

test("the keyboard reaches every control in order, down to the Copy button, with visible focus", async ({ page, context }) => {
  // The Copy button shows only where the clipboard can be written.
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  const nav = page.getByRole("navigation", { name: "Main navigation" });
  const link = (name: string) => page.getByRole("link", { name, exact: true });
  const expected = [
    link("Skip to content"), page.getByRole("banner").getByRole("link", { name: "Gantry", exact: true }),
    ...["Features", "Workflow", "Download", "Docs", "App", "GitHub"].map(name => nav.getByRole("link", { name, exact: true })),
    page.locator(".site-header > .button"),
    page.locator(".hero .actions a").nth(0), page.locator(".hero .actions a").nth(1),
    page.locator(".hero .editor"),
    ...[0, 1, 2].map(index => page.locator(".suite-relations .relation-card").nth(index)),
    page.locator(".suite-link"),
    ...["Compare captures with their comps", "shipped-unseen", "A scheduled fidelity pass", "Motion and interactions", "interaction-unasserted", "Open the web app", "The Gantry app", "The agent chat panel", "The desktop app", "Command line tools", "Download Gantry"].map(link),
    page.locator(".quickstart button.copy"),
  ];
  for (const target of expected) {
    await page.keyboard.press("Tab");
    await expect(target).toBeFocused();
    const visible = await target.evaluate(el => {
      const style = getComputedStyle(el);
      return style.outlineStyle !== "none" && style.outlineWidth !== "0px";
    });
    expect(visible).toBe(true);
  }
  // Enter on the focused Copy button copies, as a click does.
  await page.keyboard.press("Enter");
  await expect(page.locator(".quickstart button.copy")).toHaveText("Copied");
});

test("the skip link moves focus to the main content", async ({ page }) => {
  await page.goto("/");
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#main$/);
});

test("with reduced motion, nothing animates or scrolls smoothly", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/");
  const moving = await page.evaluate(() => {
    const found: string[] = [];
    if (getComputedStyle(document.documentElement).scrollBehavior === "smooth") found.push("html scroll-behavior");
    for (const el of document.querySelectorAll<HTMLElement>("body *")) {
      const s = getComputedStyle(el);
      const longest = (v: string) => Math.max(...v.split(",").map((t) => parseFloat(t) * (t.trim().endsWith("ms") ? 1 : 1000)));
      if (s.animationName !== "none" && longest(s.animationDuration) > 10) found.push(`${el.tagName}.${el.className} animation`);
      if (longest(s.transitionDuration) > 10) found.push(`${el.tagName}.${el.className} transition`);
    }
    return found;
  });
  expect(moving).toEqual([]);
});
