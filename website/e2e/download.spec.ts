// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The landing page's Download section (src/components/DesktopDownload.astro):
// a card per OS with its download and install steps, the visitor's OS
// marked and first, nothing marked on a phone, and GitHub Releases as one
// secondary link.

import { expect, test } from "@playwright/test";

const UA = {
  macos: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
  windows: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
  linux: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
  iphone: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1",
};

const order = (page: import("@playwright/test").Page) =>
  page.locator(".download-card").evaluateAll((cards) => cards.map((c) => (c as HTMLElement).dataset["os"]));

for (const os of ["macos", "windows", "linux"] as const) {
  test.describe(`on ${os}`, () => {
    test.use({ userAgent: UA[os] });
    test.beforeEach(async ({ page }) => {
      // A mocked user agent also needs matching platform hints on macOS runners.
      await page.addInitScript(platform => {
        Object.defineProperty(navigator, 'platform', { value: platform });
        Object.defineProperty(navigator, 'userAgentData', { value: { platform, mobile: false } });
      }, { macos: 'MacIntel', windows: 'Win32', linux: 'Linux x86_64' }[os]);
    });
    test(`puts the ${os} download first and marks it`, async ({ page }) => {
      await page.goto("/#download");
      await expect(page.locator(".download-card").first()).toHaveAttribute("data-os", os);
      await expect(page.locator(".download-card-detected")).toHaveCount(1);
      await expect(page.locator(".download-card-detected")).toHaveAttribute("data-os", os);
      await expect(page.locator("[data-download-detected]")).toBeVisible();
    });
  });
}

test.describe("on a phone", () => {
  test.use({ userAgent: UA.iphone });
  test("marks nothing and keeps the order", async ({ page }) => {
    await page.goto("/#download");
    expect(await order(page)).toEqual(["macos", "windows", "linux"]);
    await expect(page.locator(".download-card-detected")).toHaveCount(0);
    await expect(page.locator("[data-download-detected]")).toBeHidden();
  });
});

test("every card downloads from GitHub Releases and has install steps", async ({ page }) => {
  await page.goto("/");
  const version = await page.locator("[data-site-version]").first().getAttribute("data-site-version");
  for (const os of ["macos", "windows", "linux"]) {
    const card = page.locator(`.download-card[data-os="${os}"]`);
    const href = await card.locator(".download-button").getAttribute("href");
    expect(href).toMatch(
      version === "dev"
        ? /^https:\/\/github\.com\/c65llc\/gantry\/releases\/latest$/
        : new RegExp(`^https://github\\.com/c65llc/gantry/releases/download/${version}/Gantry_`),
    );
    expect(await card.locator(".download-steps > li").count()).toBeGreaterThan(1);
  }
  await expect(page.getByRole("link", { name: "All releases" })).toHaveAttribute("href", "https://github.com/c65llc/gantry/releases");
  await expect(page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Download" })).toHaveAttribute("href", "#download");
});

test("the download section walks through setting up the command line tools", async ({ page }) => {
  await page.goto("/");
  const next = page.locator("#download .download-next");
  await expect(next.getByRole("heading", { level: 3 })).toHaveText("Then set up the command line tools");
  await expect(next).toContainText("Install Command Line Tools…");
  await expect(next.locator(".download-command")).toHaveText("gantry version");
  await expect(next.getByRole("link", { name: "What it installs, and where" })).toHaveAttribute("href", "/guides/desktop/#command-line-tools");
});
