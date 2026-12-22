// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The ledger: status and app filters on the left, the ruling-by-platform
// matrix and coverage in the work area, and the selected ruling's answer,
// proof and links in the inspector.

import { useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Model, Pass, Ruling } from "@c65llc/gantry-core";

import { AmendForm } from "../components/AmendForm.tsx";
import { AnswerForm } from "../components/AnswerForm.tsx";
import { hasRulingDraft } from "../drafts.ts";
import { Icon } from "../components/icons.tsx";
import type { IconName } from "../components/icons.tsx";
import { Markdown } from "../components/Markdown.tsx";
import { RefChip } from "../components/RefChip.tsx";
import { InInspector, InSidebar } from "../components/Slots.tsx";
import { isMissing } from "../model/assertions.ts";
import { applicablePlatforms, cellState, isActive, naPlatforms, overrideCount } from "../model/cells.ts";
import type { CellState } from "../model/cells.ts";
import { OWNER_MEANINGS, meaningOf } from "../model/labels.ts";
import { hrefFor, replaceRoute, route } from "../router.ts";
import type { Query, Route } from "../router.ts";
import { paneShows } from "../shell.ts";
import { app, newRecord, watchFolderName } from "../store.ts";
import { viewShortcut } from "../view-shortcut.ts";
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
    case "test-not-found":
      return "Test not found";
    case "open-defect":
      return `${s.defects.length} ${s.defects.length === 1 ? "Defect" : "Defects"}`;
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
  { status: "proposed", label: "Proposed", icon: "list" },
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

/** newestPasses is the model's passes by date, newest first. */
export function newestPasses(model: Model): Pass[] {
  return [...model.passes].sort((a, b) => (a.date === b.date ? b.id.localeCompare(a.id) : b.date.localeCompare(a.date)));
}

/** Passes lists the design passes, newest first, in the sidebar, and starts a new one; a started pass opens. */
export function PassList({ model, current }: { model: Model; current?: string }) {
  const passes = newestPasses(model);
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
              <a class="src-row src-row--two" href={hrefFor({ name: "pass", id: p.id })} aria-current={p.id === current ? "page" : undefined}>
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
        <button type="button" aria-keyshortcuts="N" class="button button--small button--plain" onClick={event => {
          event.currentTarget.focus();
          newRecord.value = "pass";
        }}>
          <Icon name="plus" />
          New pass
        </button>
        <span class="sidebar__count">
          {passes.length} {passes.length === 1 ? "pass" : "passes"}
        </span>
      </div>
    </section>
  );
}

