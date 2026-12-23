// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's single state and the actions the Open screen and the header
// take. Every project is opened here, so each path records Recent's summary
// and reports a failure the same way.

import type { NativeMenu } from "./menu-commands.ts";
import { effect, signal } from "@preact/signals";
import type { Files } from "@c65llc/gantry-core";

import { getCore } from "./core.ts";
import { fetchDemo, holdsDemo } from "./demo.ts";
import { canOpenInPlace, createProjectFolder, FsAccessHost, openFolder, reconnect, summaryRecorder } from "./host/fsaccess.ts";
import type { RecentEntry } from "./host/fsaccess.ts";
import type { Host, ScopeFn } from "./host/host.ts";
import { createMemoryHost } from "./host/memory.ts";
import { DELETED_LIST, fromDirectoryInput, fromDrop, ReadonlyHost } from "./host/readonly.ts";
import type { CliSetup } from "./components/CliPrompt.tsx";
import type { Bridge, TauriHost } from "./host/tauri.ts";
import { inTauri } from "./host/tauri-messages.ts";
import type { CliAction, CliRan, RecentCheckout } from "./host/tauri-messages.ts";
import { badgeFor, noBadge } from "./model/badge.ts";
import type { Badge } from "./model/badge.ts";
import { addIntake, byteSize, dropWithoutProject, MAX_HELD_BYTES, readCaptureFiles } from "./model/ingest.ts";
import type { Intake } from "./model/ingest.ts";
import { arrivalFor } from "./arrival.ts";
import { navigate, replaceRoute, route } from "./router.ts";
import { createState } from "./state.ts";

export const app = createState(getCore(), {
  showing: () => route.value,
  // The desktop app keeps a History (src-tauri/src/history.rs).
  hasHistory: () => app.host.peek()?.kind === "tauri",
});

/** What went wrong opening a project, in words the user can act on; null when nothing did. */
export const openError = signal<string | null>(null);
/** A project is being opened. */
export const opening = signal(false);

const scope: ScopeFn = (files) => getCore().scope(files);

async function openWith(make: () => Promise<Host>): Promise<void> {
  if (opening.value) return;
  // With no project open, the address is what the reader followed here to see.
  const wanted = app.host.value === null ? route.value : { name: "open" as const };
  opening.value = true;
  openError.value = null;
  try {
    const host = await make();
    await app.open(host);
    void refreshWatchFolder(host);
    const { to, notice } = arrivalFor(wanted, app.model.value);
    if (to === wanted) replaceRoute(to);
    else navigate(to);
    if (notice) app.notices.value = notice;
  } catch (err) {
    // The picker's own Cancel is not an error.
    if (!(err instanceof DOMException && err.name === "AbortError")) openError.value = describe(err);
  } finally {
    opening.value = false;
  }
}

function describe(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return `Gantry could not open the project (${String(err)}). Try again, or choose another folder.`;
}

export const openExample = () =>
  openWith(async () => {
    const { exampleFiles, EXAMPLE_NAME } = await import("./example.ts");
    return createMemoryHost(exampleFiles, { name: EXAMPLE_NAME, scope });
  });

/** openMemory opens files (and blobs) held in memory: the e2e hook's way in (src/e2e-hook.ts). */
/**
 * openDemo opens one of uijig.com's example projects in memory (src/demo.ts),
 * for /app/?demo=<name>, evidence frames included. A route in the address,
 * such as #/ruling/<id>, is where the reader lands (openWith); without one, the Ledger.
 */
export async function openDemo(name: string): Promise<void> {
  await openWith(async () => {
    const demo = await fetchDemo(name);
    return holdsDemo(createMemoryHost(demo.files, { name: demo.name, scope, blobs: new Map(Object.entries(demo.blobs)) }), name);
  });
}

export const openMemory = (files: Files, name: string, blobs?: ReadonlyMap<string, Uint8Array>) =>
  openWith(() => Promise.resolve(createMemoryHost(files, { name, scope, ...(blobs ? { blobs } : {}) })));

export const openInPlace = () => openWith(() => openFolder({ scope }));

