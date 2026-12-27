// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The defects board (#/defects): one column per status, in the defect
// schema's order, of cards filtered by platform, class and severity, the
// filters being source lists in the window's sidebar. The filters live in the URL's query (#/defects?platform=ios&class=unread),
// so a filtered board can be linked to and survives a reload; changing one
// replaces the history entry rather than adding one. New defect opens the
// filing dialog, and each card not yet done opens its close dialog; when
// a dialog shuts, focus goes back to what opened it, or, when that is gone
// (the card moved column), to New defect.

import { useEffect, useRef, useState } from "preact/hooks";
import type { Model } from "@c65llc/gantry-core";

import { CloseDefect } from "../components/CloseDefect.tsx";
import { DefectCard } from "../components/DefectCard.tsx";
import { DefectRecord } from "../components/DefectRecord.tsx";
import { NewDefect } from "../components/NewDefect.tsx";
import { InInspector, InSidebar } from "../components/Slots.tsx";
import { hasDefectDraft } from "../drafts.ts";
import { columns, filterDefects, filterOfQuery, queryOfFilter, statusLabel } from "../model/defects.ts";
import type { DefectFilter } from "../model/defects.ts";
import { platformLabel } from "../platform-label.ts";
import { replaceRoute } from "../router.ts";
import type { Route } from "../router.ts";
import { app } from "../store.ts";
import { DEFECT_CLASS_MEANINGS, meaningOf } from "../model/labels.ts";
import "./defects.css";

/**
 * FilterList is one of the sidebar's source lists: All, then each value
 * gantry.yaml lists, the applied one pressed. A value from the URL that
 * gantry.yaml does not list is still shown, so the filter is visible.
 */
function FilterList({
  text,
  value,
  all,
  options,
  count,
  onChange,
  describe,
  name = (v) => v,
}: {
  text: string;
  value: string;
  all: string;
  options: readonly string[];
  count: (v: string) => number;
  onChange: (v: string) => void;
  /** Plain words for a value, shown on hover and read with it; undefined for none. */
  describe?: (v: string) => string | undefined;
  /** What a value is called; itself when not given. */
  name?: (v: string) => string;
}) {
  const shown = value === "" || options.includes(value) ? options : [...options, value];
  return (
    <div class="defects__filter" role="group" aria-label={text}>
      <h3 class="src-head" aria-hidden="true">
        {text}
      </h3>
      <button type="button" class="src-row" aria-pressed={value === ""} onClick={() => onChange("")}>
        <span class="src-row__text">{all}</span>
      </button>
      {shown.map((o) => (
        <button key={o} type="button" class="src-row" aria-pressed={value === o} title={describe?.(o)} aria-description={describe?.(o)} onClick={() => onChange(o)}>
          <span class="src-row__text">{name(o)}</span>
          <span class="src-row__badge">{count(o)}</span>
        </button>
      ))}
    </div>
  );
}

type Open = { kind: "new" } | { kind: "close" | "edit"; id: string } | null;

