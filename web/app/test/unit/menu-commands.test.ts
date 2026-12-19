// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The app's one command list (src/menu-commands.ts): the shell's own
// commands, the shortcuts as each OS writes them, the project menu's
// entries, and the native menu kept in step with the window.

import { afterEach, describe, expect, it } from "vitest";

import { appCommands, followNativeMenu, keyLabel, nativeCommands, projectMenuEntries, shellCommands } from "../../src/menu-commands.ts";
import type { MenuCommand, NativeCommand } from "../../src/menu-commands.ts";
import { agentOpen, agentSettingsOpen } from "../../src/agent/store.ts";
import { inspectorHasContent, paneOpen, paneShows, resetStudioPaneChoices, sidebarOpen, sidebarShows, studioPaneLayout, togglePane } from "../../src/shell.ts";
import { app } from "../../src/store.ts";

afterEach(() => {
  sidebarOpen.value = true;
  studioPaneLayout.value = null;
  resetStudioPaneChoices();
  agentOpen.value = false;
  agentSettingsOpen.value = false;
  app.host.value = null;
  paneOpen.value = true;
  inspectorHasContent.value = false;
});

const noop = () => undefined;

describe("the shell's commands", () => {
  it("with no project open, offers the sidebar, and greys out the inspector and problems", () => {
    sidebarOpen.value = true;
    const list = shellCommands(true);
    expect(list.map((c) => [c.id, c.label, c.menu, c.key, c.enabled ?? true])).toEqual([
      ["pane:sidebar", "Hide Sidebar", "view", "Ctrl+Cmd+S", true],
      ["pane:inspector", "Show Inspector", "view", "Alt+CmdOrCtrl+I", false],
      ["pane:problems", "Show Problems", "view", "Shift+CmdOrCtrl+M", false],
    ]);
  });

  it("toggles the sidebar, and names it for what it will do", () => {
    sidebarOpen.value = false;
    const sidebar = shellCommands(false).find((c) => c.id === "pane:sidebar");
    expect(sidebar?.label).toBe("Show Sidebar");
    expect(sidebar?.key).toBe("Ctrl+B");
    sidebar?.run();
    expect(sidebarOpen.value).toBe(true);
  });

  it("in the browser, shows the Inspector only with something in it, unless asked for on this view", () => {
    inspectorHasContent.value = false;
    expect(paneShows()).toBeNull();
    inspectorHasContent.value = true;
    expect(paneShows()).toBe("inspector");
    inspectorHasContent.value = false;
    togglePane("inspector");
    expect(paneShows()).toBe("inspector");
    resetStudioPaneChoices();
    expect(paneShows()).toBeNull();
    togglePane("agent");
    expect(paneShows()).toBe("agent");
    togglePane("agent");
    expect(paneShows()).toBeNull();
    inspectorHasContent.value = true;
    expect(paneShows()).toBeNull();
  });

  it("uses the visible desktop panes for the menu and opens Agent settings in a wide view", () => {
    const host = {
      kind: "memory" as const,
      name: "Workspace",
      canWrite: true,
      readAll: async () => ({}),
      readHead: async () => null,
      readBlob: async () => null,
      stat: async () => null,
      write: async () => { throw new Error("Pane commands must not write project files."); },
    };
    app.host.value = host;
    studioPaneLayout.value = { presenting: false, wide: false, hasInspector: true, hasAgent: true };
    const command = (id: string) => shellCommands(true).find(entry => entry.id === id);

    expect(command("pane:inspector")?.label).toBe("Hide Inspector");
    command("pane:inspector")?.run();
    expect(paneShows()).toBeNull();
    expect(command("pane:inspector")?.label).toBe("Show Inspector");
    command("pane:inspector")?.run();
    expect(paneShows()).toBe("inspector");

    command("pane:agent")?.run();
    expect(paneShows()).toBe("agent");
    resetStudioPaneChoices();
    studioPaneLayout.value = { presenting: false, wide: true, hasInspector: false, hasAgent: true };
    expect(paneShows()).toBeNull();
    expect(agentOpen.value).toBe(true);
    expect(command("pane:agent")?.label).toBe("Show Agent");

    command("settings")?.run();
    expect(paneShows()).toBe("agent");
    expect(agentSettingsOpen.value).toBe(true);
    expect(sidebarShows()).toBe(false);
    expect(command("pane:sidebar")?.label).toBe("Show Sidebar");
    command("pane:sidebar")?.run();
    expect(sidebarShows()).toBe(true);
  });

  it("puts the app's own commands first, with no project none of them", () => {
    expect(appCommands(true).map((c) => c.id)).toEqual(["pane:sidebar", "pane:inspector", "pane:problems"]);
  });
});