export const openRecent = (entry: RecentEntry) => openWith(() => reconnect(entry, { scope }));

export const openViewOnly = (files: FileList) => openWith(() => fromDirectoryInput(files, { scope }));

export const openDropped = (items: DataTransferItemList) => openWith(() => fromDrop(items, { scope }));

// --- the desktop app (web/desktop) ---------------------------------------------

/** Whether the app runs in the desktop app's window, which opens folders through Rust. */
export const desktop = inTauri();

const tauriHost = () => import("./host/tauri.ts");

/**
 * The files the desktop app brought in for a capture (dropped onto the
 * window, or settled in the project's watch folder) that the Ingest prompt
 * holds until they are recorded or cancelled; null when it holds none.
 */
export const intake = signal<Intake | null>(null);

/** What the Open screen says of a drop made with no project open; null when there was none. */
export const dropNotice = signal<string | null>(null);

/**
 * followDropsOn has the Open screen answer a drop onto the window made
 * with no project open: it says to open one first (or that a dropped
 * folder may be the project), and keeps nothing. Once a project is open,
 * its own subscription (openDesktop) takes the drops. The e2e hook calls
 * it over its stand-in for Rust; the desktop app, over Tauri's.
 */
export async function followDropsOn(bridge: Bridge): Promise<() => void> {
  const m = await tauriHost();
  return m.onDropped(bridge, (dropped) => {
    if (app.host.value === null) dropNotice.value = dropWithoutProject(dropped);
  });
}

// The open desktop project's files-changed and capture subscriptions,
// stopped when another project is opened.
let unfollow: (() => void) | undefined;

/**
 * openDesktop opens the folder make gives (null: the dialog was
 * cancelled), on Tauri's own bridge or the one given (the e2e hook's), and
 * follows its files-changed events and the captures brought in for it.
 */
function openDesktop(make: (m: Awaited<ReturnType<typeof tauriHost>>, bridge: Bridge) => Promise<TauriHost | null>, given?: Bridge): Promise<void> {
  return openWith(async () => {
    const m = await tauriHost();
    const bridge = given ?? m.tauriBridge();
    const host = await make(m, bridge);
    if (host === null) throw new DOMException("The folder dialog was cancelled.", "AbortError");
    unfollow?.();
    unfollow = undefined;
    intake.value = null;
    dropNotice.value = null;
    const stopChanges = await m.followChanges(host, app);
    const stopCaptures = await host.onCaptures((more) => {
      if (app.host.value === host) intake.value = addIntake(intake.value, more);
    });
    unfollow = () => {
      stopChanges();
      stopCaptures();
    };
    return host;
  });
}

/** openDesktopFolder asks for a folder through the native dialog. */
export const openDesktopFolder = () => openDesktop((m, bridge) => m.openDialog(bridge, { core: getCore() }));

/** openDesktopRecent reopens a recent checkout by the path desktopRecents gave. */
export const openDesktopRecent = (path: string) => openDesktop((m, bridge) => m.openRecentCheckout(bridge, path, { core: getCore() }));

/** openDesktopOn opens the folder bridge's dialog gives: the e2e hook's way into the desktop path, over a stand-in for Rust. */
export const openDesktopOn = (bridge: Bridge) => openDesktop((m) => m.openDialog(bridge, { core: getCore() }), bridge);

// --- New Project (`gantry init`) ---------------------------------------------------

/** The New Project dialog was asked for, from the File menu or the start screen. */
export const newProjectOpen = signal(false);

/**
 * canCreateProject says whether this window can write a new project: the
 * desktop app, or a browser that edits folders in place. VS Code's panel
 * cannot; its own folder is the project.
 */
export function canCreateProject(): boolean {
  if (app.host.value?.kind === "vscode") return false;
  return desktop || canOpenInPlace();
}

/**
 * newProjectBlocker is why New Project cannot run now, in words that say
 * what to do; null when it can. Opening another project would drop changes
 * not yet written or downloaded.
 */
