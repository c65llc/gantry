// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

/**
 * Play one layered hero pass, then replay on pointer or keyboard entry.
 * @param {HTMLElement} board Workflow container.
 * @param {MediaQueryList} preference Reduced-motion preference.
 * @param {Pick<typeof globalThis, 'setTimeout' | 'clearTimeout'>} clock Timer provider.
 * @returns {void}
 */
export function attachHeroMotion(board, preference, clock = globalThis) {
  let isPlaying = false;
  let finishTimer;
  function stopFlow() {
    clock.clearTimeout(finishTimer);
    board.classList.remove('is-playing');
    isPlaying = false;
  }
  function playFlow() {
    if (preference.matches || isPlaying) return;
    isPlaying = true;
    board.classList.add('is-playing');
    finishTimer = clock.setTimeout(stopFlow, 3400);
  }
  board.addEventListener('pointerenter', event => {
    if (event.pointerType === 'mouse' || event.pointerType === 'pen') playFlow();
  });
  board.addEventListener('focusin', event => {
    if (!board.contains(event.relatedTarget)) playFlow();
  });
  preference.addEventListener('change', stopFlow);
  playFlow();
}
