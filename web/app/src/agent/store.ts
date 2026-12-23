// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's one agent chat, bound to the open project and the page's core.

import { saveAs } from "../undo-steps.ts";
import { effect, signal } from "@preact/signals";
import type { EditOp } from "@c65llc/gantry-core";

import { getCore } from "../core.ts";
import { app } from "../store.ts";
import { StaleEditError } from "../state.ts";
import { browserKeys, desktopKeys } from "./keys.ts";
import { createLocalChoice, createLocalSession } from "./local.ts";
import type { LocalBridge, LocalSession } from "./local.ts";
import type { KeyBackend } from "./keys.ts";
import { createSession } from "./session.ts";
import { createAgentSettings } from "./settings.ts";

export const agentSettings = createAgentSettings();

/** Where the key lives: the page's own, until the desktop entry installs the keychain's (src/desktop.tsx). */
export const agentKeys = signal<KeyBackend>(browserKeys(agentSettings));

/** A key is ready for the address in the settings; null while that is being checked. */
export const agentKeyReady = signal<boolean | null>(null);

/** refreshKeyReady asks the backend whether a key is ready for the current address. */
export async function refreshKeyReady(): Promise<void> {
  const url = agentSettings.settings.value.baseUrl;
  try {
    const ready = await agentKeys.value.hasKey(url);
    if (agentSettings.settings.value.baseUrl === url) agentKeyReady.value = ready;
  } catch {
    agentKeyReady.value = false;
  }
}

/** The user's own coding agent, run by the desktop app (src/desktop.tsx installs it); null elsewhere. */
export const localAgent = signal<LocalSession | null>(null);

let installed = false;

// The desktop app's backends arrive with its first project: its host carries the bridge to Rust.
effect(() => {
  const host = app.host.value;
  if (host?.kind === "tauri" && "bridge" in host) installDesktopAgent(host.bridge as LocalBridge);
});

/**
 * installDesktopAgent hands the panel to the desktop app once its bridge is
 * known: keys in the OS keychain, read only by Rust
 * (src-tauri/src/agent.rs), and the user's own coding agent, which Rust
 * runs in the open project's folder (src-tauri/src/acp.rs).
 */
export function installDesktopAgent(bridge: LocalBridge): void {
  if (installed) return;
  installed = true;
  agentKeys.value = desktopKeys(bridge);
  agentKeyReady.value = null;
  localAgent.value = createLocalSession({
    bridge,
    rootId: () => {
      const host = app.host.value;
      return host?.kind === "tauri" && "rootId" in host && typeof host.rootId === "number" ? host.rootId : null;
    },
  });
}

/** Whether the panel talks to a provider with a key or to the local agent, and which one. */
export const localChoice = createLocalChoice(
  (() => {
    try {
      return globalThis.localStorage ?? null;
    } catch {
      return null;
    }
  })(),
);

/** usingLocal: the panel talks to the local agent now. */
export function usingLocal(): boolean {
  return localAgent.value !== null && localChoice.choice.value.mode === "local";
}

/** The panel is open. */
export const agentOpen = signal(false);

/** The agent panel shows its settings (its Settings button, or the menu's Settings…). */
export const agentSettingsOpen = signal(false);

export const agent = createSession({
  core: getCore(),
  files: () => app.files.value,
  audit: (line) => agentKeys.value.audit(line),
  // The desktop app writes only what its own core.edit made (host/tauri.ts),
  // so a proposal is applied by replaying the edits the tools made. The
  // replay runs only on files that still hold what the agent read, checked
  // after any re-read the edit makes (a record filed meanwhile would
  // renumber a new one), and writes only if the replay leaves exactly the
  // changes the proposal showed.
  apply: async (changes, expected, ops) => {
    try {
      return await saveAs("Agent Change", () => app.apply(ops as EditOp[], expected, changes));
    } catch (err) {
      if (err instanceof StaleEditError) return "refused";
      throw err;
    }
  },
  transport: (req) => agentKeys.value.transport(req),
  provider: () => agentSettings.settings.value,
  projectName: () => app.host.value?.name ?? "project",
  // The app's own Undo takes an applied proposal back (Undo Agent Change), unless git has the record.
  canUndo: false,
});

// A chat belongs to one project: opening another, or closing it, starts afresh.
let lastHost = app.host.value;
effect(() => {
  const host = app.host.value;
  if (host === lastHost) return;
  lastHost = host;
  agent.reset();
  localAgent.value?.reset();
  if (!host) agentOpen.value = false;
});

/**
 * agentAvailable: the panel is offered in the browser and the desktop app.
 * The VS Code panel's own way in (the editor's models) comes later.
 */
export function agentAvailable(kind: string | undefined): boolean {
  return kind === "fsaccess" || kind === "readonly" || kind === "memory" || kind === "tauri";
}
