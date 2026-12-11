// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Unit tests for releases.mjs, over scripts/fixtures/releases.json (shaped
// like the GitHub releases API): node --test scripts/releases.test.mjs
// (pnpm test:unit).

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { cleanNotes, normalize, releases } from './releases.mjs';

const fixture = new URL('./fixtures/releases.json', import.meta.url);
const api = JSON.parse(readFileSync(fixture, 'utf8'));

test('drafts are left out and the rest are newest first', () => {
  assert.deepEqual(normalize(api).map((r) => r.tag), ['v0.2.0', 'v0.2.0-rc.1', 'v0.1.0']);
});

test('a release keeps its GitHub URL, date and pre-release flag, and an empty name falls back to the tag', () => {
  const [v020, rc, v010] = normalize(api);
  assert.equal(v020.url, 'https://github.com/c65llc/gantry/releases/tag/v0.2.0');
  assert.equal(v020.date.toISOString(), '2026-12-02T09:00:00.000Z');
  assert.equal(rc.prerelease, true);
  assert.equal(v010.name, 'v0.1.0');
  assert.equal(v010.notes, '');
});

test('notes lose class, id, style and data-* attributes and their headings move down one level', () => {
  assert.equal(
    cleanNotes('<h2 class="x" id="y">Changes</h2><a class="issue-link" data-id="1" href="https://example.com/">#2</a><br/><p style="color:red">x</p>'),
    '<h3>Changes</h3><a href="https://example.com/">#2</a><br /><p>x</p>',
  );
  assert.equal(cleanNotes('<h5>a</h5><h6>b</h6>'), '<h6>a</h6><h6>b</h6>');
});

test('RELEASES_JSON replaces the network', async () => {
  const list = await releases({ RELEASES_JSON: new URL(fixture).pathname });
  assert.equal(list.length, 3);
});