/** RulingRecord is a ruling's record as the inspector shows it: a label column and its values. */
function RulingRecord({ ruling, model, onAmend }: { ruling: Ruling; model: Model; onAmend(): void }) {
  const citing = model.defects.filter((d) => d.rulings.includes(ruling.id));
  const passes = model.passes.filter((pass) => pass.rulings.includes(ruling.id));
  const [copied, setCopied] = useState("");
  const notApplicable = naPlatforms(model, ruling);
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
        <dd>
          {ruling.owner}
          {meaningOf(OWNER_MEANINGS, ruling.owner) ? <span class="ledger__gloss">: {meaningOf(OWNER_MEANINGS, ruling.owner)}</span> : null}
        </dd>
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
      <div class="ledger__inspector-section">
        <h3>Current answer</h3>
        {ruling.body.trim() ? <Markdown text={ruling.body} model={model} /> : <p>No answer recorded.</p>}
      </div>
      <div class="ledger__inspector-section">
        <h3>Platform rules</h3>
        <dl>
          {model.config.platforms.filter((platform) => !notApplicable.includes(platform)).map((platform) => (
            <div key={platform}>
              <dt>{platform}</dt>
              <dd>{ruling.cells[platform]?.default || "No rule recorded."}</dd>
              {Object.entries(ruling.cells[platform]?.apps ?? {}).map(([appName, answer]) => (
                <dd key={appName}>{appName} · {answer}</dd>
              ))}
            </div>
          ))}
        </dl>
        {notApplicable.length > 0 ? <p class="ledger__na">n/a on {notApplicable.join(", ")}</p> : null}
      </div>
      <div class="ledger__inspector-section">
        <h3>Assertions</h3>
        {ruling.assertions.length === 0 ? <p>No assertions recorded.</p> : (
          <ul class="ledger__assertions">
            {ruling.assertions.map((assertion, index) => (
              <li key={index}>
                <button type="button" class="button button--small" onClick={() => {
                  void navigator.clipboard.writeText(assertion.ref).then(
                    () => setCopied("Assertion copied."),
                    () => setCopied("Select the assertion symbol to copy it."),
                  );
                }}>{assertion.kind} · {assertion.platform}<span class="visually-hidden"> · Copy {assertion.ref}</span></button>
                <code>{assertion.ref}</code>
                {isMissing(model.config, app.lint.value?.tests, assertion) ? <span class="assertion-missing">Test not found</span> : null}
              </li>
            ))}
          </ul>
        )}
        <p class="ledger__copy-status" role="status">{copied}</p>
      </div>
      <div class="ledger__inspector-section">
        <h3>Evidence and defects</h3>
        <p>{citing.filter((defect) => !["closed", "wontfix"].includes(defect.status)).length} open · {passes.length} citing passes</p>
        <ul class="ref-chips">
          {passes.map((pass) => <RefChip key={`pass:${pass.id}`} model={model} target={`pass:${pass.id}`} />)}
          {citing.map((defect) => <RefChip key={`defect:${defect.id}`} model={model} target={`defect:${defect.id}`} />)}
        </ul>
      </div>
      <div class="ledger__inspector-actions">
        {!ruling.base ? (
          <button type="button" class="button button--primary" aria-keyshortcuts="A" onClick={onAmend} onKeyDown={event => {
            if (viewShortcut(event) !== "a") return;
            event.preventDefault();
            onAmend();
          }}>{ruling.status === "proposed" ? "Write the answer" : "Amend ruling"}</button>
        ) : null}
        <a class="button button--small" href={hrefFor({ name: "ruling", id: ruling.id })}>Open ruling</a>
      </div>
    </section>
  );
}

/**
 * RulingList is the sidebar of a ruling's own page: every ruling, the open
 * one marked, so the next one is a click away rather than a trip back to
 * the ledger.
 */
export function RulingList({ model, current }: { model: Model; current: string }) {
  const rulings = [...model.rulings].sort((a, b) => a.id.localeCompare(b.id));
  return (
    <nav class="sidebar__scroll" aria-labelledby="ruling-list">
      <h2 id="ruling-list" class="src-head">
        <a href={hrefFor({ name: "ledger" })}>Rulings</a>
      </h2>
      <ul class="ledger__pass-list">
        {rulings.map((r) => (
          <li key={r.id}>
            <a class="src-row src-row--two" href={hrefFor({ name: "ruling", id: r.id })} aria-current={r.id === current ? "page" : undefined}>
              <span class="src-row__text">
                <span>{r.noun || r.id}</span>
                <small class="ledger__pass-date"><code>{r.id}</code> · {r.status}{hasRulingDraft(r.id) ? " · not saved" : ""}</small>
              </span>
            </a>
          </li>
        ))}
      </ul>
    </nav>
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
        {ruling.status} · Owner <span title={meaningOf(OWNER_MEANINGS, ruling.owner)}>{ruling.owner}</span> · Apps {ruling.apps.length === 0 ? "all" : ruling.apps.join(", ")} · <code>{ruling.file}</code>
      </p>
      <Markdown class="ledger__detail-body" text={ruling.body} model={model} />
    </section>
  );
}

