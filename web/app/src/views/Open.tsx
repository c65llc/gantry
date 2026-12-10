// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// "Open a project": the start screen, the only branded screen. Where the
// File System Access API exists (feature detection, never the user agent)
// the folder opens read-write and is remembered in Recent; elsewhere it
// opens view-only from a directory picker or a drop, and edits download as
// files. In the desktop app (web/desktop) the folder opens read-write
// through the native dialog, and Recent lists the checkouts the app
// remembers; until the `gantry` command is installed, the start screen
// also offers it (CliPrompt). Recent sits in the window's sidebar.

import { useEffect, useRef, useState } from "preact/hooks";

import type { ComponentChildren } from "preact";

import { DOCS, ICON_URL, SOURCE, TAGLINE } from "../components/AppShell.tsx";
import { CliPrompt } from "../components/CliPrompt.tsx";
import { Icon } from "../components/icons.tsx";
import { inShell, InSidebar } from "../components/Slots.tsx";
import { aboutOpen } from "../shell.ts";
import { canOpenInPlace, restoreRecent } from "../host/fsaccess.ts";
import type { RecentEntry } from "../host/fsaccess.ts";
import type { RecentCheckout } from "../host/tauri-messages.ts";
import {
  cliSetup,
  desktop,
  desktopRecents,
  dropNotice,
  openDesktopFolder,
  openDesktopRecent,
  openDropped,
  openError,
  openExample,
  opening,
  openInPlace,
  openRecent,
  openViewOnly,
} from "../store.ts";

function FolderIcon() {
  return <Icon name="folder" />;
}

/**
 * Brand is the start screen's identity: the app icon, name and tagline.
 * Only the start screen carries it (@ruling:chrome-brand-on-start-only).
 */
function Brand() {
  return (
    <header class="brand">
      <img class="brand__icon" src={ICON_URL} width={72} height={72} alt="" />
      <div>
        <h1 class="brand__name">Gantry</h1>
        <p class="brand__tagline">{TAGLINE}</p>
      </div>
    </header>
  );
}

/** RecentList is the sidebar's Recent: a source list of two-line rows. */
function RecentList({ children, count }: { children: ComponentChildren; count: number }) {
  return (
    <InSidebar>
      <section class="recent" aria-labelledby="recent-title">
        <h2 id="recent-title" class="src-head">
          Recent
        </h2>
        {count > 0 ? <ul class="recent__list">{children}</ul> : <p class="recent__empty">No recent projects.</p>}
      </section>
    </InSidebar>
  );
}

/**
 * StartAbout is the browser start screen's caption: the docs, the source
 * (the AGPL's offer), what Gantry does not do, and About with the version.
 * The desktop app has these in its Help menu and About panel.
 */
function StartAbout({ externalLinks }: { externalLinks: boolean }) {
  return (
    <p class="start__about">
      {externalLinks ? (
        <>
          <a href={DOCS}>Docs</a>
          <a href={SOURCE}>Source (AGPL-3.0)</a>
        </>
      ) : (
        <>
          <span>Docs: {DOCS}</span>
          <span>Source (AGPL-3.0): {SOURCE}</span>
        </>
      )}
      <span>No account, no server, no telemetry.</span>
      <button type="button" class="link-button" onClick={() => (aboutOpen.value = true)}>
        About
      </button>
    </p>
  );
}

/** when is "Today", "Yesterday" or a short date. */
function when(at: number, now = Date.now()): string {
  const day = (t: number) => Math.floor((t - new Date(t).getTimezoneOffset() * 60_000) / 86_400_000);
  const ago = day(now) - day(at);
  if (ago <= 0) return "Today";
  if (ago === 1) return "Yesterday";
  return new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" }).format(at);
}

/** count is "1 ruling" or "3 defects". */
function count(n: number, one: string): string {
  return `${n} ${one}${n === 1 ? "" : "s"}`;
}

