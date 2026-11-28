// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The site's pages run under their hash-based Content-Security-Policy
// (public/_headers, rendered by scripts/csp-postbuild.mjs) without a single
// violation: the landing page with its bundled copy script, the docs, and
// the docs' search. Cloudflare Web Analytics' beacon, which Cloudflare adds
// at the edge, is allowed on them. No docs page registers a service worker.

import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

/**
 * Watches the page for CSP violations: console errors that name the policy,
 * and securitypolicyviolation events, which an init script records in the
 * page (it runs before any of the page's own scripts, in every document).
 * Call the returned function once the page has settled; it returns every
 * violation seen so far in the current document plus all console reports.
 */
async function watchCsp(page: Page): Promise<() => Promise<string[]>> {
  const consoleReports: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error" && /Content Security Policy|Content-Security-Policy/i.test(msg.text())) consoleReports.push(msg.text());
  });
  await page.addInitScript(() => {
    const seen: string[] = [];
    (window as unknown as { __cspViolations: string[] }).__cspViolations = seen;
    document.addEventListener("securitypolicyviolation", (e) => {
      seen.push(`${e.effectiveDirective} blocked ${e.blockedURI || "inline"} (${e.sourceFile}:${e.lineNumber})`);
    });
  });
  return async () => {
    const events = await page.evaluate(() => (window as unknown as { __cspViolations?: string[] }).__cspViolations ?? []);
    return [...consoleReports, ...events];
  };
}

test("a docs page registers no service worker and is not controlled by one", async ({ page }) => {
  await page.goto("/getting-started/install/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Install");
  // Give any registration a chance to happen before looking.
  await page.waitForLoadState("networkidle");
  const state = await page.evaluate(async () => ({
    registrations: (await navigator.serviceWorker.getRegistrations()).length,
    controlled: navigator.serviceWorker.controller !== null,
  }));
  expect(state).toEqual({ registrations: 0, controlled: false });
});

// The watcher itself: an inline script the CSP has no hash for is reported.
test("the CSP watcher sees a violation", async ({ page }) => {
  const violations = await watchCsp(page);
  await page.goto("/");
  await page.evaluate(() => {
    const s = document.createElement("script");
    s.textContent = "window.__notAllowed = 1;";
    document.head.append(s);
  });
  await expect.poll(async () => (await violations()).some((v) => v.startsWith("script-src"))).toBe(true);
});

for (const path of ["/", "/getting-started/install/", "/concepts/rulings-and-cells/", "/guides/agents/", "/rules/ruling-cell-blank/", "/examples/reference-slice/ledger/", "/agpl/"]) {
  test(`${path} runs under the CSP with no violation`, async ({ page }) => {
    const violations = await watchCsp(page);
    const response = await page.goto(path);
    expect(response?.status()).toBe(200);
    expect(response?.headers()["content-security-policy"] ?? "").toContain("default-src 'self'");
    await page.waitForLoadState("networkidle");
    expect(await violations()).toEqual([]);
  });
}

test("docs search (Pagefind) works under the CSP", async ({ page }) => {
  const violations = await watchCsp(page);
  await page.goto("/getting-started/install/");
  await page.getByRole("button", { name: "Search" }).click();
  await page.getByRole("dialog", { name: "Search" }).getByRole("textbox", { name: "Search" }).fill("defect-closed-owing");
  await expect(page.locator(".pagefind-ui__result").first()).toBeVisible();
  expect(await violations()).toEqual([]);
});

// Cloudflare Web Analytics: Cloudflare adds its beacon to HTML at the edge,
// so the local server never sends it. These tests add it as Cloudflare does
// and stand in for Cloudflare's two origins.
const BEACON = "https://static.cloudflareinsights.com/beacon.min.js";
const REPORTS = "https://cloudflareinsights.com/cdn-cgi/rum";

/** Adds Cloudflare's beacon tag to every HTML document, and stubs the beacon and its reports. */
async function injectBeacon(page: Page): Promise<void> {
  await page.route(BEACON, (route) =>
    route.fulfill({
      contentType: "text/javascript",
      body: `fetch(${JSON.stringify(REPORTS)}, { method: "POST", body: "{}" }).then(() => { window.__beaconReported = true; });`,
    }),
  );
  await page.route(REPORTS, (route) => route.fulfill({ status: 204, headers: { "Access-Control-Allow-Origin": "*" } }));
  await page.route(
    (url) => url.origin === new URL(page.url() || "http://localhost").origin || url.hostname === "localhost" || url.hostname === "127.0.0.1",
    async (route) => {
      if (route.request().resourceType() !== "document") return route.continue();
      const response = await route.fetch();
      const html = await response.text();
      const tag = `<script defer src="${BEACON}" data-cf-beacon='{"token":"test"}'></script>`;
      await route.fulfill({ response, body: html.replace("</body>", `${tag}</body>`) });
    },
  );
}

test("the site's pages allow Cloudflare Web Analytics' beacon and its reports", async ({ page }) => {
  const violations = await watchCsp(page);
  await injectBeacon(page);
  await page.goto("/getting-started/install/");
  await page.waitForFunction(() => (window as unknown as { __beaconReported?: boolean }).__beaconReported === true);
  expect(await violations()).toEqual([]);
});
