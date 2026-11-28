// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The web app at /app/ inside the site (ported from Starboard's
// site-app.spec.ts): it loads under its own Content-Security-Policy and only
// that one, its service worker is scoped to /app/ and nothing else, "Try the
// example" opens reference-slice and shows its ledger, a new deploy of it
// shows the "Update available" prompt, and Cloudflare's beacon is kept out.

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

/** The header's lint summary, by its accessible name ("Lint: 0 errors, 0 warnings"). */
const lintPill = (page: Page, name: RegExp) => page.getByRole("banner").getByRole("link", { name });

test("/app/ loads the app under its own CSP only, its worker scoped to /app/", async ({ page }) => {
  const violations = await watchCsp(page);
  const response = await page.goto("/app/");
  const csp = response?.headers()["content-security-policy"] ?? "";
  // One policy: the site's is detached, so its directives are not joined in.
  expect(csp).not.toContain(", ");
  expect(csp).toContain("'wasm-unsafe-eval'");
  expect(csp).toContain("worker-src 'self'");
  expect(csp).toContain("img-src 'self' data: blob:");
  expect(csp).not.toContain("cloudflareinsights");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Open a Gantry project");

  const scope = await page.evaluate(async () => (await navigator.serviceWorker.ready).scope);
  expect(new URL(scope).pathname).toBe("/app/");
  const scopes = await page.evaluate(async () => (await navigator.serviceWorker.getRegistrations()).map((r) => new URL(r.scope).pathname));
  expect(scopes).toEqual(["/app/"]);
  expect(await violations()).toEqual([]);
});

test("the site's pages do not get the app's policy", async ({ request }) => {
  const csp = (await request.get("/getting-started/install/")).headers()["content-security-policy"] ?? "";
  expect(csp).not.toContain("blob:");
  expect(csp).not.toContain("worker-src");
});

test("Try the example opens reference-slice and shows its ledger, under the CSP", async ({ page }) => {
  const violations = await watchCsp(page);
  await page.goto("/app/");
  await page.getByRole("button", { name: "Try the example" }).click();
  await expect(page).toHaveURL(/\/app\/#\/ledger$/);
  await expect(page.getByRole("banner")).toContainText("reference-slice");
  await expect(lintPill(page, /0 errors, 0 warnings/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ledger");
  const rulings = page.getByRole("main").getByRole("table", { name: "Rulings" });
  await expect(rulings).toBeVisible();
  await expect(rulings.getByRole("link", { name: "mobile-tab-bar", exact: true })).toBeVisible();
  expect(await violations()).toEqual([]);
});

test("the app's WebAssembly core is served as application/wasm", async ({ request }) => {
  const response = await request.get("/app/core/gantry.wasm");
  expect(response.status()).toBe(200);
  expect(response.headers()["content-type"]).toBe("application/wasm");
});

test("the app's worker does not control the site's pages after /app/ was opened", async ({ page }) => {
  await page.goto("/app/");
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await page.goto("/getting-started/install/");
  const controlled = await page.evaluate(() => navigator.serviceWorker.controller !== null);
  expect(controlled).toBe(false);
});

test("a new deploy of the app's service worker shows the Update available prompt", async ({ page, request }) => {
  await page.goto("/app/");
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await page.reload();
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
  await expect(page.getByText("Update available")).toHaveCount(0);

  // The server now sends a changed sw.js, as after a deploy; the app's
  // update check finds it, the new worker installs and waits (registerType
  // "prompt"), and the toast asks before reloading.
  expect((await request.get("/__test/bump-sw")).status()).toBe(204);
  await page.evaluate(async () => {
    const registration = await navigator.serviceWorker.getRegistration();
    await registration?.update();
  });
  await expect(page.getByText("Update available")).toBeVisible();
  await expect(page.getByRole("button", { name: "Reload" })).toBeVisible();
});

// Cloudflare Web Analytics: Cloudflare adds its beacon to HTML at the edge,
// so the local server never sends it. This adds it as Cloudflare would.
const BEACON = "https://static.cloudflareinsights.com/beacon.min.js";

test("/app/ asks Cloudflare not to add the beacon, and its policy blocks it if added anyway", async ({ page }) => {
  const response = await page.request.get("/app/");
  expect(response.headers()["cache-control"]).toContain("no-transform");

  const violations = await watchCsp(page);
  let fetched = false;
  await page.route(BEACON, (route) => {
    fetched = true;
    return route.fulfill({ contentType: "text/javascript", body: "window.__beaconRan = true;" });
  });
  await page.route(
    (url) => url.hostname === "localhost",
    async (route) => {
      if (route.request().resourceType() !== "document") return route.continue();
      const res = await route.fetch();
      const html = (await res.text()).replace("</body>", `<script defer src="${BEACON}"></script></body>`);
      await route.fulfill({ response: res, body: html });
    },
  );
  await page.goto("/app/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Open a Gantry project");
  await expect.poll(async () => (await violations()).some((v) => v.includes("cloudflareinsights"))).toBe(true);
  expect(fetched).toBe(false);
  expect(await page.evaluate(() => (window as unknown as { __beaconRan?: boolean }).__beaconRan)).toBeUndefined();
});
