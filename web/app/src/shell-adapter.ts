// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Gantry's ShellHost (shell-host.ts): what the shared shell
// (components/AppShell.tsx, views/Open.tsx, shell.ts) knows of Gantry.
// This file is Gantry's own; the shell files are the same in Starboard and
// Airframe, whose adapters say the same things of them.

import { effect, signal } from "@preact/signals";
import { h } from "preact";

import { recordOf } from "./arrival.ts";
import { countDrafts, hasDrafts } from "./drafts.ts";
import { CONFIG_FILE } from "./host/host.ts";
import { ReadonlyHost } from "./host/readonly.ts";
import { navigate, route } from "./router.ts";
import type { Route } from "./router.ts";
import type { MenuCommand } from "./menu-commands.ts";
import type { ShellHost, ShellStudio } from "./shell-host.ts";
import type { StudioEntry } from "./studio.ts";
import { historyFiles, recordShowing } from "./record-files.ts";
import { canRedo, canUndo, redo, redoLabel, undo, undoLabel } from "./undo.ts";
import { menuTitle, saveAs } from "./undo-steps.ts";
import { createSuiteLinks } from "./host/suite-catalog.ts";
import type { EditOutcome } from "./state.ts";
import { CLI_ACTIONS } from "./host/tauri-messages.ts";
import { app, canCreateProject, chooseWatchFolder, CLI_RUN_LABELS, cliSetup, createProject, desktop, desktopRecents, dropNotice, nativeMenu, newProjectBlocker, newProjectOpen, newRecord, openDesktopFolder, openDesktopRecent, runCli } from "./store.ts";
import { connectGitAccess, gitAccess } from "./host/git-access.ts";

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
  if (hasDrafts()) what = what ? `Unsaved changes · ${what}` : "Unsaved changes";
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
/** newProject runs New Project with profile, then has Recent read again, as opening does. */
export const newProject = (profile: string) => afterOpen(createProject(profile));

/** The desktop app's recents, from Rust; one object, so the start screen reads them once per change. */
const desktopList = { recents: () => desktopRecents() };

/** say puts the outcome of a project command in the notice when it is not plain success. */
/** extendsBase reports whether the open project's gantry.yaml extends a base (as its loader reads it), which the base runs need. */
const extendsBase = () => app.model.value?.config?.extends !== undefined;

function say(done: Promise<EditOutcome>, what: string): void {
  done.then(
    (outcome) => {
      if (outcome === "pending") app.notices.value = `${what}: the changes wait for download.`;
    },
    (err: unknown) => {
      app.notices.value = `${what} did not run: ${err instanceof Error ? err.message : String(err)}`;
    },
  );
}

/**
 * gantryCommands is Gantry's own commands for both menus: in File, New
 * Project… (`gantry init`; with no project open too, where a folder can be
 * written), New Ruling…, New Defect…, New Pass… and New Primer Line…
 * (`gantry new`), Rename Primer Line… (`gantry rename-id`) and, in the desktop
 * app, Watch Folder… (a project's captures folder); in Project, Format
 * Files and Generate Pages (`gantry fmt`, `gantry generate`), and in the
 * desktop app Run Sweep…, Run Doctor…, Pull Evidence… and Verify Evidence…
 * (`gantry sweep`, `doctor`, `evidence pull`, `evidence verify`) and Base
 * Status…, Check Base for Updates…, Vendor Base… and Update Base… (`gantry
 * extends`), enabled when gantry.yaml extends a base. The editor's panel in
 * VS Code leaves the project commands to the extension.
 */