function LedgerPanel({ model, query }: { model: Model; query: Query | undefined }) {
  const amendment = useRef<HTMLDialogElement>(null);
  const [amendingId, setAmendingId] = useState<string | null>(null);
  useLayoutEffect(() => {
    if (amendingId !== null) amendment.current?.showModal();
  }, [amendingId]);
  const tests = app.lint.value?.tests;
  const status = query?.["status"] ?? ALL;
  const appFilter = query?.["app"] ?? ALL;
  const superseded = query?.["superseded"] === "1";
  const picked = query?.["selected"];
  const search = query?.["q"] ?? "";
  const allPlatforms = query?.["platforms"] === "all";
  const setFilter = (key: "status" | "app" | "superseded" | "selected" | "q" | "platforms", value: string) => {
    const current = route.peek();
    if (current.name !== "ledger" || (current.query?.[key] ?? "") === value) return;
    replaceRoute({ name: "ledger", query: { ...current.query, [key]: value } });
  };
  const q = search.trim().toLowerCase();
  const rulings = filterRulings(model.rulings, { status, app: appFilter, superseded }).filter(
    (r) => q === "" || r.id.toLowerCase().includes(q) || r.noun.toLowerCase().includes(q),
  );
  const extra = [...new Set(model.rulings.map((r) => r.status))].filter((s) => !STATUSES.some((x) => x.status === s)).sort();
  const statuses = [...STATUSES, ...extra.map((s) => ({ status: s, label: title(s), icon: "list" as IconName }))];
  // A platform every listed ruling leaves n/a is a column of "n/a": hidden until asked for.
  const applicable = applicablePlatforms(model, rulings);
  const platforms = allPlatforms || applicable.length === 0 ? model.config.platforms : applicable;
  const hiddenPlatforms = model.config.platforms.filter((p) => !platforms.includes(p));
  const selected = rulings.find((r) => r.id === picked) ?? rulings[0];
  const obligations = model.rulings.filter(isActive).flatMap((ruling) => model.config.platforms.map((platform) => cellState(model, ruling.id, platform, tests))).filter((state) => state.kind !== "na");
  const covered = obligations.filter((state) => state.kind === "ruled").length;
  const percent = obligations.length > 0 ? Math.round(covered * 100 / obligations.length) : null;
  const amending = model.rulings.find(ruling => ruling.id === amendingId);
  const amend = () => {
    if (!selected || selected.base) return;
    setAmendingId(selected.id);
  };
  return (
    <main id="main" tabIndex={-1} class="view view--full ledger" onKeyDown={event => {
      if (viewShortcut(event) !== "a" || !selected || selected.base) return;
      event.preventDefault();
      amend();
    }}>
      <InSidebar>
        <label class="search-field">
          <Icon name="search" />
          <span class="visually-hidden">Search rulings</span>
          <input type="search" value={search} placeholder="Search rulings" onInput={(e) => setFilter("q", e.currentTarget.value)} />
        </label>
        <div class="sidebar__scroll">
        <div class="sidebar-filters ledger__filters" role="group" aria-label="Filter rulings">
          <h2 class="src-head">Rulings</h2>
          <FilterRow icon="list" label="All rulings" count={model.rulings.length} pressed={status === ALL} onPress={() => setFilter("status", ALL)} />
          {statuses.map((s) => (
            <FilterRow
              key={s.status}
              icon={s.icon}
              label={s.label}
              count={model.rulings.filter((r) => r.status === s.status).length}
              pressed={status === s.status}
              onPress={() => setFilter("status", s.status)}
            />
          ))}
          {model.config.apps.length > 0 ? (
            <>
              <h2 class="src-head">Apps</h2>
              <FilterRow icon="app" label="All apps" pressed={appFilter === ALL} onPress={() => setFilter("app", ALL)} />
              {model.config.apps.map((a) => (
                <FilterRow key={a} icon="app" label={a} pressed={appFilter === a} onPress={() => setFilter("app", a)} />
              ))}
            </>
          ) : null}
        </div>
        <PassList model={model} />
        </div>
        {app.host.value?.kind === "tauri" ? (
          <p class="ledger__watch" role="status">Watch Folder: {watchFolderName.value === null ? "Off" : "Active"}</p>
        ) : null}
      </InSidebar>
      {selected ? (
        <InInspector>
          <RulingRecord key={selected.id} ruling={selected} model={model} onAmend={amend} />
        </InInspector>
      ) : null}
      <div class="subbar ledger__bar">
        <h1>Ledger</h1>
        <span class="ledger__count" role="status">
          {rulings.length} of {model.rulings.length} {model.rulings.length === 1 ? "ruling" : "rulings"}
        </span>
        <span class="toolbar__spacer" />
        <label class="ledger__check">
          <input
            type="checkbox"
            checked={superseded || status === "superseded"}
            disabled={status === "superseded"}
            onChange={(e) => setFilter("superseded", e.currentTarget.checked ? "1" : "")}
          />{" "}
          Show superseded
        </label>
        {hiddenPlatforms.length > 0 || allPlatforms ? (
          <label class="ledger__check" title={allPlatforms ? undefined : `n/a for every ruling listed: ${hiddenPlatforms.join(", ")}`}>
            <input type="checkbox" checked={allPlatforms} onChange={(e) => setFilter("platforms", e.currentTarget.checked ? "all" : "")} />{" "}
            Show n/a platforms{allPlatforms ? "" : ` (${hiddenPlatforms.length})`}
          </label>
        ) : null}
        <button type="button" class="button button--small button--primary" onClick={(event) => {
          event.currentTarget.focus();
          newRecord.value = "ruling";
        }}>
          New ruling
        </button>
      </div>
      <h2 id="ledger-heading" class="visually-hidden">
        Rulings by platform
      </h2>
      {model.rulings.length === 0 ? (
        <p class="view__note ledger__note">This project has no rulings yet. A ruling is one design question and its answer: start the first with New ruling.</p>
      ) : (
        <div class="ledger__scroll" role="region" aria-labelledby="ledger-heading" tabIndex={0}>
          <table class="ledger__table">
            <caption class="visually-hidden">Rulings, and each one's state on each platform</caption>
            <thead>
              <tr>
                <th scope="col">Ruling</th>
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
                <tr key={r.id} class={r.id === selected?.id ? "ledger__row ledger__row--selected" : "ledger__row"} onClick={() => setFilter("selected", r.id)}>
                  <th scope="row">
                    <a href={hrefFor({ name: "ruling", id: r.id })} onFocus={() => setFilter("selected", r.id)}>
                      <code>{r.id}</code>
                    </a>
                    <span class="ledger__noun">{r.noun}</span>
                    {r.status === "ruled" ? <span class="visually-hidden">ruled</span> : <span class="ledger__status" data-status={r.status}>{title(r.status)}</span>}
                    {hasRulingDraft(r.id) ? <span class="ledger__unsaved">Not saved</span> : null}
                  </th>
                  <td title={meaningOf(OWNER_MEANINGS, r.owner)}>{r.owner}</td>
                  {platforms.map((p) => {
                    const s = cellState(model, r.id, p, tests);
                    const extra = overrideCount(model, r.id, p);
                    return (
                      <td key={p} class={`ledger__cell ledger__cell--${s.kind}`} data-state={s.kind}>
                        <span class="ledger__state" title={s.kind === "na" ? r.cells[p]?.default : s.kind === "open-defect" ? s.defects.join(", ") : s.kind === "test-not-found" ? `No test called ${s.refs.join(", ")}` : undefined}>
                          {s.kind !== "na" ? <Icon name={s.kind === "ruled" ? "ok" : "warn"} /> : null}
                          {label(s)}
                          <span class="visually-hidden">
                            {" "}
                            for {r.id} on {p}{s.kind === "open-defect" ? `, ${s.defects.join(", ")}` : ""}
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
      <div class="ledger__coverage" role="status" aria-label="Obligation coverage">
        {percent === null ? "No applicable platform rules" : `Obligation coverage · ${percent}% · ${covered} of ${obligations.length} platform rules covered`}
      </div>
      {selected && paneShows() !== "inspector" ? <Detail ruling={selected} model={model} /> : null}
      <dialog ref={amendment} class="defect-dialog ledger__amend" aria-label={amending?.status === "proposed" ? "Answer ruling" : "Amend ruling"} onClose={() => setAmendingId(null)}>
        <div class="defect-form">
          {amending?.status === "proposed" ? <AnswerForm key={amending.id} model={model} ruling={amending} onDone={() => amendment.current?.close()} />
            : amending ? <AmendForm key={amending.id} model={model} ruling={amending} inDrawer onDone={() => amendment.current?.close()} /> : null}
        </div>
      </dialog>
    </main>
  );
}

/** LedgerView is the #/ledger page. */
export function LedgerView({ route }: { route: Route }) {
  const model = app.model.value;
  if (model) return <LedgerPanel model={model} query={route.name === "ledger" ? route.query : undefined} />;
  return (
    <main id="main" tabIndex={-1} class="view view--full ledger">
      <div class="subbar">
        <h1>Ledger</h1>
      </div>
      <p class="view__note ledger__note">Reading the project…</p>
    </main>
  );
}
