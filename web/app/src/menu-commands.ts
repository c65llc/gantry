// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The app's commands, as one list for both of its menus: the desktop app's
// native menu bar (tarmac's menu module lays it out: the app menu, File,
// Edit, View, Project, Window, Help) and the toolbar's project menu, which
// is the only menu in the browser and VS Code. So a command has one name
// and one shortcut wherever it shows, and the CLI's project commands
// (Format Files, Generate…) are in the GUI on every host.
//
// The shell's own commands are here: a View item per view (⌘1…), the
// sidebar, inspector, agent and problems, and Settings… (the desktop app's
// Settings, with Git access, or the agent's where there is no other). The
// app adds its own through ShellHost.commands (New Screen…, Format Files…).

import { effect } from "@preact/signals";

import { agentAvailable, agentSettingsOpen } from "./agent/store.ts";
import { historyShown } from "./file-history.ts";
import { gitAccess, settingsOpen } from "./host/git-access.ts";
import { navigate, route } from "./router.ts";
import { openPane, paneShows, sidebarShows, togglePane, toggleSidebar } from "./shell.ts";
import { shellHost } from "./shell-adapter.ts";
import type { ShellMenuEntry } from "./shell-host.ts";
import { app } from "./store.ts";

/**
 * The menu a command goes in. "app" is Settings…: the app menu on macOS,
 * the end of File elsewhere, and not in the project menu.
 */
export type MenuGroup = "app" | "file" | "edit" | "view" | "project";

/** One command of the app's. */
export interface MenuCommand {
  /** Its id, unique in the list; the native menu sends it back. */
  id: string;
  label: string;
  menu: MenuGroup;
  /** Its shortcut in the desktop app, as a Tauri accelerator ("CmdOrCtrl+1", "Shift+CmdOrCtrl+M"). */
  key?: string | undefined;
  /** False greys it out; left out, it can be chosen. */
  enabled?: boolean | undefined;
  /** A check mark, for a view that shows or a pane that is open. */
  checked?: boolean | undefined;
  /** It starts a new group in its menu. */
  separator?: boolean | undefined;
  run: () => void;
}

/** A command as the native menu takes it: no function. */
export type NativeCommand = Omit<MenuCommand, "run">;

/** The desktop app's native menu: it shows the commands it is given and says which one was chosen. */
export interface NativeMenu {
  setCommands(commands: NativeCommand[]): Promise<unknown>;
  onCommand(handler: (id: string) => void): Promise<unknown>;
}

const isMac = (): boolean => typeof navigator !== "undefined" && /Mac/.test(navigator.platform);

/** shellCommands is the shell's own commands for the window as it now is. */
export function shellCommands(mac: boolean = isMac()): MenuCommand[] {
  const host = app.host.value;
  const inProject = host !== null;
  const r = route.value;
  const shows = paneShows();
  const agent = inProject && agentAvailable(host?.kind);
  const views: MenuCommand[] = inProject
    ? shellHost.views.map((v, i) => ({
        id: `view:${v.label}`,
        label: v.label,
        menu: "view",
        key: i < 9 ? `CmdOrCtrl+${i + 1}` : undefined,
        checked: v.match.includes(r.name),
        run: () => navigate(v.to),
      }))
    : [];
  return [
    ...views,
    {
      id: "pane:sidebar",
      label: sidebarShows() ? "Hide Sidebar" : "Show Sidebar",
      menu: "view",
      key: mac ? "Ctrl+Cmd+S" : "Ctrl+B",
      separator: true,
      run: toggleSidebar,
    },
    {
      id: "pane:inspector",
      label: inProject && shows === "inspector" ? "Hide Inspector" : "Show Inspector",
      menu: "view",
      key: "Alt+CmdOrCtrl+I",
      enabled: inProject,
      run: () => togglePane("inspector"),
    },
    ...(agent
      ? [
          {
            id: "pane:agent",
            label: shows === "agent" ? "Hide Agent" : "Show Agent",
            menu: "view",
            key: "Alt+CmdOrCtrl+A",
            run: () => togglePane("agent"),
          } satisfies MenuCommand,
        ]
      : []),
    ...(historyShown()
      ? [
          {
            id: "pane:history",
            label: shows === "history" ? "Hide History" : "Show History",
            menu: "view",
            key: "Shift+CmdOrCtrl+Y",
            run: () => togglePane("history"),
          } satisfies MenuCommand,
        ]
      : []),
    {
      id: "pane:problems",
      label: "Show Problems",
      menu: "view",
      key: "Shift+CmdOrCtrl+M",
      enabled: inProject,
      run: () => navigate(shellHost.problems.to),
    },
    ...(agent || gitAccess.value
      ? [
          {
            id: "settings",
            label: "Settings…",
            menu: "app",
            key: "CmdOrCtrl+,",
            run: () => {
              // The desktop app has Settings of its own (Git access), which
              // lead on to the agent's; elsewhere Settings… is the agent's.
              if (gitAccess.value) {
                settingsOpen.value = true;
                return;
              }
              openPane("agent");
              agentSettingsOpen.value = true;
            },
          } satisfies MenuCommand,
        ]
      : []),
  ];
}