function RecentRow({ entry, onOpen }: { entry: RecentEntry; onOpen: (entry: RecentEntry) => void }) {
  const s = entry.summary;
  const lint = s ? (s.errors > 0 ? count(s.errors, "error") : s.warnings > 0 ? count(s.warnings, "warning") : "Clean") : null;
  const detail = [s ? `${count(s.rulings, "ruling")} · ${count(s.defects, "defect")}` : null, lint].filter(Boolean).join(" · ");
  return (
    <li class="recent__item">
      {entry.permission === "denied" ? (
        <div class="src-row src-row--two recent__row" aria-disabled="true">
          <Icon name="folder" />
          <span class="src-row__text">
            <span class="recent__name">{entry.name}</span>
            <small class="recent__denied">
              Access to this folder is blocked. Allow it in the browser’s site settings for this page, or use Open Folder… to pick it again.
            </small>
          </span>
        </div>
      ) : (
        <button type="button" class="src-row src-row--two recent__row" onClick={() => onOpen(entry)} disabled={opening.value}>
          <Icon name="folder" />
          <span class="src-row__text">
            {/* The name heard is the name seen, with what the row does first (WCAG 2.5.3). */}
            <span class="visually-hidden">{entry.permission === "prompt" ? "Reconnect folder " : "Open "}</span>
            <span class="recent__name">{entry.name}</span>
            {entry.permission === "prompt" ? <small aria-hidden="true">Reconnect folder</small> : <small>{detail}</small>}
          </span>
          <span class="src-row__badge" aria-hidden="true">
            {when(entry.openedAt)}
          </span>
        </button>
      )}
    </li>
  );
}

/** A recent checkout in the desktop app: reopened by the path the app itself remembers. */
function DesktopRecentRow({ entry, onOpen }: { entry: RecentCheckout; onOpen: (path: string) => void }) {
  return (
    <li class="recent__item">
      <button type="button" class="src-row src-row--two recent__row" title={entry.path} onClick={() => onOpen(entry.path)} disabled={opening.value}>
        <Icon name="folder" />
        <span class="src-row__text">
          <span class="visually-hidden">Open </span>
          <span class="recent__name">{entry.name}</span>
          <small class="recent__path">{entry.path}</small>
        </span>
        <span class="src-row__badge" aria-hidden="true">
          {when(entry.openedAt)}
        </span>
      </button>
    </li>
  );
}

/** useMounted is a ref that is true while the component is on screen: an answer after it is gone is dropped. */
function useMounted() {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  return mounted;
}

/** Status is the start screen's Opening…, what a drop did, and what went wrong opening. */
function Status() {
  const error = openError.value;
  return (
    <>
      {opening.value ? (
        <p class="start__hint" role="status">
          Opening…
        </p>
      ) : null}
      {dropNotice.value ? (
        <p class="start__hint" role="status">
          {dropNotice.value}
        </p>
      ) : null}
      {error ? (
        <p class="alert" role="alert">
          {error}
        </p>
      ) : null}
    </>
  );
}

export function Open({ externalLinks = true }: { externalLinks?: boolean }) {
  return desktop ? <DesktopOpen /> : <BrowserOpen externalLinks={externalLinks} />;
}

/** DesktopOpen is Open in the desktop app: its folder dialog and its recent checkouts, from Rust. */
function DesktopOpen() {
  const [recent, setRecent] = useState<RecentCheckout[]>([]);
  const mounted = useMounted();

  const refreshRecent = () => {
    desktopRecents()
      .then((entries) => {
        if (mounted.current) setRecent(entries);
      })
      .catch(() => undefined); // no recents file yet, or none readable: Recent stays empty
  };
  useEffect(refreshRecent, []);

  const busy = opening.value;
  return (
    <main id="main" tabIndex={-1} class="start">
      <div class="start__col">
        <Brand />
        <section class="start__open" aria-labelledby="open-title">
          <h2 id="open-title" class="start__title">
            Open a project
          </h2>
          <p class="start__lede">
            Choose the folder that holds <code>gantry.yaml</code>. Gantry reads and writes the files in place; nothing leaves this device.
          </p>
          <div class="start__actions">
            <button type="button" class="button button--primary" onClick={() => void openDesktopFolder().finally(refreshRecent)} disabled={busy}>
              <FolderIcon />
              Open Folder…
            </button>
            <button type="button" class="button" onClick={() => void openExample()} disabled={busy}>
              Open Example Project
            </button>
          </div>
          <Status />
        </section>
        {cliSetup ? <CliPrompt setup={cliSetup} /> : null}
      </div>
      {inShell.value || recent.length > 0 ? (
        <RecentList count={recent.length}>
          {recent.map((entry) => (
            <DesktopRecentRow key={entry.path} entry={entry} onOpen={(path) => void openDesktopRecent(path).finally(refreshRecent)} />
          ))}
        </RecentList>
      ) : null}
    </main>
  );
}

