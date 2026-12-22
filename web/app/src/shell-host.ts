// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// ShellHost is what the window's shell (components/AppShell.tsx, the start
// screen views/Open.tsx and shell.ts) needs from the app around it: its
// name and links, its views, and how it opens projects in the desktop app.
// Each app implements it once, in shell-adapter.ts, over its own store; the
// shell reads it from there and from nothing app-specific besides.

import type { ComponentChildren, JSX } from "preact";

import type { CliPrompt } from "./components/CliPrompt.tsx";
import type { MenuCommand, NativeMenu } from "./menu-commands.ts";
import type { RecentEntry } from "./host/fsaccess.ts";
import type { Route, RouteName } from "./router.ts";
import type { StudioEntry, SuiteApp } from "./studio.ts";

/** The desktop app's command line tools, as its start screen offers them (CliPrompt). */
export type ShellCliSetup = Parameters<typeof CliPrompt>[0]["setup"];

/** A project the desktop app remembers: reopened by its path. */
export interface ShellRecent {
  path: string;
  name: string;
  openedAt: number;
}

/** The desktop app's list of recent projects, from Rust. */
export interface ShellRecents {
  recents(): Promise<ShellRecent[]>;
}

/** One of the project menu's commands. */
export interface ShellMenuItem {
  label: string;
  kbd?: string | undefined;
  run?: () => void;
  href?: string;
  checked?: boolean;
}

export type ShellMenuEntry = ShellMenuItem | { heading: string } | "separator";

/** A view in the toolbar's switcher: the route it opens, and the routes it is current for. */
export interface ShellView {
  label: string;
  to: Route;
  match: RouteName[];
}

/** Host callbacks for the redesigned macOS workspace. */
export interface ShellStudio {
  app: SuiteApp;
  projectPath(): string | null;
  persistence(): { label: string; detail: string };
  entries(): StudioEntry[];
  wideStage(route: Route): boolean;
  status?(): { text: string; label: string; tone: string } | undefined;
}

export interface ShellHost {
  /** Available where the native host offers the suite workspace. */
  readonly studio?: ShellStudio | undefined;
  /** The app's name, as the start screen and About say it. */
  name: string;
  /** The start screen's and About's line under the name. */
  tagline: string;
  /** The app's documentation and source code. */
  docs: string;
  source: string;
  /** The app icon, as the PWA's manifest has it. */
  iconUrl: string;
  /** The file a project folder holds, as the start screen names it. */
  projectFile: string;

  /** The toolbar's view switcher. */
  views: ShellView[];
  /** subtitle is what the toolbar says under the project's name. */
  subtitle(r: Route, readonly: boolean): string;
  /** Where the toolbar's problems indicator goes, and whether that is a view of its own (current while shown). */
  problems: { to: Route; isView: boolean };
  /**
   * The app's own commands (menu-commands.ts), for the native menu and the
   * project menu alike: its File commands (New Screen…) go before Open
   * Folder…, its Project commands (Format Files, Generate…) after Recent.
   * Reactive.
   */
  commands(): MenuCommand[];
  /** The desktop app's native menu, or null outside it. */
  nativeMenu: NativeMenu | null;

  /**
   * ExternalLink is a link to a page on the web (the docs, the source).
   * external is the shell's externalLinks: false where a link would take
   * the window away from the app, so it is the label and the URL as text.
   */
  ExternalLink(props: { href: string; external: boolean; children: ComponentChildren }): JSX.Element;

  /** The desktop app's recent projects, or null outside it (then the browser's File System Access API is used). Reactive. */
  desktop(): ShellRecents | null;
  /** A value that changes each time the desktop app's recents may have changed (an open, a cancel, the menu). Reactive. */
  desktopRecentsChanged(): unknown;
  /** The desktop app's folder dialog, and reopening a recent project by its path. */
  openDesktopFolder(): Promise<unknown>;
  openDesktopRecent(path: string): Promise<unknown>;
  /** The shortcut the project menu shows for Open Folder… in the desktop app, if its File menu has one. */
  openFolderKbd: string | undefined;
  /** The command line tools to offer, in the desktop app until they are installed. Reactive. */
  cliSetup(): ShellCliSetup | null;

  /** recentCounts is a browser recent project's contents, as its row says them ("3 screens · 2 flows"), or null. */
  recentCounts(summary: NonNullable<RecentEntry["summary"]>): string | null;
  /** What a link followed here opens once a project is, such as "the screen trip.timeline", or null when the address names nothing. Reactive. */
  linkedTo(): string | null;
  /** A notice the start screen shows under its buttons (what a drop did), or null. Reactive. */
  notice(): string | null;

  /** pendingChanges is how many changes the open project holds that are not saved to disk (a view-only host's). */
  pendingChanges(): number;
}
