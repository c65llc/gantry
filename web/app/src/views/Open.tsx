// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// "Open a project": the mockup's first screen. Where the File System Access
// API exists (feature detection, never the user agent) the folder opens
// read-write and is remembered in Recent; elsewhere it opens view-only from
// a directory picker or a drop, and edits download as files. In the desktop
// app (web/desktop) the folder opens read-write through the native dialog,
// and Recent lists the checkouts the app remembers; until the `gantry`
// command is installed, the start screen also offers it (CliPrompt).

import { useEffect, useRef, useState } from "preact/hooks";

import { CliPrompt } from "../components/CliPrompt.tsx";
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
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d="M3 7h6l2 2h10v10H3z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" />
    </svg>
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
  const nameId = `recent-${entry.id}`;
  const lint = s
    ? s.errors > 0
      ? { text: `${s.errors} error${s.errors === 1 ? "" : "s"}`, tone: "error" }
      : s.warnings > 0
        ? { text: `${s.warnings} warning${s.warnings === 1 ? "" : "s"}`, tone: "warn" }
        : { text: "Clean", tone: "ok" }
    : null;
  return (
    <li class="recent__item">
      <div class="recent__info">
        <span class="recent__name" id={nameId}>
          {entry.name}
        </span>
        <span class="recent__meta">
          {s ? <span>{`${count(s.rulings, "ruling")} · ${count(s.defects, "defect")}`}</span> : null}
          {lint ? <span class={`pill pill--${lint.tone}`}>{lint.text}</span> : null}
          <span>{when(entry.openedAt)}</span>
        </span>
      </div>
      {entry.permission === "granted" ? (
        <button
          type="button"
          class="button button--small"
          aria-label={`Open ${entry.name}`}
          onClick={() => onOpen(entry)}
          disabled={opening.value}
        >
          Open
        </button>
      ) : entry.permission === "prompt" ? (
        <button
          type="button"
          class="button button--small button--primary"
          aria-label={`Reconnect folder ${entry.name}`}
          onClick={() => onOpen(entry)}
          disabled={opening.value}
        >
          Reconnect folder
        </button>
      ) : (
        <p class="recent__denied">
          Access to this folder is blocked. Allow it in the browser’s site settings for this page, or use Open folder…
          to pick it again.
        </p>
      )}
    </li>
  );
}

/** A recent checkout in the desktop app: reopened by the path the app itself remembers. */
function DesktopRecentRow({ entry, onOpen }: { entry: RecentCheckout; onOpen: (path: string) => void }) {
  return (
    <li class="recent__item">
      <div class="recent__info">
        <span class="recent__name">{entry.name}</span>
        <span class="recent__meta">
          <span class="recent__path">{entry.path}</span>
          <span>{when(entry.openedAt)}</span>
        </span>
      </div>
      <button
        type="button"
        class="button button--small"
        aria-label={`Open ${entry.name}`}
        onClick={() => onOpen(entry.path)}
        disabled={opening.value}
      >
        Open
      </button>
    </li>
  );
}

