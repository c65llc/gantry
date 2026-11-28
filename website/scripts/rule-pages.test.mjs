// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Unit tests for scripts/rule-pages.mjs: a rule page's front matter (title,
// description, editUrl), the line that replaces its "# <id>" heading, the
// fallback description for a page `gantry rules` does not list, and the
// refusals: a mismatched or missing front matter, a listed rule with no
// page, and a stray page that is neither a rule nor a CLI finding.
//
// Usage: node --test scripts/rule-pages.test.mjs

import assert from 'node:assert/strict';
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';

import { rulePage, writeRulePages } from './rule-pages.mjs';

const page = (id) => `---
id: ${id}
rung: history
kind: quality
default: info
---

# ${id}

## What it catches

The --base ref holds no
project that loads.

## Why

Because.
`;

test('a listed rule takes its ID as title and the summary as description', () => {
  const out = rulePage('base-empty', page('base-empty'), 'A "quoted" summary with <id>.');
  assert.match(out, /^---\ntitle: base-empty\ndescription: "A \\"quoted\\" summary with <id>\."\neditUrl: https:\/\/github\.com\/c65llc\/gantry\/edit\/main\/docs\/rules\/base-empty\.md\n---\n/);
  assert.match(out, /\nRung `history` · quality · default `info`\n\n## What it catches\n/);
  assert.doesNotMatch(out, /^# base-empty$/m);
});

test('a page with no summary from gantry rules is refused', () => {
  assert.throws(() => rulePage('x', page('x'), undefined), /docs\/rules\/x\.md: `gantry rules` gives it no summary/);
});

test('a page whose front matter names another rule is refused', () => {
  assert.throws(() => rulePage('y', page('x'), 's'), /names x, not y/);
});

test('a page without front matter is refused', () => {
  assert.throws(() => rulePage('x', '# x\n', 's'), /opens with front matter/);
});

/** A docs/rules directory with pages for ids, and a fake gantry whose `rules --json` lists rules. */
function setUp(ids, rules) {
  const dir = mkdtempSync(join(tmpdir(), 'gantry-rule-pages-'));
  const p = { dir, src: join(dir, 'rules'), out: join(dir, 'out'), bin: join(dir, 'gantry') };
  mkdirSync(p.src);
  for (const id of ids) writeFileSync(join(p.src, `${id}.md`), page(id));
  const json = JSON.stringify({ version: 1, rules: rules.map((id) => ({ id, summary: `${id} summary.` })) });
  writeFileSync(p.bin, `#!/bin/sh\ncat <<'EOF'\n${json}\nEOF\n`);
  chmodSync(p.bin, 0o755);
  return p;
}

test('writes a page for every listed rule', () => {
  const ids = ['a-rule', 'base-empty', 'base-unavailable'];
  const p = setUp(ids, ids);
  try {
    assert.deepEqual(writeRulePages(p), { pages: 3, listed: 3 });
    assert.deepEqual(readdirSync(p.out).sort(), ids.map((id) => `${id}.md`));
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});

test('a stray page, for a rule gantry rules does not list, fails the build', () => {
  const p = setUp(['a-rule', 'old-rule', 'base-empty'], ['a-rule']);
  try {
    assert.throws(() => writeRulePages(p), /docs\/rules\/base-empty\.md, docs\/rules\/old-rule\.md: not a rule `gantry rules` lists/);
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});

test('a listed rule with no page fails the build', () => {
  const p = setUp(['a-rule'], ['a-rule', 'b-rule', 'base-unavailable']);
  try {
    assert.throws(() => writeRulePages(p), /b-rule, base-unavailable: no page under docs\/rules\//);
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});
