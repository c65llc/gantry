// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Replays the tutorials' screenshot tours (website/tours/<slug>/tour.yaml)
// against the web app built from this checkout and writes
// public/tutorials/<slug>/<id>.webp. Build the app first (make wasm web-install, then
// cd web && pnpm build), then:
//
//   node website/scripts/tutorial-tours.mjs                 every tutorial
//   node website/scripts/tutorial-tours.mjs --tour ledger   one tutorial
//   node website/scripts/tutorial-tours.mjs --list          the shots, nothing captured
//
// The tour format and runner are the site kit's (@uijig/site-kit/tours);
// the tours open uijig.com's Ninefold (sudoku) example pinned at one ui-jig commit.
// Run node website/scripts/content-art.mjs afterwards: art inlines the shots.
import { fileURLToPath } from 'node:url';

import { runToursCli } from '@uijig/site-kit/tours';

await runToursCli({
  root: fileURLToPath(new URL('../..', import.meta.url)),
  toursDir: 'website/tours',
  outDir: 'website/public/tutorials',
  apps: { gantry: 'web/app/dist' },
  appsHint: 'build it with cd web && pnpm build',
});
