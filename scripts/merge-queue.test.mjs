// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

const workflow = readFileSync(new URL('../.github/workflows/ci.yml', import.meta.url), 'utf8');

test('merge queue requests run the required CI gate', () => {
  const events = workflow.split('\non:')[1].split('\npermissions:')[0];
  assert.match(events, /^  merge_group:\n    types: \[checks_requested\]/m);
  assert.ok(workflow.includes('name: CI Gate'));
});

test('synthetic commits do not require an invented PR review', () => {
  const review = workflow.split('- name: Require current-head automated review')[1];
  const condition = review.split('if:')[1].split('\n')[0];
  assert.ok(condition.includes("github.event_name != 'merge_group'"));
  assert.ok(condition.includes("github.event_name == 'pull_request'"));
  assert.ok(review.includes('github.event.pull_request.head.sha'));
});

test('merge group routing uses the complete base-to-head diff', () => {
  const routing = workflow.split('- name: Files the change touches')[1];
  const lines = routing.split('        run: |\n')[1].split('\n');
  const commands = [];
  for (const line of lines) {
    if (line && !line.startsWith('          ')) break;
    commands.push(line.slice(10));
  }
  const directory = mkdtempSync(join(tmpdir(), 'uijig-merge-queue-'));
  try {
    const git = (...args) => execFileSync('git', args, { cwd: directory, encoding: 'utf8' }).trim();
    git('init', '-q');
    git('config', 'user.name', 'Workflow test');
    git('config', 'user.email', 'workflow@example.invalid');
    writeFileSync(join(directory, 'unrelated.txt'), 'base');
    git('add', '.');
    git('commit', '-qm', 'base');
    const base = git('rev-parse', 'HEAD');
    writeFileSync(join(directory, 'unrelated.txt'), 'head');
    git('commit', '-qam', 'unrelated');
    const runGroup = () => {
      const output = join(directory, 'output');
      writeFileSync(output, '');
      execFileSync('bash', ['-c', commands.join('\n')], { cwd: directory, env: {
        ...process.env, EVENT: 'merge_group', PR_BASE: '', PUSH_BEFORE: '', MERGE_BASE: base, GITHUB_OUTPUT: output,
      } });
      return Object.fromEntries(readFileSync(output, 'utf8').trim().split('\n').map((line) => line.split('=')));
    };
    assert.equal(runGroup().site, 'false');
    mkdirSync(join(directory, 'website'));
    writeFileSync(join(directory, 'website/change.txt'), 'earlier queued PR');
    git('add', '.');
    git('commit', '-qm', 'site input');
    writeFileSync(join(directory, 'unrelated.txt'), 'later queued PR');
    git('commit', '-qam', 'later unrelated input');
    assert.equal(runGroup().site, 'true');
  } finally { rmSync(directory, { recursive: true, force: true }); }
});


test('browser coordination is exercised on every supported CI operating system', () => {
  const job = workflow.split('\n  test:\n')[1]?.split(/\n  [a-z][a-z-]*:\n/)[0] ?? '';
  for (const operatingSystem of ['ubuntu-latest', 'macos-latest', 'windows-latest']) {
    assert.ok(job.includes(operatingSystem), `Missing resource lifecycle coverage on ${operatingSystem}`);
  }
  const expected = JSON.parse(readFileSync(new URL('../web/package.json', import.meta.url), 'utf8')).scripts.test.split(' && ')[0];
  assert.ok(job.includes('node-version-file: web/.nvmrc'), 'The process suite needs the supported Node version');
  assert.ok(job.includes(`working-directory: web\n        run: ${expected}`), 'Every OS must run the actual process suite and module coverage floor');
  const makefile = readFileSync(new URL('../Makefile', import.meta.url), 'utf8');
  assert.ok(makefile.includes(`browser-gate-check:`) && makefile.includes(`cd web && ${expected}`), 'The local gate must mirror the process check in CI');
});
