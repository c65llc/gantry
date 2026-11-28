// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The ledger: the project's rulings as a list (ID, noun, status, owner),
// and beside it the ruling × platform matrix, each cell's state in words
// as well as colour, linking to the ruling. Filterable by status and app;
// superseded rulings are hidden until asked for. A ruling whose apps are
// "all" (core reports none) matches every app.

import { useRef, useState } from "preact/hooks";
import type { Model, Ruling } from "@c65llc/gantry-core";

import { NewPass } from "../components/NewPass.tsx";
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

function Select({
  id,
  text,
  value,
  options,
  onChange,
}: {
  id: string;
  text: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (v: string) => void;
}) {
  return (
    <div class="ledger__field">
      <label for={id}>{text}</label>
      <select id={id} value={value} onChange={(e) => onChange(e.currentTarget.value)}>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );
}

export function LedgerPanel({ model }: { model: Model }) {
  const [status, setStatus] = useState(ALL);
  const [appFilter, setAppFilter] = useState(ALL);
  const [superseded, setSuperseded] = useState(false);
  const rulings = filterRulings(model.rulings, { status, app: appFilter, superseded });
  const statuses = [...new Set(model.rulings.map((r) => r.status))].sort();
  const platforms = model.config.platforms;
  return (
    <>
      <div class="ledger__filters" role="group" aria-label="Filter rulings">
        <Select
          id="ledger-status"
          text="Status"
          value={status}
          options={[{ value: ALL, label: "All statuses" }, ...statuses.map((s) => ({ value: s, label: s }))]}
          onChange={setStatus}
        />
        <Select
          id="ledger-app"
          text="App"
          value={appFilter}
          options={[{ value: ALL, label: "All apps" }, ...model.config.apps.map((a) => ({ value: a, label: a }))]}
          onChange={setAppFilter}
        />
        <label class="ledger__check">
          <input
            type="checkbox"
            checked={superseded || status === "superseded"}
            disabled={status === "superseded"}
            onChange={(e) => setSuperseded(e.currentTarget.checked)} />{" "}
          Show superseded
        </label>
      </div>
      <h2 id="ledger-heading" class="visually-hidden">
        Rulings by platform
      </h2>
      <p class="ledger__count" role="status">
        {rulings.length} of {model.rulings.length} rulings
      </p>
      {model.rulings.length === 0 ? (
        <p class="view__note">This project has no rulings yet.</p>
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
                <tr key={r.id}>
                  <th scope="row">
                    <a href={hrefFor({ name: "ruling", id: r.id })}>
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
    </>
  );
}

/** Passes lists the design passes, newest first, and starts a new one; a started pass opens. */
function Passes({ model }: { model: Model }) {
  const [asking, setAsking] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const passes = [...model.passes].sort((a, b) => (a.date === b.date ? b.id.localeCompare(a.id) : b.date.localeCompare(a.date)));
  return (
    <section class="ledger__passes" aria-labelledby="ledger-passes">
      <h2 id="ledger-passes">Passes</h2>
      {passes.length === 0 ? (
        <p class="view__note">This project has no design pass yet.</p>
      ) : (
        <ul class="ledger__pass-list">
          {passes.map((p) => (
            <li key={p.id}>
              <a href={hrefFor({ name: "pass", id: p.id })}>
                <code>{p.id}</code> {p.title}
              </a>
              {p.date ? <span class="ledger__pass-date"> {p.date}</span> : null}
            </li>
          ))}
        </ul>
      )}
      <button ref={button} type="button" class="button" onClick={() => setAsking(true)}>
        New pass
      </button>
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

/** LedgerView is the #/ledger page. */
export function LedgerView() {
  const model = app.model.value;
  return (
    <main id="main" tabIndex={-1} class="view">
      <h1>Ledger</h1>
      {model === null ? <p class="view__note">Reading the project…</p> : (
        <>
          <LedgerPanel model={model} />
          <Passes model={model} />
        </>
      )}
    </main>
  );
}
