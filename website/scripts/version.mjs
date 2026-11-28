#!/usr/bin/env node
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// version.mjs — the one Gantry version the site shows: on the landing
// page (its release label, the install command and the download link) and
// in the docs' pinned versions (the Action's `version: vX.Y.Z`, the
// `go install …@vX.Y.Z` and the download snippet's `v=X.Y.Z`). It is, in
// order:
//   1. GANTRY_VERSION, which the site and publish workflows set to the
//      release tag;
//   2. the newest stable release tag merged into HEAD: of
//      `git tag --merged HEAD --sort=-v:refname`, the first that is exactly
//      vX.Y.Z, so a pre-release (v0.2.0-rc.1) and a floating tag (v0.2) are
//      skipped, versions sort as versions (v0.10.0 after v0.9.0) and not by
//      date, and a tag on a branch HEAD has not merged is never used;
//   3. "dev", when there is no tag.
//
// `node scripts/version.mjs --write` writes src/generated/version.json
// (gitignored), which index.astro imports; sync-content.sh runs it and uses
// the printed version for the docs. site-check.mjs imports siteVersion() to
// check that the built site shows this same version.

import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const websiteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const RELEASE = /^v\d+\.\d+\.\d+$/;

/** The version and where it came from; the tags are read in cwd (website/ by default). */
export function siteVersion({ cwd = websiteDir } = {}) {
  const env = process.env.GANTRY_VERSION?.trim();
  if (env) {
    if (!RELEASE.test(env) && env !== 'dev') throw new Error(`GANTRY_VERSION must be vX.Y.Z or dev, got ${env}`);
    return { version: env, source: 'GANTRY_VERSION' };
  }
  let tags = [];
  try {
    tags = execFileSync('git', ['tag', '--merged', 'HEAD', '--sort=-v:refname'], {
      cwd,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).split('\n');
  } catch {
    // Not a git checkout, or no commit yet.
  }
  const tag = tags.map((t) => t.trim()).find((t) => RELEASE.test(t));
  if (tag) return { version: tag, source: 'git tag --merged HEAD' };
  return { version: 'dev', source: 'none' };
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const v = siteVersion();
  if (process.argv.includes('--write')) {
    const dir = join(websiteDir, 'src', 'generated');
    mkdirSync(dir, { recursive: true });
    writeFileSync(join(dir, 'version.json'), JSON.stringify(v, null, 2) + '\n');
  }
  console.log(v.version);
}
