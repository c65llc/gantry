// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Unit tests for scripts/rule-pages.mjs: a rule page's front matter (title,
// description, editUrl), the line that replaces its "# <id>" heading, the
// fallback description for a page `gantry rules` does not list, and the
// refusals.
//
// Usage: node --test scripts/rule-pages.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { catches, rulePage } from './rule-pages.mjs';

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
