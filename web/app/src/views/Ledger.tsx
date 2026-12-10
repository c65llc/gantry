// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The ledger: the project's rulings as a table (ID, noun, status, owner),
// with the ruling × platform matrix, each cell's state in words (a status
// dot only repeats it), the ID linking to the ruling. The window's sidebar
// filters it by status and app, with the counts, and lists the passes with
// New pass; superseded rulings are hidden until asked for. A ruling whose
// apps are "all" (core reports none) matches every app. The selected row's
// ruling shows below the table, and its record in the inspector.

import { useRef, useState } from "preact/hooks";
import type { Model, Ruling } from "@c65llc/gantry-core";

import { Icon } from "../components/icons.tsx";
import type { IconName } from "../components/icons.tsx";
import { Markdown } from "../components/Markdown.tsx";
import { NewPass } from "../components/NewPass.tsx";
import { InInspector, InSidebar } from "../components/Slots.tsx";
import { cellState, overrideCount } from "../model/cells.ts";
import type { CellState } from "../model/cells.ts";
import { hrefFor, navigate } from "../router.ts";
import { app } from "../store.ts";
import "./ledger.css";

const ALL = "";

/** What a cell's state is called, in words. */
function label(s: CellState): string {
  switch (s.kind) {
    case "ruled":
      return "Ruled";
    case "na":
      return "n/a";
    case "missing-assertion":
      return "No assertion";
    case "open-defect":
      return `Open defect ${s.defects.join(", ")}`;
  }
}

/**
 * filterRulings is the rulings the filters leave: those with the status (any
 * when empty), for the app (a ruling for all apps, which core reports as no
 * apps, matches every app), and, unless superseded is set or the status
 * filter asks for superseded, not superseded.
 */
export function filterRulings(
  rulings: readonly Ruling[],
  f: { status: string; app: string; superseded: boolean },
): Ruling[] {
  return rulings.filter(
    (r) =>
      (f.superseded || f.status === "superseded" || r.status !== "superseded") &&
      (f.status === ALL || r.status === f.status) &&
      (f.app === ALL || r.apps.length === 0 || r.apps.includes(f.app)),
  );
}

/** The statuses the sidebar always lists, each with its glyph; any other a project uses follows them. */
const STATUSES: { status: string; label: string; icon: IconName }[] = [
  { status: "ruled", label: "Ruled", icon: "ok" },
  { status: "contested", label: "Contested", icon: "warn" },
  { status: "superseded", label: "Superseded", icon: "minus" },
];

const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** FilterRow is one source-list row that sets a filter: pressed while it is the one applied. */
function FilterRow({ icon, label, count, pressed, onPress }: { icon: IconName; label: string; count?: number; pressed: boolean; onPress: () => void }) {
  return (
    <button type="button" class="src-row" aria-pressed={pressed} onClick={onPress}>
      <Icon name={icon} />
      <span class="src-row__text">{label}</span>
      {count === undefined ? null : <span class="src-row__badge">{count}</span>}
    </button>
  );
}

/** Passes lists the design passes, newest first, in the sidebar, and starts a new one; a started pass opens. */
function Passes({ model }: { model: Model }) {
  const [asking, setAsking] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const passes = [...model.passes].sort((a, b) => (a.date === b.date ? b.id.localeCompare(a.id) : b.date.localeCompare(a.date)));
  return (
    <section class="ledger__passes" aria-labelledby="ledger-passes">
      <h2 id="ledger-passes" class="src-head">
        Passes
      </h2>
      {passes.length === 0 ? (
        <p class="recent__empty">No design pass yet.</p>
      ) : (
        <ul class="ledger__pass-list">
          {passes.map((p) => (
            <li key={p.id}>
              <a class="src-row src-row--two" href={hrefFor({ name: "pass", id: p.id })}>
                <Icon name="pass" />
                <span class="src-row__text">
                  <span>
                    <code>{p.id}</code> {p.title}
                  </span>
                  {p.date ? <small class="ledger__pass-date">{p.date}</small> : null}
                </span>
              </a>
            </li>
          ))}
        </ul>
      )}
      <div class="sidebar__bottom">
        <button ref={button} type="button" class="button button--small button--plain" onClick={() => setAsking(true)}>
          <Icon name="plus" />
          New pass
        </button>
        <span class="sidebar__count">
          {passes.length} {passes.length === 1 ? "pass" : "passes"}
        </span>
      </div>
      <p class="ledger__pass-status" role="status">
        {status}
      </p>
      {asking ? (
        <NewPass
          onDone={(said, filed) => {
            setAsking(false);
            if (filed !== null) {
              navigate({ name: "pass", id: filed });
              return;
            }
            setStatus(said);
            setTimeout(() => button.current?.focus());
          }}
        />
      ) : null}
    </section>
  );
}

