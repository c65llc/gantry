// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// Unit tests for scripts/version.mjs: GANTRY_VERSION wins, and must be a
// stable vX.Y.Z or "dev"; without it the version is the newest stable tag
// merged into HEAD, sorted as versions (a pre-release, a floating vX.Y tag
// and a tag on an unmerged branch are skipped), else "dev". The tag cases run in a throwaway git repository.
//
// Usage: node --test scripts/version.test.mjs

import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, test } from 'node:test';

import { siteVersion } from './version.mjs';

const saved = process.env.GANTRY_VERSION;
const restore = () => {
  if (saved === undefined) delete process.env.GANTRY_VERSION;
  else process.env.GANTRY_VERSION = saved;
};

describe('GANTRY_VERSION', () => {
  afterEach(restore);

  test('a stable release tag is the version', () => {
    process.env.GANTRY_VERSION = 'v1.2.3';
    assert.deepEqual(siteVersion(), { version: 'v1.2.3', source: 'GANTRY_VERSION' });
  });

  test('dev is accepted', () => {
    process.env.GANTRY_VERSION = 'dev';
    assert.equal(siteVersion().version, 'dev');
  });

  for (const bad of ['1.2.3', 'v1.2', 'v1.2.3-rc.1', 'latest']) {
    test(`${bad} is refused`, () => {
      process.env.GANTRY_VERSION = bad;
      assert.throws(() => siteVersion(), /GANTRY_VERSION must be vX\.Y\.Z or dev/);
    });
  }
});

describe('without GANTRY_VERSION', () => {
  let dir;
  const git = (...args) =>
    execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...args], { cwd: dir, stdio: 'ignore' });
  const commit = (m) => git('commit', '-q', '--allow-empty', '-m', m);

  beforeEach(() => {
    delete process.env.GANTRY_VERSION;
    dir = mkdtempSync(join(tmpdir(), 'gantry-version-'));
    git('init', '-q');
    commit('one');
  });
  afterEach(() => {
    rmSync(dir, { recursive: true, force: true });
    restore();
  });

  test('no tag is dev', () => {
    assert.deepEqual(siteVersion({ cwd: dir }), { version: 'dev', source: 'none' });
  });

  test('the newest stable tag is the version', () => {
    git('tag', 'v0.1.0');
    commit('two');
    git('tag', 'v0.2.0');
    assert.deepEqual(siteVersion({ cwd: dir }), { version: 'v0.2.0', source: 'git tag --merged HEAD' });
  });

  test('a pre-release and a floating vX.Y tag are skipped for the stable tag before them', () => {
    git('tag', 'v0.1.0');
    commit('two');
    git('tag', 'v0.2.0-rc.1');
    git('tag', 'v0.2');
    assert.equal(siteVersion({ cwd: dir }).version, 'v0.1.0');
  });

  test('tags sort as versions, not as strings or by date', () => {
    git('tag', 'v0.10.0');
    commit('two');
    git('tag', 'v0.9.0');
    assert.equal(siteVersion({ cwd: dir }).version, 'v0.10.0');
  });

  test('a newer stable tag on a branch HEAD has not merged is not used', () => {
    git('tag', 'v0.1.0');
    git('checkout', '-q', '-b', 'other');
    commit('on other');
    git('tag', 'v0.2.0');
    git('checkout', '-q', '-');
    assert.equal(siteVersion({ cwd: dir }).version, 'v0.1.0');
  });

  test('outside a git checkout it is dev', () => {
    rmSync(join(dir, '.git'), { recursive: true, force: true });
    assert.equal(siteVersion({ cwd: dir }).version, 'dev');
  });
});
