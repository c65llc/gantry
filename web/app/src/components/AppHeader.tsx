// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The Midnight header bar: the brand, and inside a project its name, the
// view tabs, the lint summary, and (on a view-only host) the changes not
// saved to disk, with "Download N changed files".

import type { LintResult } from "@c65llc/gantry-core";
import { useEffect, useRef, useState } from "preact/hooks";

import { agentAvailable, agentOpen } from "../agent/store.ts";
import { DELETED_LIST, ReadonlyHost } from "../host/readonly.ts";
import { hrefFor, route } from "../router.ts";
import type { RouteName } from "../router.ts";
import { PENDING_LABEL } from "../copy.ts";
import { app, chooseWatchFolder, downloadChanges } from "../store.ts";

// The mark on its Midnight tile, as the site's favicon draws it.
const markUrl = `${import.meta.env.BASE_URL}favicon.svg`;

function Brand() {
  return (
    <a class="brand" href={hrefFor({ name: "open" })} aria-label="Gantry home">
      <img src={markUrl} width={24} height={24} alt="" />
      <span>Gantry</span>
    </a>
  );
}

/** count is "1 error" or "3 warnings". */
function count(n: number, one: string): string {
  return `${n} ${one}${n === 1 ? "" : "s"}`;
}

export function lintSummary(lint: LintResult | null): { text: string; label: string; tone: string } {
  if (!lint) return { text: "Linting…", label: "Linting the project", tone: "busy" };
  const errors = count(lint.errors, "error");
  const warnings = count(lint.warnings, "warning");
  const tone = lint.errors > 0 ? "error" : lint.warnings > 0 ? "warn" : "ok";
  return { text: `${errors} · ${warnings}`, label: `Lint: ${errors}, ${warnings}`, tone };
}

const tabs: { label: string; to: "ledger" | "defects" | "compare" | "lint"; match: RouteName[] }[] = [
  { label: "Ledger", to: "ledger", match: ["ledger", "ruling"] },
  { label: "Defects", to: "defects", match: ["defects"] },
  { label: "Compare", to: "compare", match: ["compare"] },
  { label: "Lint", to: "lint", match: ["lint"] },
];

export function OpenHeader() {
  return (
    <header class="app-header">
      <div class="app-header__start">
        <Brand />
      </div>
      <span class="app-header__meta">{__APP_VERSION__} · works offline</span>
    </header>
  );
}

/**
 * restoreFocus puts focus back on the Not saved to disk button, or, once a
 * download has taken it away, on the current view's tab in the header.
 */
function restoreFocus(toggle: HTMLButtonElement | null): void {
  setTimeout(() => {
    if (toggle?.isConnected) {
      toggle.focus();
      return;
    }
    const nav = document.querySelector<HTMLElement>('nav[aria-label="Project"]');
    (nav?.querySelector<HTMLElement>('[aria-current="page"]') ?? nav?.querySelector<HTMLElement>("a"))?.focus();
  }, 0);
}

/**
 * Pending is a view-only host's changes not saved to disk: a button with
 * their count that opens a panel listing the files changed and the files to
 * delete, and "Download N changed files". One changed file downloads by its base
 * name, so the panel shows the path to save it at. Once downloaded, the
 * button stays as "Downloaded — download again" until the next edit, so a
 * download the browser blocked or lost can be had again.
 */
