// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

/** Returns the shortcut key while the workspace or its bound control has focus. */
export function viewShortcut(event: KeyboardEvent): string | undefined {
  if (event.defaultPrevented || event.isComposing || event.repeat || event.altKey || event.ctrlKey || event.metaKey) return;
  const target = event.target;
  if (!(target instanceof HTMLElement) || target.closest("select, textarea, [contenteditable], dialog")) return;
  if (target instanceof HTMLInputElement && !["radio", "checkbox", "range", "button", "submit"].includes(target.type)) return;
  const key = event.key.toLowerCase();
  if (target.closest("#main") || target.getAttribute("aria-keyshortcuts")?.toLowerCase() === key) return key;
}