export function gantryCommands(): MenuCommand[] {
  const host = app.host.value;
  const creation: MenuCommand[] = canCreateProject()
    ? [{ id: "new-project", label: "New Project…", menu: "file", enabled: newProjectBlocker() === null, run: () => (newProjectOpen.value = true) }]
    : [];
  if (!host || app.model.value === null) return creation;
  const commands: MenuCommand[] = [
    ...creation,
    { id: "new-ruling", label: "New Ruling…", menu: "file", key: "CmdOrCtrl+N", run: () => (newRecord.value = "ruling") },
    { id: "new-defect", label: "New Defect…", menu: "file", key: "Shift+CmdOrCtrl+N", run: () => (newRecord.value = "defect") },
    { id: "new-pass", label: "New Pass…", menu: "file", run: () => (newRecord.value = "pass") },
    {
      id: "new-primer-line",
      label: "New Primer Line…",
      menu: "file",
      enabled: app.model.value.defects.length > 0,
      run: () => (newRecord.value = "primer-line"),
    },
    {
      id: "rename-primer-line",
      label: "Rename Primer Line…",
      menu: "file",
      enabled: app.model.value.primers.some((p) => p.lines.length > 0),
      run: () => (newRecord.value = "rename-primer-line"),
    },
  ];
  if (host.kind === "tauri") commands.push({ id: "watch-folder", label: "Watch Folder…", menu: "file", separator: true, run: () => void chooseWatchFolder() });
  if (host.kind === "vscode") return commands;
  return [
    ...commands,
    // The desktop app's Edit menu has them (src-tauri/src/menu.rs); the browser's window has no Edit menu of the app's.
    ...(host.kind === "tauri"
      ? []
      : [
          { id: "undo-edit", label: menuTitle("undo", undoLabel.value), menu: "project" as const, enabled: canUndo.value, run: () => void undo() },
          { id: "redo-edit", label: menuTitle("redo", redoLabel.value), menu: "project" as const, enabled: canRedo.value, run: () => void redo() },
        ]),
    { id: "format", label: "Format Files", menu: "project", separator: host.kind !== "tauri", run: () => say(app.tidy("format"), "Format Files") },
    { id: "generate", label: "Generate Pages", menu: "project", run: () => say(app.tidy("generate"), "Generate Pages") },
    // The desktop app runs the CLI it carries for these, asking first (store.ts runCli, src-tauri/src/cli_run.rs).
    ...(host.kind === "tauri"
      ? CLI_ACTIONS.map((action, i): MenuCommand => {
          const base = action.startsWith("extends-");
          return { id: `cli-${action}`, label: `${CLI_RUN_LABELS[action]}…`, menu: "project", separator: i === 0 || action === "extends-status", ...(base ? { enabled: extendsBase() } : {}), run: () => void runCli(action) };
        })
      : []),
  ];
}


function studioEntries(): StudioEntry[] {
  const model = app.model.value;
  if (!model) return [];
  return [
    ...model.rulings.map((record): StudioEntry => ({
      app: "gantry", kind: "ruling", id: record.id, label: record.noun || record.id, detail: "@ruling:" + record.id,
      run: () => navigate({ name: "ruling", id: record.id }),
    })),
    ...model.defects.map((record): StudioEntry => ({
      app: "gantry", kind: "defect", id: record.id, label: record.title || record.id, detail: record.id + " · " + record.status,
      run: () => navigate({ name: "defects", query: { focus: record.id } }),
    })),
    ...model.passes.map((record): StudioEntry => ({
      app: "gantry", kind: "pass", id: record.id, label: record.title || record.id, detail: record.id + " · " + record.status,
      run: () => navigate({ name: "pass", id: record.id }),
    })),
    ...model.frames.map((record): StudioEntry => ({
      app: "gantry", kind: "frame", id: record.id, label: record.id,
      detail: [record.platform, record.appearance].filter(Boolean).join(" · "),
      run: () => navigate({ name: "compare", query: { a: record.id } }),
    })),
  ];
}

function studioStatus() {
  const lint = app.lint.value;
  if (!lint) return undefined;
  const skipped = lint.tally.filter(row => row.rung === "history" && row.skipped === "no --base").length;
  if (skipped > 0) {
    const skippedChecks = count(skipped, "git check") + " skipped";
    const issueText = count(lint.errors, "error") + (lint.warnings ? " · " + count(lint.warnings, "warning") : "");
    return { text: issueText + " · " + skippedChecks, label: "Lint: " + issueText + ", " + skippedChecks, tone: lint.errors > 0 ? "error" : "warn" };
  }
  if (lint.errors || lint.warnings) return undefined;
  const synced = app.host.value?.canWrite && !app.dirty.value.size;
  return { text: synced ? "Synced · 0 issues" : "0 issues", label: synced ? "Synced, no project issues" : "No project issues", tone: "ok" };
}

interface StudioNativeBridge {
  invoke(command: string, values: Record<string, unknown>): Promise<unknown>;
}

const studioBranch = signal<string | null>(null);
const studioPath = signal<string | null>(null);
const studioNative = signal<StudioNativeBridge | null>(null);
const suiteLinks = createSuiteLinks();
export const { hasSuiteRecord, jumpToSuiteRecord } = suiteLinks;