/** appCommands is every command: the app's own (ShellHost.commands), then the shell's. */
export function appCommands(mac: boolean = isMac()): MenuCommand[] {
  return [...shellHost.commands(), ...shellCommands(mac)];
}

/** nativeCommands is the list as the native menu takes it. */
export function nativeCommands(commands: MenuCommand[]): NativeCommand[] {
  return commands.map((c) => {
    const rest: NativeCommand & { run?: unknown } = { ...c };
    delete rest.run;
    return rest;
  });
}

/**
 * followNativeMenu keeps the native menu's commands in step with the
 * window (sending the list only when it changed) and runs the one chosen,
 * as it is then. It returns its stop.
 */
export function followNativeMenu(menu: NativeMenu, onError: (err: unknown) => void = () => undefined): () => void {
  let latest: MenuCommand[] = [];
  let sent = "";
  menu
    .onCommand((id) => {
      const c = latest.find((x) => x.id === id);
      if (c && c.enabled !== false) c.run();
    })
    .catch(onError);
  return effect(() => {
    latest = appCommands();
    const list = nativeCommands(latest);
    const key = JSON.stringify(list);
    if (key === sent) return;
    sent = key;
    menu.setCommands(list).catch(onError);
  });
}

/** keyLabel is an accelerator as a menu shows it: "Shift+CmdOrCtrl+W" is ⇧⌘W on a Mac and Shift+Ctrl+W elsewhere. */
export function keyLabel(key: string, mac: boolean = isMac()): string {
  const parts = key.split("+");
  if (!mac) return parts.map((p) => (p === "CmdOrCtrl" || p === "Cmd" ? "Ctrl" : p)).join("+");
  const glyph: Record<string, string> = { Ctrl: "⌃", Alt: "⌥", Shift: "⇧", CmdOrCtrl: "⌘", Cmd: "⌘" };
  const mods = ["Ctrl", "Alt", "Shift", "CmdOrCtrl", "Cmd"];
  const held = parts.slice(0, -1).sort((a, b) => mods.indexOf(a) - mods.indexOf(b));
  return held.map((p) => glyph[p] ?? p).join("") + (parts.at(-1) ?? "");
}

/**
 * projectMenuEntries is the commands of one group as project menu entries,
 * with their shortcuts shown where the native menu has them (desktop).
 */
export function projectMenuEntries(commands: MenuCommand[], group: MenuGroup, desktop: boolean, mac: boolean = isMac()): ShellMenuEntry[] {
  const out: ShellMenuEntry[] = [];
  for (const c of commands.filter((x) => x.menu === group && x.enabled !== false)) {
    if (c.separator && out.length > 0 && out.at(-1) !== "separator") out.push("separator");
    out.push({ label: c.label, kbd: desktop && c.key ? keyLabel(c.key, mac) : undefined, run: c.run });
  }
  return out;
}