export function DefectsBoard({ model, filter, focus }: { model: Model; filter: DefectFilter; focus?: string | undefined }) {
  const [open, setOpen] = useState<Open>(null);
  const [layout, setLayout] = useState<"list" | "board">("list");
  const [status, setStatus] = useState<string | null>(null);
  const [picked, setPicked] = useState<string | undefined>(focus);
  const opener = useRef<HTMLElement | null>(null);
  const newButton = useRef<HTMLButtonElement>(null);
  const shown = filterDefects(model.defects, filter);
  const setFilter = (k: keyof DefectFilter, v: string) => replaceRoute({ name: "defects", query: queryOfFilter({ ...filter, [k]: v }) });

  // The opener is the button clicked, not document.activeElement: WebKit
  // does not focus a button on click.
  const show = (o: Open, from: HTMLElement) => {
    opener.current = from;
    setStatus(null);
    setOpen(o);
  };
  const done = (said: string | null, filed?: string | null) => {
    if (filed) setPicked(filed);
    setOpen(null);
    if (said !== null) setStatus(said);
    const back = opener.current;
    // After the render that unmounts the dialog, and moves a closed card.
    setTimeout(() => (back?.isConnected ? back : newButton.current)?.focus());
  };
  // #/defects?focus=D-043 scrolls that card into view and focuses it, once
  // per ID: filing from another view lands here.
  const focused = useRef<string | null>(null);
  useEffect(() => {
    if (focus === undefined || focused.current === focus) return;
    const card = [...document.querySelectorAll<HTMLElement>("[data-defect]")].find((el) => el.dataset["defect"] === focus);
    if (!card) return;
    focused.current = focus;
    setPicked(focus);
    card.scrollIntoView({ block: "center" });
    card.focus();
  }, [focus, model.defects]);
  const named = open !== null && open.kind !== "new" ? model.defects.find((d) => d.id === open.id) : undefined;
  const groups = columns(shown);
  // The first defect listed until one is picked, as the ledger's Inspector starts on its first ruling.
  const selected = shown.find((d) => d.id === picked) ?? groups.flatMap((c) => c.defects)[0];

  return (
    <>
      <InSidebar>
        <div class="sidebar__scroll">
          <div class="sidebar-filters defects__filters" role="group" aria-label="Filter defects">
            <FilterList text="Platform" all="All platforms" name={platformLabel} value={filter.platform} options={model.config.platforms} count={(v) => model.defects.filter((d) => d.platforms.includes(v)).length} onChange={(v) => setFilter("platform", v)} />
            <FilterList text="Class" all="All classes" value={filter.class} options={model.config.classes} count={(v) => model.defects.filter((d) => d.class === v).length} onChange={(v) => setFilter("class", v)} describe={(v) => meaningOf(DEFECT_CLASS_MEANINGS, v)} />
            <FilterList text="Severity" all="All severities" value={filter.severity} options={model.config.severities} count={(v) => model.defects.filter((d) => d.severity === v).length} onChange={(v) => setFilter("severity", v)} />
          </div>
        </div>
      </InSidebar>
      {selected ? (
        <InInspector>
          <DefectRecord key={selected.id} defect={selected} model={model} onStatus={setStatus}
            onEdit={(id, from) => show({ kind: "edit", id }, from)} onClose={(id, from) => show({ kind: "close", id }, from)} />
        </InInspector>
      ) : null}
      <div class="subbar defects__bar">
        <h1>Defects</h1>
        <span class="defects__count" role="status">
          {shown.length} of {model.defects.length} {model.defects.length === 1 ? "defect" : "defects"}
        </span>
        <span class="toolbar__spacer" />
        <div class="segmented" role="group" aria-label="Defect layout">
          <button type="button" aria-pressed={layout === "list"} onClick={() => setLayout("list")}>List</button>
          <button type="button" aria-pressed={layout === "board"} onClick={() => setLayout("board")}>Board</button>
        </div>
        <button ref={newButton} type="button" class="button button--small button--primary" onClick={(e) => show({ kind: "new" }, e.currentTarget)}>
          New defect{hasDefectDraft() ? " · not saved" : ""}
        </button>
      </div>
      <p class="defects__status" role="status">
        {status}
        {picked && !shown.some(d => d.id === picked) && model.defects.some(d => d.id === picked) ? (
          <button type="button" class="button button--small" onClick={() => replaceRoute({ name: "defects", query: { focus: picked } })}>
            Clear filters and show {picked}
          </button>
        ) : null}
      </p>
      <div class="defects__board" data-layout={layout}>
        {groups.map((c) => {
          const heading = `defects-col-${c.status}`;
          return (
            <section key={c.status} class="defects__column" aria-labelledby={heading} data-empty={c.defects.length === 0 ? "" : undefined}>
              <h2 id={heading}>
                {statusLabel(c.status)} <span class="defects__n">{c.defects.length}</span>
              </h2>
              {c.defects.length === 0 ? (
                layout === "list" ? null : <p class="defects__empty">None.</p>
              ) : (
                <ul class="defects__cards">
                  {c.defects.map((d) => (
                    <li key={d.id}>
                      <DefectCard defect={d} model={model} isSelected={d.id === selected?.id} onSelect={setPicked} onClose={(id, from) => show({ kind: "close", id }, from)} />
                    </li>
                  ))}
                </ul>
              )}
            </section>
          );
        })}
      </div>
      {open?.kind === "new" ? <NewDefect model={model} onDone={done} /> : null}
      {named && open?.kind === "close" ? <CloseDefect key={named.id} model={model} defect={named} onDone={done} /> : null}
      {named && open?.kind === "edit" ? <NewDefect key={named.id} model={model} defect={named} onDone={done} /> : null}
    </>
  );
}

/** DefectsView is the #/defects page. */
export function DefectsView({ route }: { route: Route }) {
  const model = app.model.value;
  const filter = filterOfQuery(route.name === "defects" ? route.query : undefined);
  return (
    <main id="main" tabIndex={-1} class="view view--full defects">
      {model === null ? (
        <>
          <div class="subbar">
            <h1>Defects</h1>
          </div>
          <p class="view__note defects__note">Reading the project…</p>
        </>
      ) : <DefectsBoard model={model} filter={filter} focus={route.name === "defects" ? route.query?.["focus"] : undefined} />}
    </main>
  );
}
