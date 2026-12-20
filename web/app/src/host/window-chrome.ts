// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The desktop window's chrome on macOS: the window's traffic lights sit over
// the page's toolbar (web/desktop, the overlay title bar), so the chrome
// leaves them room (data-chrome="mac-overlay", the titlebar mode's
// --traffic-inset). In full screen macOS hides them, and the room goes with
// them: the page follows the window's size, and after each change asks
// whether the window is full screen (core:window:allow-is-fullscreen).
//
// Loaded only in the desktop app, so the browser build does not carry
// @tauri-apps/api.
//
// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.

import { getCurrentWindow } from "@tauri-apps/api/window";

/** The data-chrome of a macOS window whose traffic lights are over the page. */
export const MAC_OVERLAY = "mac-overlay";

/** The one end of Tauri's window the chrome needs. */
export interface ChromeWindow {
  isFullscreen(): Promise<boolean>;
  onResized(handler: () => void): Promise<unknown>;
  /** Names the window (core:window:allow-set-title): the Window menu, the Dock and Mission Control show it. */
  setTitle(title: string): Promise<void>;
}

/** The element whose data-chrome the chrome's CSS reads: the document's root. */
export interface ChromeRoot {
  dataset: DOMStringMap;
}

/** tauriWindow is the page's own Tauri window. */
export function tauriWindow(): ChromeWindow {
  const win = getCurrentWindow();
  return {
    isFullscreen: () => win.isFullscreen(),
    onResized: (handler) => win.onResized(() => handler()),
    setTitle: (title) => win.setTitle(title),
  };
}

/** setMacChrome leaves the traffic lights their room or, in full screen, where they are hidden, none. */
export function setMacChrome(root: ChromeRoot, fullscreen: boolean): void {
  if (fullscreen) delete root.dataset["chrome"];
  else root.dataset["chrome"] = MAC_OVERLAY;
}

/**
 * followMacChrome leaves the traffic lights their room now, then after each
 * resize (entering and leaving full screen among them) sets it again for
 * whether the window is full screen; an answer older than the latest is dropped.
 */
export async function followMacChrome(win: ChromeWindow, root: ChromeRoot): Promise<void> {
  setMacChrome(root, false);
  let asked = 0;
  const check = async (): Promise<void> => {
    const at = ++asked;
    const fullscreen = await win.isFullscreen();
    if (at === asked) setMacChrome(root, fullscreen);
  };
  await win.onResized(() => {
    check().catch(() => undefined); // no answer: the chrome stays as it is
  });
  await check();
}

/** The document whose title the native window follows: its <head> is watched for the <title>'s changes. */
export interface TitledDocument {
  readonly title: string;
  readonly head: Node;
}

/**
 * followTitle gives the native window the page's title now, then again
 * after each change of the document's <title> (AppShell names the open
 * project there); a title that cannot be set is reported and left as it
 * was. It answers the function that stops following.
 */
export function followTitle(win: Pick<ChromeWindow, "setTitle">, doc: TitledDocument, observe = (target: Node, changed: () => void) => {
  const observer = new MutationObserver(changed);
  observer.observe(target, { subtree: true, childList: true, characterData: true });
  return () => observer.disconnect();
}): () => void {
  let last: string | null = null;
  const copy = () => {
    const title = doc.title;
    if (title === last) return;
    last = title;
    win.setTitle(title).catch((err: unknown) => console.warn("The window's title could not be set; it keeps its last one.", err));
  };
  copy();
  return observe(doc.head, copy);
}
