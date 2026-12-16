// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Draws the header, thumbnail and link card of every docs page whose front
// matter has `art` (tutorials, guides, blog posts) into public/art/docs/,
// in the design all four uijig sites share (@uijig/site-kit/docs-art).
//
//   node scripts/content-art.mjs           draw what changed (needs Playwright's Chromium)
//   node scripts/content-art.mjs --check   fail if any art is missing or stale (no browser)
//
// Run it after sync-content.sh, which copies the guides into src/content/docs.
import { fileURLToPath } from 'node:url';

import { renderContentArt } from '@uijig/site-kit/art';
import { docsArtPieces } from '@uijig/site-kit/docs-art';

const website = fileURLToPath(new URL('..', import.meta.url));
const check = process.argv.includes('--check');
const pieces = docsArtPieces({ contentDir: `${website}/src/content/docs`, site: 'gantry.uijig.com' });
try {
  const stale = await renderContentArt(pieces, { publicDir: `${website}/public`, check });
  if (check && stale.length) {
    console.error(`content art: stale or missing for ${stale.join(', ')}. Run node website/scripts/content-art.mjs and commit public/art/.`);
    process.exit(1);
  }
  if (check) console.log(`content art: ${pieces.length} page(s) up to date`);
} catch (err) {
  console.error(err.message);
  process.exit(1);
}
