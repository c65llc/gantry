// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

import { useEffect, useId, useRef, useState } from "preact/hooks";

import { entriesForWorkspace, searchStudio, SUITE_APPS } from "../studio.ts";
import type { StudioEntry, SuiteApp } from "../studio.ts";
import { Icon } from "./icons.tsx";

interface TitlebarProps {
  projectPath: string;
  sidebar: boolean;
  presenting: boolean;
  toggleSidebar(): void;
  togglePresentation(): void;
  openSearch(): void;
}

export function StudioTitlebar({ projectPath, sidebar, presenting, toggleSidebar, togglePresentation, openSearch }: TitlebarProps) {
  return (
    <div class="studio-titlebar" data-tauri-drag-region>
      <button type="button" class="tb-btn" aria-label={sidebar ? "Hide sidebar" : "Show sidebar"} title={sidebar ? "Hide sidebar" : "Show sidebar"} onClick={toggleSidebar}>
        <Icon name="sidebar" />
      </button>
      <span class="studio-project-path" title={projectPath} aria-label={"Project path " + projectPath}>{projectPath}</span>
      <span class="toolbar__spacer" data-tauri-drag-region />
      <button type="button" class="studio-search button" onClick={openSearch}>
        <span>Search or jump…</span><kbd aria-hidden="true">⌘K</kbd>
      </button>
      <button type="button" class="button studio-present" aria-pressed={presenting} onClick={togglePresentation}>
        {presenting ? "Exit presentation" : "Present"}
      </button>
    </div>
  );
}

const SECTIONS = { ...SUITE_APPS, suite: "Actions" } as const;
const GLYPHS = { starboard: "✦", gantry: "✚", airframe: "✧" } as const;

export function StudioPalette({ entries, workspaceApp, close }: { entries: StudioEntry[]; workspaceApp: SuiteApp; close(): void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const id = useId();
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState(0);
  const [includeLinked, setIncludeLinked] = useState(false);
  const hasLinked = entries.some(entry => entry.app !== workspaceApp && entry.app !== "suite");
  const hits = searchStudio(entriesForWorkspace(entries, workspaceApp, includeLinked), query);
  // Keep related records together while retaining match score within their group.
  const order = [...new Set(hits.map(hit => hit.app))];
  const groups = order.map(app => ({ app, results: hits.filter(hit => hit.app === app) }));
  const ordered = groups.flatMap(group => group.results);
  const active = Math.min(selected, Math.max(0, ordered.length - 1));

  useEffect(() => {
    const modal = dialog.current;
    modal?.showModal();
    input.current?.focus();
    return () => modal?.close();
  }, []);
  useEffect(() => {
    document.getElementById(id + "-" + active)?.scrollIntoView({ block: "nearest" });
  }, [id, active]);

  function choose(entry: StudioEntry) {
    close();
    entry.run();
  }

  return (
    <dialog
      class="studio-palette"
      ref={dialog}
      aria-label="Search or jump"
      onCancel={(event) => { event.preventDefault(); close(); }}
    >
      <div class="studio-palette__search">
        <input
          ref={input}
          role="combobox"
          aria-label="Search workspace"
          aria-expanded="true"
          aria-controls={id}
          aria-activedescendant={ordered.length ? id + "-" + active : undefined}
          placeholder="Search by name or identifier"
          value={query}
          onInput={(event) => { setQuery(event.currentTarget.value); setSelected(0); }}
          onKeyDown={(event) => {
            if (event.key === "ArrowDown" || event.key === "ArrowUp") {
              event.preventDefault();
              if (ordered.length) setSelected((active + (event.key === "ArrowDown" ? 1 : ordered.length - 1)) % ordered.length);
            } else if (event.key === "Enter" && ordered[active] && !event.isComposing) {
              event.preventDefault();
              choose(ordered[active]);
            }
          }}
        />
        <button type="button" class="button" onClick={close}>Close</button>
      </div>
      <div id={id} class="studio-palette__results" role="listbox" aria-label="Search results">
        {groups.map(({ app, results }) => (
          <div key={app} role="group" aria-label={SECTIONS[app]}>
            <div class="studio-palette__group" aria-hidden="true">
              {app === "suite" ? null : <span class="studio-glyph" data-app={app}>{GLYPHS[app]}</span>}
              {SECTIONS[app]}
            </div>
            {results.map((entry) => {
              const index = ordered.indexOf(entry);
              return (
                <button key={entry.kind + ":" + entry.id} type="button" role="option" tabIndex={-1} id={id + "-" + index}
                  aria-selected={index === active} onClick={() => choose(entry)}>
                  <span>{entry.label}</span><span>{entry.detail || entry.id}</span>
                </button>
              );
            })}
          </div>
        ))}
        {!hits.length ? <p role="status">No matches. Try a different name or identifier.</p> : null}
      </div>
      <div class="studio-palette__hints">
        <span>↑ ↓ Navigate</span><span>↵ Open</span>
        {hasLinked ? (
          <label class="studio-palette__linked">
            <input type="checkbox" checked={includeLinked} onChange={event => {
              setIncludeLinked(event.currentTarget.checked);
              setSelected(0);
              input.current?.focus();
            }} />
            Include linked project records
          </label>
        ) : null}
      </div>
    </dialog>
  );
}