export function newProjectBlocker(canCreate: boolean = canCreateProject()): string | null {
  if (!canCreate) return "New Project needs the desktop app or a browser that edits folders in place (Chrome, Edge). Open Gantry there and retry.";
  if (opening.value) return "A project is opening. Wait for it, then retry New Project.";
  if (app.dirty.value.size > 0 || Object.keys(app.pending.value).length > 0) return "Save or download your changes, then retry New Project.";
  return null;
}

/**
 * createProject is New Project: it asks for an empty folder, writes the
 * profile's starter files there (core.init, as `gantry init --profile`
 * writes them) and opens the new project, as Open Folder… does. In the
 * desktop app Rust asks for the folder (on bridge, the e2e hook's, when
 * given); in a browser call it from a click, as its picker needs one. A
 * failure says what to do next, on the start screen or as a notice.
 */
export async function createProject(profile: string, bridge?: Bridge): Promise<void> {
  const blocker = newProjectBlocker(bridge !== undefined || canCreateProject());
  if (blocker !== null) {
    app.notices.value = blocker;
    return;
  }
  const plan = () => getCore().init(profile);
  if (desktop || bridge) {
    await openDesktop(async (m, b) => m.createProject(b, await plan(), { core: getCore() }), bridge);
  } else {
    await openWith(() => createProjectFolder({ scope, plan }));
  }
  // The start screen shows openError; inside a project it is a notice.
  if (openError.value !== null && app.host.value !== null) {
    app.notices.value = openError.value;
    openError.value = null;
  }
}

/** Open a Figma node in the desktop user's system browser after activation. */
export async function openFigmaNode(id: string): Promise<void> {
  try {
    const native = await tauriHost();
    const host = app.host.value;
    const bridge = host?.kind === "tauri" && "bridge" in host ? (host as TauriHost).bridge : native.tauriBridge();
    await native.call(bridge, "open_figma_node", { id });
  } catch (err) {
    const detail = err instanceof Error ? err.message : "The browser command failed.";
    app.notices.value = `Gantry could not open the Figma node. ${detail} Try again or open the citation in your browser manually.`;
  }
}

/** Whether the current native project has a capture watcher that started successfully. */
export const watchFolderName = signal<string | null>(null);
let watchRequest = 0;

async function refreshWatchFolder(host: Host): Promise<void> {
  const request = ++watchRequest;
  watchFolderName.value = null;
  if (host.kind !== "tauri") return;
  try {
    const folder = await (host as TauriHost).getWatchFolder();
    if (request === watchRequest && app.host.value === host) watchFolderName.value = folder?.name ?? null;
  } catch (error) {
    if (request === watchRequest && app.host.value === host) app.notices.value = describe(error);
  }
}

/** Queues only the capture files explicitly selected for the current desktop project. */
export async function importCaptures(picked: readonly File[]): Promise<void> {
  const host = app.host.value;
  if (host?.kind !== "tauri" || picked.length === 0) return;
  const held = intake.value?.files.reduce((size, file) => size + byteSize(file.base64), 0) ?? 0;
  const selected = await readCaptureFiles(picked, MAX_HELD_BYTES - held);
  if (app.host.value === host) intake.value = addIntake(intake.value, selected);
}

/** chooseWatchFolder asks, through the native dialog, for the folder the open desktop project's captures arrive in. */
export async function chooseWatchFolder(): Promise<void> {
  const host = app.host.value;
  if (host?.kind !== "tauri") return;
  try {
    const set = await (host as TauriHost).setWatchFolder();
    if (set && app.host.value === host) {
      ++watchRequest;
      watchFolderName.value = set.name;
      app.notices.value = `Watching ${set.name} for captures: each file saved there from now on is offered for recording.`;
    }
  } catch (err) {
    app.notices.value = describe(err);
  }
}

/** The labels of the CLI runs the desktop app offers in the Project menu. */
export const CLI_RUN_LABELS: Record<CliAction, string> = {
  sweep: "Run Sweep",
  doctor: "Run Doctor",
  "lint-base": "Lint Against main",
  "evidence-pull": "Pull Evidence",
  "evidence-verify": "Verify Evidence",
  "extends-status": "Base Status",
  "extends-check": "Check Base for Updates",
  "extends-vendor": "Vendor Base",
  "extends-update": "Update Base",
};