/** RulingRecord is a ruling's record as the inspector shows it: a label column and its values. */
export function RulingRecord({ ruling, model }: { ruling: Ruling; model: Model }) {
  const citing = model.defects.filter((d) => d.rulings.includes(ruling.id));
  return (
    <section class="inspector" aria-labelledby="inspector-ruling">
      <h2 id="inspector-ruling" class="inspector__title">
        Ruling
      </h2>
      <dl class="inspector__form">
        <dt>ID</dt>
        <dd>
          <code>{ruling.id}</code>
        </dd>
        <dt>Noun</dt>
        <dd>{ruling.noun}</dd>
        <dt>Status</dt>
        <dd>{ruling.status}</dd>
        {ruling.supersededBy ? (
          <>
            <dt>Superseded by</dt>
            <dd>
              <a href={hrefFor({ name: "ruling", id: ruling.supersededBy })}>{ruling.supersededBy}</a>
            </dd>
          </>
        ) : null}
        <dt>Owner</dt>
        <dd>{ruling.owner}</dd>
        <dt>Apps</dt>
        <dd>{ruling.apps.length === 0 ? "all" : ruling.apps.join(", ")}</dd>
        <dt>Amended</dt>
        <dd>{ruling.amendments.length === 0 ? "never" : `${ruling.amendments.length}×`}</dd>
        <dt>Defects</dt>
        <dd>{citing.length === 0 ? "none" : citing.map((d) => d.id).join(", ")}</dd>
        <dt>File</dt>
        <dd>
          <code class="inspector__path">{ruling.file}</code>
        </dd>
      </dl>
      <a class="button button--small" href={hrefFor({ name: "ruling", id: ruling.id })}>
        Open ruling
      </a>
    </section>
  );
}

/** Detail is the selected ruling under the table: its answer and the rule on each platform. */
function Detail({ ruling, model }: { ruling: Ruling; model: Model }) {
  return (
    <section class="ledger__detail" aria-labelledby="ledger-detail">
      <h2 id="ledger-detail" class="ledger__detail-title">
        {ruling.noun || ruling.id} <code>{ruling.id}</code>
      </h2>
      <p class="ledger__detail-meta">
        {ruling.status} · Owner {ruling.owner} · Apps {ruling.apps.length === 0 ? "all" : ruling.apps.join(", ")} · <code>{ruling.file}</code>
      </p>
      <Markdown class="ledger__detail-body" text={ruling.body} model={model} />
    </section>
  );
}

