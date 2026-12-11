// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Gantry's ShellHost (shell-host.ts): what the shared shell
// (components/AppShell.tsx, views/Open.tsx, shell.ts) knows of Gantry.
// This file is Gantry's own; the shell files are the same in Starboard and
// Airframe, whose adapters say the same things of them.

import { signal } from "@preact/signals";
import { h } from "preact";

import { ReadonlyHost } from "./host/readonly.ts";
import type { Route } from "./router.ts";
import type { ShellHost, ShellMenuEntry } from "./shell-host.ts";
import { app, chooseWatchFolder, cliSetup, desktop, desktopRecents, dropNotice, openDesktopFolder, openDesktopRecent } from "./store.ts";

/** count is "1 ruling" or "3 defects". */
function count(n: number, one: string): string {
  return `${n} ${one}${n === 1 ? "" : "s"}`;
}

/** subtitleFor is what the toolbar says under the project's name: the selection, or the project's counts. */
export function subtitleFor(r: Route, readonly: boolean): string {
  const model = app.model.value;
  let what = model ? `${count(model.rulings.length, "ruling")} · ${count(model.defects.length, "defect")}` : "";
  if (r.name === "ruling") {
    const x = model?.rulings.find((y) => y.id === r.id);
    what = x ? (x.noun && x.noun !== x.id ? `${x.noun} · ${x.id}` : x.id) : r.id;
  } else if (r.name === "pass") {
    const p = model?.passes.find((y) => y.id === r.id);
    what = p ? `${p.id} ${p.title}`.trim() : r.id;
  } else if (r.name === "lint") {
    what = "Problems";
  }
  return readonly ? (what ? `View only · ${what}` : "View only") : what;
}

/**
 * Counts each open the desktop app's own ways made, or tried: opening moves
 * a checkout to the top of its recent list, and one that has moved or gone
 * leaves it, so the start screen reads the list again after each.
 */
const recentsChanged = signal(0);
const afterOpen = (open: Promise<void>) =>
  open.finally(() => {
    recentsChanged.value++;
  });

/** The desktop app's recents, from Rust; one object, so the start screen reads them once per change. */
const desktopList = { recents: () => desktopRecents() };

export const shellHost: ShellHost = {
  name: "Gantry",
  tagline: "Design decisions and defects, as plain files.",
  docs: "https://gantry.uijig.com",
  source: "https://github.com/c65llc/gantry",
  iconUrl: `${import.meta.env.BASE_URL}icons/icon-192.png`,
  projectFile: "gantry.yaml",

  // Lint is not a view of its own here: the toolbar's problems indicator opens it.
  views: [
    { label: "Ledger", to: { name: "ledger" }, match: ["ledger", "ruling", "pass"] },
    { label: "Defects", to: { name: "defects" }, match: ["defects"] },
    { label: "Compare", to: { name: "compare" }, match: ["compare"] },
  ],
  subtitle: subtitleFor,
  problems: { to: { name: "lint" }, isView: true },
  menuFirst: () => [],
  // A desktop project's captures folder, as the File menu has it.
  menuAfterRecent: (): ShellMenuEntry[] =>
    app.host.value?.kind === "tauri" ? ["separator", { label: "Watch Folder…", run: () => void chooseWatchFolder() }] : [],

  // In the desktop app (externalLinks false) a link is its label and URL as text.
  ExternalLink: ({ href, external, children }) => (external ? h("a", { href }, children) : h("span", null, children, ": ", href)),

  desktop: () => (desktop ? desktopList : null),
  desktopRecentsChanged: () => recentsChanged.value,
  // Arrows, not the functions themselves: the shell and the store import each other, so read them when called.
  openDesktopFolder: () => afterOpen(openDesktopFolder()),
  openDesktopRecent: (path) => afterOpen(openDesktopRecent(path)),
  openFolderKbd: "⌘O",
  cliSetup: () => cliSetup,

  recentCounts: (s) => `${count(s.rulings, "ruling")} · ${count(s.defects, "defect")}`,
  notice: () => dropNotice.value,

  pendingChanges: () => {
    const host = app.host.value;
    if (!(host instanceof ReadonlyHost)) return 0;
    const { changed, deleted } = host.downloadSummary();
    return changed.length + deleted.length;
  },
};