/** The runs that write project files (gantry.lock.json, the vendored base, gantry.yaml's pin). */
const CLI_WRITES: ReadonlySet<CliAction> = new Set(["extends-vendor", "extends-update"]);

/** The CLI run in progress (its label) or its output; null when no run is shown. */
export const cliRun = signal<{ label: string; ran: CliRan | null } | null>(null);
let cliRunRequest = 0;

/**
 * runCli is Project → Run Sweep, Run Doctor, Lint Against main, Pull Evidence, Verify Evidence
 * and the base runs (Base Status, Check Base for Updates, Vendor Base, Update
 * Base) in the desktop app: Rust asks first, then runs the CLI the app
 * carries in the open project, and the output shows in a dialog. A run the
 * user declines shows nothing; one that finishes after the project changed
 * is dropped. A run that writes has the app read the project again, so it
 * is refused while edits are not yet on disk.
 */
export async function runCli(action: CliAction): Promise<void> {
  const host = app.host.value;
  if (host?.kind !== "tauri") return;
  const label = CLI_RUN_LABELS[action];
  if (CLI_WRITES.has(action) && app.dirty.value.size > 0) {
    app.notices.value = `Save your changes first: ${label} reads the project again afterwards, which would drop changes not yet on disk.`;
    return;
  }
  const request = ++cliRunRequest;
  cliRun.value = { label, ran: null };
  try {
    const ran = await (host as TauriHost).runCli(action);
    // Read the whole project again: a first vendor writes files the app never
    // loaded, which a check of the loaded files' stamps cannot find.
    if (ran !== null && CLI_WRITES.has(action) && app.host.value === host) {
      if (app.dirty.value.size > 0) {
        // Edited while it ran: a check of the disk now would read the project
        // again over the edits, so leave that until they are saved.
        app.notices.value = `${label} changed files on disk while you were editing. Save your changes, then reopen the project to read what it wrote.`;
      } else {
        await app.reload();
        if (app.host.value === host) app.notices.value = `Read the project again after ${label}.`;
      }
    }
    if (request !== cliRunRequest || app.host.value !== host) return;
    cliRun.value = ran === null ? null : { label, ran };
  } catch (err) {
    if (request !== cliRunRequest || app.host.value !== host) return;
    cliRun.value = null;
    app.notices.value = describe(err);
  }
}

/** closeCliRun hides the run's output, and forgets a run still going. */
export function closeCliRun(): void {
  ++cliRunRequest;
  cliRun.value = null;
}

/** Starts intake by asking for a folder, or stops the current watch. */
export async function toggleWatchFolder(): Promise<void> {
  const host = app.host.value;
  if (host?.kind !== "tauri") return;
  if (watchFolderName.value === null) {
    await chooseWatchFolder();
    return;
  }
  try {
    await (host as TauriHost).clearWatchFolder();
    if (app.host.value === host) {
      ++watchRequest;
      watchFolderName.value = null;
      app.notices.value = "Watch folder stopped. Import captures directly or choose a folder to start watching again.";
    }
  } catch (error) {
    if (app.host.value === host) app.notices.value = describe(error);
  }
}

/**
 * cliSetup is the desktop app's offer of the `gantry` command for the start
 * screen (src-tauri/src/cli.rs: cli_offer, cli_install, cli-changed); null
 * outside the desktop app.
 */
export const cliSetup: CliSetup | null = desktop
  ? {
      offered: async () => (await (await tauriHost()).tauriBridge().invoke("cli_offer")) === true,
      install: async () => {
        await (await tauriHost()).tauriBridge().invoke("cli_install");
      },
      onInstalled: async (handler) => (await tauriHost()).tauriBridge().listen("cli-changed", () => handler()),
    }
  : null;

/**
 * nativeMenu is the desktop app's menu bar, which shows the page's own
 * commands (menu-commands.ts): menu_commands sends them, and menu-command
 * says which one was chosen. Null outside the desktop app.
 */
