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

import { batch, signal } from "@preact/signals";

import { agentOpen } from "./agent/store.ts";
import { navigate } from "./router.ts";
import { shellHost } from "./shell-adapter.ts";
import { app } from "./store.ts";
import { displayedInspector } from "./studio.ts";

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

/** A window this narrow (app.css's breakpoint) draws the right pane over the content. */
export const NARROW_PANE = "(max-width: 800px)";

/** isNarrowPane says whether the window is at or under NARROW_PANE; false where there is no matchMedia. */
export const isNarrowPane = (): boolean => typeof matchMedia === "function" && matchMedia(NARROW_PANE).matches;

/**
 * The right pane shows; agentOpen (agent/store.ts) says whether on its Agent
 * tab or its Inspector. Like the sidebar it starts closed where it would
 * cover the view, and is shown from the toolbar.
 */
export const paneOpen = signal(!isNarrowPane());

/** The desktop shell provides view defaults. Native commands and toolbar controls share the choices. */
export const studioPaneLayout = signal<{
  presenting: boolean;
  wide: boolean;
  hasInspector: boolean;
  hasAgent: boolean;
} | null>(null);

const studioSidebarChoice = signal<boolean | null>(null);
const studioInspectorChoice = signal<boolean | null>(null);

/**
 * The current view has put something in the inspector (set by AppShell as
 * the slot fills and empties). In the browser, as in the desktop app, an
 * open pane shows the Inspector only when it has something to show, unless
 * the Inspector was asked for on this view.
 */
export const inspectorHasContent = signal(false);
const browserInspectorChoice = signal(false);

/** Restore the next view's automatic pane visibility. */
export function resetStudioPaneChoices(): void {
  batch(() => {
    studioSidebarChoice.value = null;
    studioInspectorChoice.value = null;
    browserInspectorChoice.value = false;
  });
}

/** The project's navigator visibility, including desktop presentation and wide-stage defaults. */
export function sidebarShows(): boolean {
  const studio = studioPaneLayout.value;
  if (!studio) return sidebarOpen.value;
  return studioSidebarChoice.value ?? (sidebarOpen.value && !studio.presenting && !studio.wide);
}

/** Show or hide the navigator for the current desktop view, or the browser window. */
export function setSidebarVisibility(visible: boolean): void {
  if (studioPaneLayout.value) studioSidebarChoice.value = visible;
  else sidebarOpen.value = visible;
}

/** Toggle the same navigator whether invoked by the window, the menu, or a shortcut. */
export function toggleSidebar(): void {
  setSidebarVisibility(!sidebarShows());
}

/** The browser's About dialog is open (the desktop app has the OS's About panel). */
export const aboutOpen = signal(false);

/** The sidebar's and the inspector's mount points, set by the shell once it has drawn them; null without a shell. */
export const sidebarSlot = signal<HTMLElement | null>(null);
export const inspectorSlot = signal<HTMLElement | null>(null);

/** The toolbar's subtitle under the project name: what is selected, as the current view says it. */
export const subtitle = signal("");

export type PaneTab = "inspector" | "agent" | "history";

/** The right pane is on its History tab (HistoryPanel, in the desktop app); opening another tab leaves it. */
export const historyOpen = signal(false);

/** paneShows is the right pane's tab when the pane is open, or null when it is closed. */
export function paneShows(): PaneTab | null {
  const studio = studioPaneLayout.value;
  if (!studio) {
    if (!paneOpen.value) return null;
    if (agentOpen.value) return "agent";
    if (historyOpen.value) return "history";
    return inspectorHasContent.value || browserInspectorChoice.value ? "inspector" : null;
  }
  const choice = studioInspectorChoice.value;
  const agent = studio.hasAgent && agentOpen.value && (!studio.wide || choice === true);
  // Asked for by name, so it stays from view to view until it is closed.
  if (historyOpen.value && !agent && choice !== false && !studio.presenting) return "history";
  if (!displayedInspector(choice, studio.hasInspector, agent, studio.presenting)) return null;
  return agent ? "agent" : "inspector";
}

/** Open a particular tab, including when a native Settings command needs the Agent pane. */
export function openPane(tab: PaneTab): void {
  batch(() => {
    if (studioPaneLayout.value) studioInspectorChoice.value = true;
    else {
      paneOpen.value = true;
      browserInspectorChoice.value = tab === "inspector";
    }
    agentOpen.value = tab === "agent";
    historyOpen.value = tab === "history";
  });
}

/**
 * togglePane is a toolbar pane button: it closes the pane when the pane
 * already shows that tab, and otherwise opens the pane on it.
 */
export function togglePane(tab: PaneTab): void {
  if (paneShows() !== tab) {
    openPane(tab);
    return;
  }
  if (tab === "history") {
    historyOpen.value = false;
    if (!studioPaneLayout.value) paneOpen.value = false;
    return;
  }
  if (studioPaneLayout.value) {
    batch(() => {
      studioInspectorChoice.value = false;
      if (tab === "agent") agentOpen.value = false;
    });
  } else {
    paneOpen.value = false;
  }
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
