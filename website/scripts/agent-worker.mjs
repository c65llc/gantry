#!/usr/bin/env node
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// agent-worker.mjs — after `astro build` (and csp-postbuild): write the
// Worker that serves agents markdown into website/dist-worker/, and check
// website/deploy/wrangler.jsonc's run_worker_first against the built site.
//
// The `gantry` Worker answers a request whose Accept header prefers
// text/markdown with the page's markdown copy (dist/**/index.md, written by
// @sagegrouse/astro's agentMarkdown) at the page's own URL; every other
// request gets the static asset, as before. `live` has no node_modules
// beyond wrangler, so the Worker is copied as plain ES modules
// (@uijig/site-kit/agent-worker), which site.yml uploads beside the site
// and publish.yml puts in `live`'s worker/. docs/releasing.md, "Publishing
// the website".

import { readFileSync, rmSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { runWorkerFirst, writeAgentWorker } from '@uijig/site-kit/agent-worker';

const website = new URL('..', import.meta.url);
const dist = fileURLToPath(new URL('dist/', website));
const outDir = fileURLToPath(new URL('dist-worker/', website));

rmSync(outDir, { recursive: true, force: true });
const files = writeAgentWorker(outDir, {
  workerModule: fileURLToPath(import.meta.resolve('@sagegrouse/astro/worker')),
});

// wrangler.jsonc is JSON with // comments (none inside strings here).
const wranglerText = readFileSync(new URL('deploy/wrangler.jsonc', website), 'utf8');
const wrangler = JSON.parse(wranglerText.replace(/^\s*\/\/.*$/gm, ''));
const patterns = wrangler.assets?.run_worker_first;
if (!Array.isArray(patterns) || patterns[0] !== '/*') {
  throw new Error('deploy/wrangler.jsonc: assets.run_worker_first must start with "/*"');
}
const exclude = patterns.slice(1).map((pattern) => {
  if (!pattern.startsWith('!')) throw new Error(`deploy/wrangler.jsonc: run_worker_first "${pattern}" is not an exclusion`);
  return pattern.slice(1);
});
// Refuses an excluded folder that holds a markdown copy.
runWorkerFirst(dist, exclude);
if (wrangler.main !== './worker/index.js' || wrangler.assets?.binding !== 'ASSETS') {
  throw new Error('deploy/wrangler.jsonc: main must be "./worker/index.js" and assets.binding "ASSETS"');
}

console.log(`agent-worker: wrote ${files.length} file(s) to dist-worker/: ${files.join(', ')}`);
