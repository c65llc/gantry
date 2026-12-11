// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The window's chrome state (components/AppShell.tsx): which panes show,
// where a view's navigator and inspector go, and Close Project. The views
// put their own lists and forms in the sidebar and the inspector through
// the slots here; without a shell around them (the VS Code panel, the
// unit tests) the slots are empty and the views draw those parts in place.
//
// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff; what differs between the apps
// is in shell-adapter.ts (the ShellHost of shell-host.ts).

import { signal } from "@preact/signals";

import { agentOpen } from "./agent/store.ts";
import { navigate } from "./router.ts";
import { shellHost } from "./shell-adapter.ts";
import { app } from "./store.ts";

/** A window this narrow (app.css's breakpoint) draws the sidebar over the content, so it starts hidden. */
export const NARROW_WINDOW = "(max-width: 860px)";

/** isNarrowWindow says whether the window is at or under NARROW_WINDOW; false where there is no matchMedia. */
export const isNarrowWindow = (): boolean => typeof matchMedia === "function" && matchMedia(NARROW_WINDOW).matches;

/**
 * The sidebar (source list) shows. On a narrow window it is an overlay
 * over the toolbar's start, so it starts hidden there (@ruling:chrome-sidebar:
 * it collapses on narrow windows) and is shown from the toolbar.
 */
export const sidebarOpen = signal(!isNarrowWindow());

/** The right pane shows; agentOpen (agent/store.ts) says whether on its Agent tab or its Inspector. */
export const paneOpen = signal(true);

/** The browser's About dialog is open (the desktop app has the OS's About panel). */
export const aboutOpen = signal(false);

/** The sidebar's and the inspector's mount points, set by the shell once it has drawn them; null without a shell. */
export const sidebarSlot = signal<HTMLElement | null>(null);
export const inspectorSlot = signal<HTMLElement | null>(null);

/** The toolbar's subtitle under the project name: what is selected, as the current view says it. */
export const subtitle = signal("");

export type PaneTab = "inspector" | "agent";

/** paneShows is the right pane's tab when the pane is open, or null when it is closed. */
export function paneShows(): PaneTab | null {
  if (!paneOpen.value) return null;
  return agentOpen.value ? "agent" : "inspector";
}

/**
 * togglePane is a toolbar pane button: it closes the pane when the pane
 * already shows that tab, and otherwise opens the pane on it.
 */
export function togglePane(tab: PaneTab): void {
  if (paneShows() === tab) {
    paneOpen.value = false;
    return;
  }
  paneOpen.value = true;
  agentOpen.value = tab === "agent";
}

/**
 * pendingChanges is how many changes a view-only host holds that are not
 * saved to disk: closing the project would lose them.
 */
export function pendingChanges(): number {
  return shellHost.pendingChanges();
}

/**
 * closeProject closes the open project and goes back to the start screen
 * (Close Project, ⇧⌘W): the project menu's last item and the desktop
 * app's File menu. confirm asks first when a view-only host still holds
 * changes not downloaded; it answers false to keep the project open.
 */
export function closeProject(confirm: (message: string) => boolean = (m) => globalThis.confirm(m)): boolean {
  if (!app.host.value) {
    navigate({ name: "open" });
    return true;
  }
  const pending = pendingChanges();
  if (pending > 0 && !confirm(`Close the project? ${pending} change${pending === 1 ? " is" : "s are"} not saved to disk and will be lost.`)) {
    return false;
  }
  app.close();
  navigate({ name: "open" });
  return true;
}