export const nativeMenu: NativeMenu | null = desktop
  ? {
      setCommands: async (commands) => (await tauriHost()).tauriBridge().invoke("menu_commands", { commands }),
      onCommand: async (handler) => {
        const m = await tauriHost();
        return m.onMenuCommand(m.tauriBridge(), handler);
      },
    }
  : null;

/** The File menu's New Ruling…, New Defect… or New Pass… dialog to show (App.tsx), or null. */
export const newRecord = signal<"ruling" | "defect" | "pass" | "primer-line" | "rename-primer-line" | null>(null);

// A dialog's form is of the project it was opened on: opening another (or
// closing this one) dismisses it, so its save can never file the record in
// the wrong checkout.
let newRecordHost = app.host.peek();
effect(() => {
  const host = app.host.value;
  if (host === newRecordHost) return;
  newRecordHost = host;
  newRecord.value = null;
});

/** desktopRecents is the desktop app's recent checkouts, newest first. */
export const desktopRecents = async (): Promise<RecentCheckout[]> => {
  const m = await tauriHost();
  return m.recentCheckouts(m.tauriBridge());
};

// Drops onto the window before a project is open.
if (desktop) {
  void tauriHost()
    .then((m) => followDropsOn(m.tauriBridge()))
    .catch((err: unknown) => console.warn("Gantry could not listen for drops onto the window:", err));
}

// The badge follows the model (or says why there is none), and a recent
// checkout chosen in File → Open Recent opens like one chosen in the app.
if (desktop) {
  let sent: Promise<unknown> = Promise.resolve();
  let last = "";
  const push = (b: Badge) => {
    const key = JSON.stringify(b);
    if (key === last) return;
    last = key;
    // In order, one after another; a badge that cannot be set is not worth a notice.
    sent = sent
      .then(async () => {
        const m = await tauriHost();
        await m.setBadge(m.tauriBridge(), b.count, b.tooltip);
      })
      .catch((err: unknown) => console.warn("Gantry could not set its badge:", err));
  };
  effect(() => {
    const model = app.model.value;
    const failed = openError.value;
    push(failed !== null ? noBadge(failed) : model ? badgeFor(model) : noBadge("no project is open"));
  });
  void tauriHost()
    .then((m) => m.onMenuOpen(m.tauriBridge(), { folder: () => void openDesktopFolder(), recent: (path) => void openDesktopRecent(path) }))
    .catch((err: unknown) => console.warn("Gantry could not listen for the menu's Open Folder… and recent checkouts:", err));
}

/**
 * downloadChanges saves a view-only host's pending changes as a download
 * and says where they go: one file by its base name, so the notice names
 * its project-relative path; several, or any deletion, as a zip. With
 * nothing pending it gives the last download again (until the next edit),
 * since the browser may have blocked or lost it.
 */
export function downloadChanges(): void {
  const host = app.host.value;
  if (!(host instanceof ReadonlyHost)) return;
  const only = host.downloadPath();
  const { deleted } = host.downloadSummary();
  const name = host.downloadName();
  const url = URL.createObjectURL(host.downloadPending());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.hidden = true;
  // The link is put in the document for the click, which some browsers
  // need, and the URL outlives the click, as a browser may read the blob
  // after click returns.
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
  host.clearPending();
  app.markDownloaded();
  app.notices.value =
    only !== null
      ? `Downloaded ${name}. Save as ${only} in your project.`
      : `Downloaded ${name}. Unzip ${name} into ${host.name}` +
        (deleted.length > 0 ? `, then delete the files ${DELETED_LIST} lists, and that list too.` : ".");
}

// Recent shows each folder's counts as of its last lint. Most lints leave
// them as they were; summaryRecorder writes only a change, in order, and
// counts it as written once IndexedDB has it.
const recordSummary = summaryRecorder();
effect(() => {
  const host = app.host.value;
  const lint = app.lint.value;
  const model = app.model.value;
  if (!(host instanceof FsAccessHost) || !lint || !model) return;
  void recordSummary(host.recentId, {
    rulings: model.rulings.length,
    defects: model.defects.length,
    errors: lint.errors,
    warnings: lint.warnings,
  });
});