export function enableStudio(bridge: StudioNativeBridge, rootOf: (host: unknown) => number | undefined): void {
  studioNative.value = bridge;
  suiteLinks.start({
    app: "gantry",
    invoke: (command, args) => bridge.invoke(command, args),
    root: () => rootOf(app.host.value),
    localEntries: () => app.currentModel.value === null ? null : studioEntries(),
    notice: message => { app.notices.value = message; },
  });
  // Settings… holds the app-wide Git access switch, kept by Rust (src-tauri/src/git_access.rs).
  void connectGitAccess((command, args) => bridge.invoke(command, args ?? {}));
  effect(() => {
    const rootId = rootOf(app.host.value);
    // Turning Git access off or on shows or hides the branch at once.
    void gitAccess.value?.denied;
    studioBranch.value = null;
    studioPath.value = null;
    if (rootId === undefined) return;
    let request = 0;
    const refresh = () => {
      const at = ++request;
      void bridge.invoke("studio_path", { rootId }).then(
        value => { if (at === request) studioPath.value = typeof value === "string" ? value : null; },
        (error: unknown) => console.warn("Gantry could not read the opened project’s folder path.", error),
      );
      void bridge.invoke("studio_branch", { rootId }).then(
        value => { if (at === request) studioBranch.value = typeof value === "string" ? value : null; },
        (error: unknown) => console.warn("Gantry could not read the opened project's branch.", error),
      );
    };
    refresh();
    window.addEventListener("focus", refresh);
    return () => {
      request++;
      window.removeEventListener("focus", refresh);
    };
  });
}

const studio: ShellStudio = {
  app: "gantry",
  projectPath: () => studioPath.value,
  persistence: () => app.host.value?.kind === "memory"
    ? { label: "Example Sandbox", detail: "Example edits are held in this session. Open a folder to save changes to disk." }
    : { label: studioBranch.value ? "Disk · " + studioBranch.value : "Disk", detail: "Changes are written to the opened project folder." },
  entries: () => [...studioEntries(), ...suiteLinks.entries()],
  wideStage: r => r.name === "compare",
  status: studioStatus,
};

export const shellHost: ShellHost = {
  get studio() { return studioNative.value ? studio : undefined; },
  name: "Gantry",
  tagline: "Design decisions and defects, as plain files.",
  docs: "https://gantry.uijig.com",
  source: "https://github.com/c65llc/gantry",
  iconUrl: `${import.meta.env.BASE_URL}icons/icon-192.png`,
  projectFile: "gantry.yaml",

  // Lint is not a view of its own here: the toolbar's problems indicator opens it.
  views: [
    { label: "Ledger", to: { name: "ledger" }, match: ["ledger", "ruling"] },
    { label: "Defects", to: { name: "defects" }, match: ["defects"] },
    { label: "Passes", to: { name: "passes" }, match: ["passes", "pass"] },
    { label: "Compare", to: { name: "compare" }, match: ["compare"] },
  ],
  subtitle: subtitleFor,
  problems: { to: { name: "lint" }, isView: true },
  commands: () => gantryCommands(),
  // A getter: the shell and the store import each other, so read it when asked.
  get nativeMenu() {
    return nativeMenu;
  },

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
  linkedTo: () => recordOf(route.value),
  notice: () => dropNotice.value,

  history: {
    files: historyFiles,
    reads: () => app.reads.value,
    record: () => recordShowing.value,
    undoLabel: () => undoLabel.value,
    redoLabel: () => redoLabel.value,
    problems: (texts) => app.restoreProblems(texts),
    restore: async (label, texts, shown) => {
      // The desktop app writes only under the content directory (fsops.rs), so this one would fail once it is asked for.
      if (CONFIG_FILE in texts && app.host.peek()?.content !== ".") {
        return `Not restored: Gantry doesn't write ${CONFIG_FILE}. Untick it to restore the rest, and make its change in your editor.`;
      }
      const outcome = await saveAs(label, () => app.applyRestore(texts, shown));
      if (outcome === "saved" || outcome === "pending") return null;
      return app.notices.peek() ?? "Not restored: another project was opened. Open this one again, then restore.";
    },
  },

  pendingChanges: () => {
    const host = app.host.value;
    if (!(host instanceof ReadonlyHost)) return countDrafts();
    const { changed, deleted } = host.downloadSummary();
    return countDrafts() + changed.length + deleted.length;
  },
};