export function LedgerPanel({ model }: { model: Model }) {
  const [status, setStatus] = useState(ALL);
  const [appFilter, setAppFilter] = useState(ALL);
  const [superseded, setSuperseded] = useState(false);
  const [picked, setPicked] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const q = query.trim().toLowerCase();
  const rulings = filterRulings(model.rulings, { status, app: appFilter, superseded }).filter(
    (r) => q === "" || r.id.toLowerCase().includes(q) || r.noun.toLowerCase().includes(q),
  );
  const extra = [...new Set(model.rulings.map((r) => r.status))].filter((s) => !STATUSES.some((x) => x.status === s)).sort();
  const statuses = [...STATUSES, ...extra.map((s) => ({ status: s, label: title(s), icon: "list" as IconName }))];
  const platforms = model.config.platforms;
  const selected = rulings.find((r) => r.id === picked) ?? rulings[0];
  return (
    <>
      <InSidebar>
        <label class="search-field">
          <Icon name="search" />
          <span class="visually-hidden">Search rulings</span>
          <input type="search" value={query} placeholder="Search rulings" onInput={(e) => setQuery(e.currentTarget.value)} />
        </label>
        <div class="sidebar__scroll">
        <div class="sidebar-filters ledger__filters" role="group" aria-label="Filter rulings">
          <h2 class="src-head">Rulings</h2>
          <FilterRow icon="list" label="All rulings" count={model.rulings.length} pressed={status === ALL} onPress={() => setStatus(ALL)} />
          {statuses.map((s) => (
            <FilterRow
              key={s.status}
              icon={s.icon}
              label={s.label}
              count={model.rulings.filter((r) => r.status === s.status).length}
              pressed={status === s.status}
              onPress={() => setStatus(s.status)}
            />
          ))}
          {model.config.apps.length > 0 ? (
            <>
              <h2 class="src-head">Apps</h2>
              <FilterRow icon="app" label="All apps" pressed={appFilter === ALL} onPress={() => setAppFilter(ALL)} />
              {model.config.apps.map((a) => (
                <FilterRow key={a} icon="app" label={a} pressed={appFilter === a} onPress={() => setAppFilter(a)} />
              ))}
            </>
          ) : null}
        </div>
        <Passes model={model} />
        </div>
      </InSidebar>
      {selected ? (
        <InInspector>
          <RulingRecord ruling={selected} model={model} />
        </InInspector>
      ) : null}
      <div class="subbar ledger__bar">
        <h1>Ledger</h1>
        <span class="ledger__count" role="status">
          {rulings.length} of {model.rulings.length} rulings
        </span>
        <span class="toolbar__spacer" />
        <label class="ledger__check">
          <input
            type="checkbox"
            checked={superseded || status === "superseded"}
            disabled={status === "superseded"}
            onChange={(e) => setSuperseded(e.currentTarget.checked)}
          />{" "}
          Show superseded
        </label>
      </div>
      <h2 id="ledger-heading" class="visually-hidden">
        Rulings by platform
      </h2>
      {model.rulings.length === 0 ? (
        <p class="view__note ledger__note">This project has no rulings yet.</p>
      ) : (
        <div class="ledger__scroll" role="region" aria-labelledby="ledger-heading" tabIndex={0}>
          <table class="ledger__table">
            <caption class="visually-hidden">Rulings, and each one's state on each platform</caption>
            <thead>
              <tr>
                <th scope="col">ID</th>
                <th scope="col">Noun</th>
                <th scope="col">Status</th>
                <th scope="col">Owner</th>
                {platforms.map((p) => (
                  <th key={p} scope="col">
                    {p}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rulings.map((r) => (
                <tr key={r.id} class={r.id === selected?.id ? "ledger__row ledger__row--selected" : "ledger__row"} onClick={() => setPicked(r.id)}>
                  <th scope="row">
                    <a href={hrefFor({ name: "ruling", id: r.id })} onFocus={() => setPicked(r.id)}>
                      <code>{r.id}</code>
                    </a>
                  </th>
                  <td>{r.noun}</td>
                  <td>{r.status}</td>
                  <td>{r.owner}</td>
                  {platforms.map((p) => {
                    const s = cellState(model, r.id, p);
                    const extra = overrideCount(model, r.id, p);
                    return (
                      <td key={p} class={`ledger__cell ledger__cell--${s.kind}`} data-state={s.kind}>
                        <span class="ledger__state">
                          {label(s)}
                          <span class="visually-hidden">
                            {" "}
                            for {r.id} on {p}
                          </span>
                        </span>
                        {extra > 0 ? (
                          <span class="ledger__overrides">
                            +{extra} app {extra === 1 ? "override" : "overrides"}
                          </span>
                        ) : null}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {selected ? <Detail ruling={selected} model={model} /> : null}
    </>
  );
}

/** LedgerView is the #/ledger page. */
export function LedgerView() {
  const model = app.model.value;
  return (
    <main id="main" tabIndex={-1} class="view view--full ledger">
      {model === null ? (
        <>
          <div class="subbar">
            <h1>Ledger</h1>
          </div>
          <p class="view__note ledger__note">Reading the project…</p>
        </>
      ) : (
        <LedgerPanel model={model} />
      )}
    </main>
  );
}