describe("keyLabel", () => {
  it("writes a shortcut with the Mac's glyphs, modifiers in the Mac's order", () => {
    expect(keyLabel("Shift+CmdOrCtrl+W", true)).toBe("⇧⌘W");
    expect(keyLabel("CmdOrCtrl+1", true)).toBe("⌘1");
    expect(keyLabel("Ctrl+Cmd+S", true)).toBe("⌃⌘S");
    expect(keyLabel("CmdOrCtrl+Alt+I", true)).toBe("⌥⌘I");
    expect(keyLabel("CmdOrCtrl+,", true)).toBe("⌘,");
  });

  it("writes Ctrl for Cmd elsewhere", () => {
    expect(keyLabel("Shift+CmdOrCtrl+W", false)).toBe("Shift+Ctrl+W");
    expect(keyLabel("Ctrl+B", false)).toBe("Ctrl+B");
  });
});

const command = (id: string, more: Partial<MenuCommand> = {}): MenuCommand => ({ id, label: id, menu: "project", run: noop, ...more });

describe("projectMenuEntries", () => {
  it("lists a group's commands, separators between groups, shortcuts only in the desktop app", () => {
    const list = [
      command("new", { menu: "file", key: "CmdOrCtrl+N" }),
      command("fix", { separator: true }),
      command("format", { key: "Shift+Alt+F" }),
      command("off", { enabled: false }),
      command("generate", { separator: true }),
    ];
    expect(projectMenuEntries(list, "project", true, true).map((e) => (typeof e === "string" ? e : "label" in e ? [e.label, e.kbd] : e))).toEqual([
      ["fix", undefined],
      ["format", "⌥⇧F"],
      "separator",
      ["generate", undefined],
    ]);
    expect(projectMenuEntries(list, "file", false).map((e) => (typeof e === "object" && "kbd" in e ? e.kbd : e))).toEqual([undefined]);
  });
});

describe("followNativeMenu", () => {
  it("sends the commands without their functions, again only when they change, and runs the one chosen", async () => {
    const sent: NativeCommand[][] = [];
    let choose: (id: string) => void = noop;
    const stop = followNativeMenu({
      setCommands: (list) => {
        sent.push(list);
        return Promise.resolve();
      },
      onCommand: (handler) => {
        choose = handler;
        return Promise.resolve();
      },
    });
    await Promise.resolve();
    expect(sent).toHaveLength(1);
    expect(sent[0]?.every((c) => !("run" in c))).toBe(true);
    expect(sent[0]).toEqual(nativeCommands(appCommands()));

    sidebarOpen.value = true; // no change: nothing sent
    expect(sent).toHaveLength(1);
    choose("pane:sidebar");
    expect(sidebarOpen.value).toBe(false);
    expect(sent).toHaveLength(2);
    expect(sent[1]?.find((c) => c.id === "pane:sidebar")?.label).toBe("Show Sidebar");

    // A greyed-out command, or one the page no longer has, does nothing.
    choose("pane:inspector");
    choose("no-such-command");
    expect(sent).toHaveLength(2);
    stop();
    sidebarOpen.value = true;
    expect(sent).toHaveLength(2);
  });
});
