#!/usr/bin/env node
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// capture.command for this repo: screenshots each shot in the plan
// starboard capture writes, from the built site (make site) served the way
// Cloudflare Pages serves it.
//
// Usage: starboard capture [--pass N]   (runs: node scripts/capture.mjs)

import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const root = resolve(fileURLToPath(new URL('..', import.meta.url)));
// @playwright/test is what website/package.json declares; it re-exports chromium.
const require = createRequire(join(root, 'website', 'package.json'));
const { chromium } = require('@playwright/test');

const planFile = process.env.STARBOARD_CAPTURE_PLAN;
if (!planFile) throw new Error('run me through starboard capture: STARBOARD_CAPTURE_PLAN is not set');
const plan = JSON.parse(readFileSync(planFile, 'utf8'));
if (!existsSync(join(root, 'website', 'dist', 'index.html'))) {
  throw new Error('website/dist is not built: run make site');
}

// Where each screen lives, and what shows it has rendered.
const routes = {
  'site.home': { path: '/' },
  'site.app': { path: '/app/', ready: { role: 'button', name: /Open folder/ } },
  'site.not-found': { path: '/no-such-page/' },
};

const port = 4400 + Math.floor(Math.random() * 500);
const server = spawn(process.execPath, [join(root, 'website', 'e2e', 'server.mjs'), '--port', String(port)], { stdio: 'inherit' });
const base = `http://localhost:${port}`;
let browser;
let failed = 0;
try {
  for (let i = 0; ; i++) {
    try { await fetch(base + '/'); break; } catch { if (i > 100) throw new Error('the site server did not start'); }
    await new Promise((r) => setTimeout(r, 100));
  }
  browser = await chromium.launch();
  for (const shot of plan.shots) {
    const route = routes[shot.screen];
    if (!route) {
      console.error(`capture: no route for ${shot.screen}; add one to scripts/capture.mjs`);
      failed++;
      continue;
    }
    const context = await browser.newContext({
      viewport: { width: shot.width, height: shot.height },
      colorScheme: plan.appearance === 'dark' ? 'dark' : 'light',
      reducedMotion: 'reduce',
    });
    const page = await context.newPage();
    try {
      await page.goto(base + route.path);
      if (route.ready) await page.getByRole(route.ready.role, { name: route.ready.name }).first().waitFor({ timeout: 30_000 });
      await page.waitForLoadState('networkidle');
      await page.evaluate(() => document.fonts.ready);
      const out = join(root, shot.file);
      mkdirSync(dirname(out), { recursive: true });
      // Every release changes the version the pages print, which is not
      // drift: shoot each vX.Y.Z as vX.Y.Z, so comps and captures agree.
      await page.evaluate(() => {
        const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          if (/\bv\d+\.\d+\.\d+\b/.test(n.data)) n.data = n.data.replace(/\bv\d+\.\d+\.\d+\b/g, 'vX.Y.Z');
        }
      });
      await page.screenshot({ path: out });
      console.error(`capture: ${shot.file}`);
    } catch (err) {
      console.error(`capture: ${shot.screen}: ${err.message}`);
      failed++;
    } finally {
      await context.close();
    }
  }
} finally {
  await browser?.close();
  server.kill();
}
process.exit(failed > 0 ? 1 : 0);