/** BrowserOpen is Open in a browser: the File System Access API where it exists, else view only. */
function BrowserOpen({ externalLinks }: { externalLinks: boolean }) {
  const inPlace = canOpenInPlace();
  const [recent, setRecent] = useState<RecentEntry[]>([]);
  const [dragging, setDragging] = useState(false);
  // dragenter and dragleave fire on every child the pointer crosses, a
  // child's enter before its parent's leave, so the page counts them and is
  // left only when the count is back to 0.
  const drags = useRef(0);
  const picker = useRef<HTMLInputElement>(null);
  // Recent is read asynchronously; an answer after the screen is gone (a
  // project opened meanwhile) is dropped.
  const mounted = useMounted();

  const refreshRecent = () => {
    if (!inPlace) return;
    restoreRecent()
      .then((entries) => {
        if (mounted.current) setRecent(entries);
      })
      .catch(() => undefined); // no IndexedDB (a private window, say): Recent stays empty
  };

  useEffect(refreshRecent, [inPlace]);

  // Reconnecting must run in the click itself (the browser asks only then);
  // afterwards Recent is read again, as a refusal may have changed it.
  const reopen = (entry: RecentEntry) => {
    void openRecent(entry).finally(refreshRecent);
  };

  useEffect(() => {
    if (picker.current) picker.current.webkitdirectory = true;
  }, []);

  const busy = opening.value;

  return (
    <main
      id="main"
      tabIndex={-1}
      class={`start${dragging ? " start--dragging" : ""}`}
      onDragEnter={() => {
        drags.current++;
        setDragging(true);
      }}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => {
        drags.current = Math.max(drags.current - 1, 0);
        if (drags.current === 0) setDragging(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        drags.current = 0;
        setDragging(false);
        if (e.dataTransfer) void openDropped(e.dataTransfer.items);
      }}
    >
      <div class="start__col">
        <Brand />
        <section class="start__open" aria-labelledby="open-title">
          <h2 id="open-title" class="start__title">
            Open a project
          </h2>
          <p class="start__lede">
            Choose the folder that holds <code>gantry.yaml</code>.{" "}
            {inPlace
              ? "Gantry reads and writes the files in place; nothing leaves this device."
              : "This browser opens projects view only: Gantry reads the files in place, and your edits download as files to copy into the project. Nothing leaves this device."}
          </p>
          <div class="start__actions">
            {inPlace ? (
              <button type="button" class="button button--primary" onClick={() => void openInPlace()} disabled={busy}>
                <FolderIcon />
                Open Folder…
              </button>
            ) : (
              <button type="button" class="button button--primary" onClick={() => picker.current?.click()} disabled={busy}>
                <FolderIcon />
                Open Folder (View Only)…
              </button>
            )}
            <button type="button" class="button" onClick={() => void openExample()} disabled={busy}>
              Open Example Project
            </button>
          </div>
          <input
            ref={picker}
            type="file"
            hidden
            onChange={(e) => {
              const files = e.currentTarget.files;
              if (files && files.length > 0) void openViewOnly(files);
              e.currentTarget.value = "";
            }}
          />
          <p class="start__hint">You can also drop the project folder on this window.</p>
          <Status />
        </section>
        <StartAbout externalLinks={externalLinks} />
      </div>
      {inPlace && (inShell.value || recent.length > 0) ? (
        <RecentList count={recent.length}>
          {recent.map((entry) => (
            <RecentRow key={entry.id} entry={entry} onOpen={reopen} />
          ))}
        </RecentList>
      ) : null}
    </main>
  );
}