function Pending({ host }: { host: ReadonlyHost }) {
  const [open, setOpen] = useState(false);
  const toggle = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLElement>(null);
  // The panel follows the pending changes; the host itself also keeps the
  // last download, for Download again.
  void app.pending.value;
  const again = host.isDownloaded();
  const { changed, deleted } = host.downloadSummary();
  const count = changed.length + deleted.length;

  // Opening moves focus into the panel; a click outside it closes it.
  useEffect(() => {
    if (!open) return;
    panelRef.current?.focus();
    const outside = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);

  if (count === 0) return null;
  const only = host.downloadPath();
  const close = () => {
    setOpen(false);
    restoreFocus(toggle.current);
  };
  return (
    <div class="pending" ref={box}>
      <button
        ref={toggle}
        type="button"
        class="button button--small pending__toggle"
        aria-expanded={open}
        aria-controls={open ? "pending-panel" : undefined}
        onClick={() => setOpen(!open)}
      >
        {again ? "Downloaded — download again" : `${PENDING_LABEL} (${count})`}
      </button>
      {open ? (
        <section
          ref={panelRef}
          id="pending-panel"
          class="pending__panel"
          aria-labelledby="pending-title"
          tabIndex={-1}
          onKeyDown={(e) => {
            if (e.key === "Escape") close();
          }}
        >
          <h2 id="pending-title" class="pending__title">
            {again ? "Changes downloaded" : "Changes not saved to disk"}
          </h2>
          <p class="pending__lede">
            {again
              ? `If the download did not arrive, download it again; it stays here until your next edit.`
              : `This browser opened ${host.name} view only. Download your changes and copy them into the project.`}
          </p>
          {changed.length > 0 ? (
            <>
              <h3 class="pending__heading" id="pending-changed">
                Changed
              </h3>
              <ul class="pending__list" aria-labelledby="pending-changed">
                {changed.map((p) => (
                  <li key={p}>
                    <code>{p}</code>
                  </li>
                ))}
              </ul>
            </>
          ) : null}
          {deleted.length > 0 ? (
            <>
              <h3 class="pending__heading" id="pending-deleted">
                To delete
              </h3>
              <ul class="pending__list" aria-labelledby="pending-deleted">
                {deleted.map((p) => (
                  <li key={p}>
                    <code>{p}</code>
                  </li>
                ))}
              </ul>
            </>
          ) : null}
          <div class="pending__actions">
            <button
              type="button"
              class="button button--small button--primary"
              onClick={() => {
                setOpen(false);
                downloadChanges();
                restoreFocus(toggle.current);
              }}
            >
              {again ? "Download again" : `Download ${count} changed file${count === 1 ? "" : "s"}`}
            </button>
            <p class="pending__where">
              {only !== null ? (
                <>
                  Save as <code>{only}</code> in your project
                </>
              ) : (
                <>
                  Downloads <code>{host.downloadName()}</code>: unzip it into the project folder
                  {deleted.length > 0 ? `, then delete the files ${DELETED_LIST} lists, and that list too` : ""}
                </>
              )}
            </p>
          </div>
        </section>
      ) : null}
    </div>
  );
}

export function ProjectHeader() {
  const host = app.host.value;
  const current = route.value.name;
  const summary = lintSummary(app.lint.value);
  return (
    <header class="app-header">
      <div class="app-header__start">
        <Brand />
        <span class="app-header__sep" aria-hidden="true">
          /
        </span>
        <span class="app-header__project">{host?.name}</span>
        {host?.kind === "readonly" ? <span class="badge">View only</span> : null}
        <nav class="project-nav" aria-label="Project">
          {tabs.map((t) => (
            <a
              key={t.to}
              href={hrefFor({ name: t.to })}
              aria-current={t.match.includes(current) ? "page" : undefined}
            >
              {t.label}
            </a>
          ))}
        </nav>
      </div>
      <div class="app-header__end">
        {host instanceof ReadonlyHost ? <Pending host={host} /> : null}
        {host?.kind === "tauri" ? (
          <button type="button" class="button button--small" onClick={() => void chooseWatchFolder()}>
            Watch folder…
          </button>
        ) : null}
        {agentAvailable(host?.kind) ? (
          <button
            type="button"
            class="button button--small agent-toggle"
            aria-expanded={agentOpen.value}
            onClick={() => (agentOpen.value = !agentOpen.value)}
          >
            Agent
          </button>
        ) : null}
        <a class={`pill pill--${summary.tone}`} href={hrefFor({ name: "lint" })} aria-label={summary.label}>
          {summary.text}
        </a>
      </div>
    </header>
  );
}
