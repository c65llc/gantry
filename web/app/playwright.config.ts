// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The e2e tests run against `vite preview` of the production build (run
// `pnpm build` first), served under /app/ as it will be deployed, with the
// build's Content-Security-Policy in force. Chromium edits in place; WebKit
// and Firefox are the view-only path. WebKit runs every spec; Firefox runs
// the specs of what it is supported for (view-only use): opening, the
// view-only download, offline, axe on every route, and the spec pinning
// e2e/test.ts's workaround for a Gecko crash under Playwright
// (e2e/firefox-aria-reflection.spec.ts). The perf spec, Chromium's, runs
// last and alone, in its own project.

import { defineConfig, devices } from "@playwright/test";

// GANTRY_E2E_PORT moves the preview server, so that two checkouts can run
// the e2e at once: each would otherwise reuse the other's server, and test
// the other's build.
const port = Number(process.env["GANTRY_E2E_PORT"] ?? "") || 4174;

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env["CI"],
  reporter: process.env["CI"] ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: `http://localhost:${port}/app/`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] }, testIgnore: ["perf.spec.ts"] },
    { name: "webkit", use: { ...devices["Desktop Safari"] }, testIgnore: ["perf.spec.ts"] },
    {
      name: "firefox",
      use: { ...devices["Desktop Firefox"] },
      testMatch: ["open.spec.ts", "motion-helper.spec.ts", "readonly-download.spec.ts", "pending-panel.spec.ts", "offline.spec.ts", "a11y.spec.ts", "firefox-aria-reflection.spec.ts"],
    },
    // The perf spec times the app by the wall clock, so it runs alone, once
    // every other project is done: run beside them, the machine's load is
    // in its number.
    // Nor is it traced: a trace snapshots the DOM on the page's main
    // thread, a few thousand cells' worth at the throttled rate, and the
    // clock counted it (some 150 ms of a 540 ms run).
    {
      name: "perf",
      use: { ...devices["Desktop Chrome"], trace: "off" },
      testMatch: ["perf.spec.ts"],
      dependencies: ["chromium", "webkit", "firefox"],
    },
  ],
  webServer: {
    command: `pnpm exec vite preview --port ${port} --strictPort`,
    url: `http://localhost:${port}/app/`,
    reuseExistingServer: !process.env["CI"],
  },
});
