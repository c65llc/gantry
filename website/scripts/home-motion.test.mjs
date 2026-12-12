// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { attachHeroMotion } from '../src/scripts/home-motion.mjs';

function fixture(isReduced = false) {
  const board = new EventTarget();
  const classes = new Set();
  board.classList = { add: value => classes.add(value), remove: value => classes.delete(value) };
  board.contains = value => value === board;
  const preference = new EventTarget();
  preference.matches = isReduced;
  let pending;
  const clock = { setTimeout(callback, delay) { pending = { callback, delay }; return 1; }, clearTimeout() { pending = undefined; } };
  const event = (name, props = {}) => board.dispatchEvent(Object.assign(new Event(name), props));
  return { board, preference, clock, event, classes, get pending() { return pending; } };
}

test('plays once on attachment, ignores overlapping entries, and replays on mouse entry', () => {
  const f = fixture();
  attachHeroMotion(f.board, f.preference, f.clock);
  assert(f.classes.has('is-playing'));
  assert.equal(f.pending.delay, 3400);
  const first = f.pending;
  f.event('pointerenter', { pointerType: 'mouse' });
  assert.equal(f.pending, first);
  f.pending.callback();
  assert(!f.classes.has('is-playing'));
  assert.equal(f.pending, undefined);
  f.event('pointerenter', { pointerType: 'mouse' });
  assert(f.classes.has('is-playing'));
});

test('touch entry does not replay, while keyboard entry does', () => {
  const f = fixture();
  attachHeroMotion(f.board, f.preference, f.clock);
  f.pending.callback();
  f.event('pointerenter', { pointerType: 'touch' });
  assert(!f.classes.has('is-playing'));
  f.event('focusin', { relatedTarget: null });
  assert(f.classes.has('is-playing'));
  f.pending.callback();
  f.event('focusin', { relatedTarget: f.board });
  assert(!f.classes.has('is-playing'));
});

test('reduced motion prevents playback and stops an active pass immediately', () => {
  const f = fixture(true);
  attachHeroMotion(f.board, f.preference, f.clock);
  assert(!f.classes.has('is-playing'));
  f.event('pointerenter', { pointerType: 'mouse' });
  assert.equal(f.pending, undefined);
  f.preference.matches = false;
  f.event('pointerenter', { pointerType: 'pen' });
  assert(f.classes.has('is-playing'));
  f.preference.matches = true;
  f.preference.dispatchEvent(new Event('change'));
  assert(!f.classes.has('is-playing'));
  assert.equal(f.pending, undefined);
});
