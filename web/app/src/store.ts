// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's single state and the actions the Open screen and the header
// take. Every project is opened here, so each path records Recent's summary
// and reports a failure the same way.

import { effect, signal } from "@preact/signals";
import type { Files } from "@c65llc/gantry-core";

import { getCore } from "./core.ts";
import { FsAccessHost, openFolder, reconnect, summaryRecorder } from "./host/fsaccess.ts";
import type { RecentEntry } from "./host/fsaccess.ts";
import type { Host, ScopeFn } from "./host/host.ts";
import { createMemoryHost } from "./host/memory.ts";
import { DELETED_LIST, fromDirectoryInput, fromDrop, ReadonlyHost } from "./host/readonly.ts";
import type { TauriHost } from "./host/tauri.ts";
import { inTauri } from "./host/tauri-messages.ts";
import type { RecentCheckout } from "./host/tauri-messages.ts";
import { navigate } from "./router.ts";
import { createState } from "./state.ts";

export const app = createState(getCore());

/** What went wrong opening a project, in words the user can act on; null when nothing did. */
export const openError = signal<string | null>(null);
/** A project is being opened. */
export const opening = signal(false);

const scope: ScopeFn = (files) => getCore().scope(files);

async function openWith(make: () => Promise<Host>): Promise<void> {
  if (opening.value) return;
  opening.value = true;
  openError.value = null;
  try {
    const host = await make();
    await app.open(host);
    navigate({ name: "ledger" });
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

// The open desktop project's files-changed subscription, stopped when
// another project is opened.
let unfollow: (() => void) | undefined;

/** openDesktop opens the folder make gives (null: the dialog was cancelled) and follows its files-changed events. */
function openDesktop(make: (m: Awaited<ReturnType<typeof tauriHost>>) => Promise<TauriHost | null>): Promise<void> {
  return openWith(async () => {
    const m = await tauriHost();
    const host = await make(m);
    if (host === null) throw new DOMException("The folder dialog was cancelled.", "AbortError");
    unfollow?.();
    unfollow = undefined;
    unfollow = await m.followChanges(host, app);
    return host;
  });
}

/** openDesktopFolder asks for a folder through the native dialog. */
export const openDesktopFolder = () => openDesktop((m) => m.openDialog(m.tauriBridge(), { core: getCore() }));

/** openDesktopRecent reopens a recent checkout by the path desktopRecents gave. */
export const openDesktopRecent = (path: string) => openDesktop((m) => m.openRecentCheckout(m.tauriBridge(), path, { core: getCore() }));

/** desktopRecents is the desktop app's recent checkouts, newest first. */
export const desktopRecents = async (): Promise<RecentCheckout[]> => {
  const m = await tauriHost();
  return m.recentCheckouts(m.tauriBridge());
};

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