export function Open() {
  const inPlace = desktop || canOpenInPlace();
  const [recent, setRecent] = useState<RecentEntry[]>([]);
  const [checkouts, setCheckouts] = useState<RecentCheckout[]>([]);
  const [dragging, setDragging] = useState(false);
  // dragenter and dragleave fire on every child the pointer crosses, a
  // child's enter before its parent's leave, so the page counts them and is
  // left only when the count is back to 0.
  const drags = useRef(0);
  const picker = useRef<HTMLInputElement>(null);
  // Recent is read asynchronously; an answer after the screen is gone (a
  // project opened meanwhile) is dropped.
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const refreshRecent = () => {
    if (desktop) {
      desktopRecents()
        .then((entries) => {
          if (mounted.current) setCheckouts(entries);
        })
        .catch(() => undefined); // no recents file yet, or none readable: Recent stays empty
      return;
    }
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
  const reopenCheckout = (path: string) => {
    void openDesktopRecent(path).finally(refreshRecent);
  };

  useEffect(() => {
    if (picker.current) picker.current.webkitdirectory = true;
  }, []);

  const error = openError.value;
  const busy = opening.value;

  return (
    <main
      id="main"
      tabIndex={-1}
      class={`open${dragging ? " open--dragging" : ""}`}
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
        // The desktop app opens folders through its dialog alone.
        if (e.dataTransfer && !desktop) void openDropped(e.dataTransfer.items);
      }}
    >
      <div class="open__inner">
        <section class="open__intro" aria-labelledby="open-title">
          <h1 id="open-title">Open a Gantry project</h1>
          <p class="open__lede">
            Pick the folder that holds <code>gantry.yaml</code>.{" "}
            {inPlace
              ? "Gantry reads and writes the files in place."
              : "Gantry reads the files in place; your edits download as files to copy into the project."}{" "}
            Nothing leaves this device.
          </p>
          <div class="open__actions">
            {desktop ? (
              <button type="button" class="button button--primary" onClick={() => void openDesktopFolder().finally(refreshRecent)} disabled={busy}>
                <FolderIcon />
                Open folder…
              </button>
            ) : inPlace ? (
              <button type="button" class="button button--primary" onClick={() => void openInPlace()} disabled={busy}>
                <FolderIcon />
                Open folder…
              </button>
            ) : (
              <button type="button" class="button button--primary" onClick={() => picker.current?.click()} disabled={busy}>
                <FolderIcon />
                Open folder (view only)
              </button>
            )}
            <button type="button" class="button" onClick={() => void openExample()} disabled={busy}>
              Try the example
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
          {desktop ? null : <p class="open__hint">You can also drop the project folder on this page.</p>}
          {busy ? (
            <p class="open__hint" role="status">
              Opening…
            </p>
          ) : null}
          {dropNotice.value ? (
            <p class="open__hint" role="status">
              {dropNotice.value}
            </p>
          ) : null}
          {error ? (
            <p class="alert" role="alert">
              {error}
            </p>
          ) : null}
        </section>

        {cliSetup ? <CliPrompt setup={cliSetup} /> : null}

        {checkouts.length > 0 ? (
          <section class="recent" aria-labelledby="recent-title">
            <h2 id="recent-title" class="section-title">
              Recent
            </h2>
            <ul class="recent__list">
              {checkouts.map((entry) => (
                <DesktopRecentRow key={entry.path} entry={entry} onOpen={reopenCheckout} />
              ))}
            </ul>
          </section>
        ) : null}

        {recent.length > 0 ? (
          <section class="recent" aria-labelledby="recent-title">
            <h2 id="recent-title" class="section-title">
              Recent
            </h2>
            <ul class="recent__list">
              {recent.map((entry) => (
                <RecentRow key={entry.id} entry={entry} onOpen={reopen} />
              ))}
            </ul>
          </section>
        ) : null}

        <section class="cards" aria-label="What this browser can do">
          {desktop ? (
            <div class="card">
              <h2>Edits in place</h2>
              <p>Gantry saves straight to the folder. Every edit goes through the same core as the CLI, and is linted, just like CI.</p>
            </div>
          ) : inPlace ? (
            <>
              <div class="card">
                <h2>Edits in place</h2>
                <p>This browser saves straight to the folder. Every edit goes through the same core as the CLI, and is linted, just like CI.</p>
              </div>
              <div class="card">
                <h2>Safari and Firefox</h2>
                <p>Read the ledger, lint it and look at its evidence. Edits download as files you copy into the project.</p>
              </div>
            </>
          ) : (
            <>
              <div class="card">
                <h2>View only here</h2>
                <p>
                  This browser opens projects to read the ledger, lint it and look at its evidence. Edits download as
                  files you copy into the project.
                </p>
              </div>
              <div class="card">
                <h2>Edits in place</h2>
                <p>Chrome and Edge can save straight to the folder. Every edit goes through the same core as the CLI, and is linted, just like CI.</p>
              </div>
            </>
          )}
          <div class="card">
            <h2>Same rules as the CLI</h2>
            <p>
              One core, compiled to WebAssembly. What passes here passes <code>gantry lint</code>; the rules that
              need git are listed as skipped.
            </p>
          </div>
        </section>
      </div>
    </main>
  );
}
