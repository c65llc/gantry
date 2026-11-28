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

import { CLI_FINDINGS, catches, rulePage, writeRulePages } from './rule-pages.mjs';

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

test('a page gantry rules does not list is described by its first "What it catches" paragraph', () => {
  assert.equal(catches(page('x').split('---\n')[2]), 'The --base ref holds no project that loads.');
  assert.match(rulePage('x', page('x'), undefined), /\ndescription: "The --base ref holds no project that loads\."\n/);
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

test('writes a page for every listed rule and every CLI finding', () => {
  const p = setUp(['a-rule', ...CLI_FINDINGS], ['a-rule']);
  try {
    assert.deepEqual(writeRulePages(p), { pages: 3, listed: 1 });
    assert.deepEqual(readdirSync(p.out).sort(), ['a-rule.md', ...CLI_FINDINGS.map((id) => `${id}.md`)].sort());
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});

test('a stray page, neither a rule nor a CLI finding, fails the build', () => {
  const p = setUp(['a-rule', 'old-rule', ...CLI_FINDINGS], ['a-rule']);
  try {
    assert.throws(() => writeRulePages(p), /docs\/rules\/old-rule\.md: not a rule `gantry rules` lists, nor a CLI finding/);
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});

test('a listed rule, or a CLI finding, with no page fails the build', () => {
  const p = setUp(['a-rule', 'base-empty'], ['a-rule', 'b-rule']);
  try {
    assert.throws(() => writeRulePages(p), /b-rule, base-unavailable: no page under docs\/rules\//);
  } finally {
    rmSync(p.dir, { recursive: true, force: true });
  }
});
