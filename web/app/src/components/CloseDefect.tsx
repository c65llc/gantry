// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Close a defect, in a modal dialog: the owes it closes with, in the CLI's
// grammar (gantry close --owes), picked as an assertion, a primer line, a
// gate#check or a ruling amendment, starting from the owes it already
// has. What the defect's class owes (ModelConfig.classOwes) is said up
// front, and what is still owed follows the picks. The dialog previews the
// close op through core.edit; while that preview's findings in the
// defect's file include defect-closed-owing (or owes-unresolved: an owe
// naming nothing that exists), Save stays disabled, so the app never
// writes a close the class has not been paid for. With no owe picked there
// is no preview: the op would keep the owes on disk, not the ones shown.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Defect, Model } from "@c65llc/gantry-core";

import { DOWNLOAD_HINT } from "../copy.ts";
import { saveMode } from "../model/amend.ts";
import { isMissing, missingWords, parseAssertion, suggestedTests } from "../model/assertions.ts";
import { acceptedKinds, ASSERTION_KINDS, BLOCKING_RULES, oweOf, oweString, stillOwed } from "../model/defects.ts";
import type { OweKind, OwePick } from "../model/defects.ts";
import { platformLabel } from "../platform-label.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";

interface Props {
  model: Model;
  defect: Defect;
  /** Called once the dialog has shut, with what to tell the board, if anything. */
  onDone: (status: string | null) => void;
}

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

/** What each kind of proof is called in the picker. */
const KIND_LABELS: Readonly<Record<OweKind, string>> = {
  assertion: "Test",
  primer: "Primer line",
  gate: "Gate check",
  amendment: "Ruling amendment",
};

const STAYS: Partial<Record<EditOutcome, string>> = {
  reloaded: "The defect changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.",
  failed: "Not saved: the notice says why.",
};

/** The picks a fresh picker of kind starts from. */
function freshPick(kind: OweKind, model: Model, d: Defect): OwePick {
  const c = model.config.classOwes[d.class];
  switch (kind) {
    case "assertion":
      return {
        kind,
        assertionKind: c?.assertionKinds.find((k) => (ASSERTION_KINDS as readonly string[]).includes(k)) ?? "ui-test",
        platform: d.platforms[0] ?? model.config.platforms[0] ?? "",
        symbol: "",
      };
    case "primer":
      return { kind, platform: "", line: "" };
    case "gate":
      return { kind, gate: "", check: "" };
    case "amendment":
      return { kind, ruling: "", date: "" };
  }
}

/** The primer lines a primer owe can name, rulings' platforms first. */
function primerChoices(model: Model, d: Defect): { value: string; label: string }[] {
  const primers = [...model.primers].sort((a, b) => Number(d.platforms.includes(b.platform)) - Number(d.platforms.includes(a.platform)));
  return primers.flatMap((p) =>
    p.lines.map((l) => ({
      value: oweString({ kind: "primer", platform: p.platform, line: l.id }) ?? "",
      label: `${platformLabel(p.platform)}: ${l.id}${l.right ? `: ${l.right}` : ""}`,
    })),
  );
}

/** The amendments an amendment owe can name, the defect's own rulings first, newest first within each. */
function amendmentChoices(model: Model, d: Defect): { value: string; label: string }[] {
  const rulings = [...model.rulings].sort((a, b) => Number(d.rulings.includes(b.id)) - Number(d.rulings.includes(a.id)));
  return rulings.flatMap((r) =>
    [...r.amendments].reverse().map((a) => ({
      value: oweString({ kind: "amendment", ruling: r.id, date: a.date }) ?? "",
      label: `${r.id} @ ${a.date}: ${a.summary}`,
    })),
  );
}

export function CloseDefect({ model, defect: d, onDone }: Props) {
  const ids = useId();
  const id = (name: string) => `${ids}-${name}`;
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<string | null>(null);
  const classOwes = model.config.classOwes[d.class];
  const kinds = acceptedKinds(classOwes);
  const testKinds = ASSERTION_KINDS.filter((k) => !classOwes?.assertionKinds.length || classOwes.assertionKinds.includes(k));
  const [owes, setOwes] = useState<string[]>(() => d.owes.map(oweOf).filter((o): o is string => o !== null));
  const [pick, setPick] = useState<OwePick>(() => freshPick(kinds[0] ?? "assertion", model, d));
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const mode = saveMode(app.host.value);
  const op = owes.length > 0 ? { op: "close" as const, defect: d.id, owes } : null;
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  const blocking = ready ? preview.diagnostics.filter((x) => x.file === d.file && BLOCKING_RULES.has(x.rule)) : [];
  const canSave = ready && blocking.length === 0 && !saving && mode !== "none";
  const picked = oweString(pick);
  const canAdd = picked !== null && !owes.includes(picked);
  // What is still owed, from the class's owes and the picks; when lint
  // still finds the close owing (or an owe naming nothing) for a reason
  // those do not cover, lint's words.
  let owed = stillOwed(classOwes, owes, "checklist");
  const tests = app.lint.value?.tests;
  const unknown = owes.flatMap((o) => {
    const named = parseAssertion(o.startsWith("assertion:") ? o.slice("assertion:".length) : "");
    return named && isMissing(model.config, tests, named) ? [missingWords(named, platformLabel(named.platform))] : [];
  });
  if (owed.length === 0) owed = blocking.length > 0 && unknown.length > 0 ? unknown : blocking.map((x) => x.message);
  const typed = pick.kind === "assertion" ? parseAssertion(`${pick.assertionKind}:${pick.platform}:${pick.symbol}`) : null;
  const isUnknown = typed !== null && isMissing(model.config, tests, typed);

  useEffect(() => {
    const el = dialog.current;
    if (el && !el.open) el.showModal();
  }, []);

  const shut = (said: string | null) => {
    result.current = said;
    dialog.current?.close();
  };

  function add() {
    if (picked === null || !canAdd) return;
    setOwes([...owes, picked]);
    setPick(freshPick(pick.kind, model, d));
  }

  // Enter in a proof's text field adds the proof; it never submits the form.
  function addOnEnter(e: KeyboardEvent) {
    if (e.key !== "Enter") return;
    e.preventDefault();
    add();
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave || !preview || "error" in preview) return;
    setSaving(true);
    setStatus(null);
    try {
      const outcome = await app.apply([preview.op]);
      if (outcome === "saved") shut(`Closed ${d.id}.`);
      else if (outcome === "pending") shut(`Queued the close of ${d.id} for download: ${DOWNLOAD_HINT}`);
      else if (outcome === "discarded") shut("Another project was opened, so the close was dropped.");
      else setStatus(STAYS[outcome] ?? null);
    } catch (err) {
      setStatus(`Not saved: ${message(err)}`);
    } finally {
      setSaving(false);
    }
  }

  const primers = primerChoices(model, d);
  const amendments = amendmentChoices(model, d);
  const gates = Object.keys(model.config.gates).sort();
  const checks = pick.kind === "gate" && Object.hasOwn(model.config.gates, pick.gate) ? model.config.gates[pick.gate] ?? [] : [];
  const classLine = d.class
    ? classOwes
      ? `Closure proof for ${d.class}`
      : `Add closure proof for ${d.class}. Any proof type is allowed.`
    : "Add closure proof. Any proof type is allowed.";

  return (
    <dialog ref={dialog} class="defect-dialog" aria-labelledby={id("h")} onClose={() => onDone(result.current)}>
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={id("h")}>Close {d.id}</h2>
        </div>
        <p class="defect-form__lead">
          {d.title}. {classLine}
        </p>
        <p class="defect-form__status" role="status">
          {status}
        </p>

        <section class="defect-form__owes" aria-labelledby={id("owes")}>
          <h3 id={id("owes")}>Closure proof</h3>
          {owes.length === 0 ? (
            <p class="defect-form__hint">Add proof that the defect is resolved.</p>
          ) : (
            <ul aria-label="Proof to close with" class="defect-form__owe-list">
              {owes.map((o) => (
                <li key={o}>
                  <code>{o}</code>{" "}
                  <button
                    type="button"
                    class="button button--small"
                    aria-label={`Remove ${o}`}
                    onClick={() => setOwes(owes.filter((x) => x !== o))}
                  >
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
          <div class="defect-form__row defect-form__picker">
            <div class="defect-form__field">
              <label for={id("kind")}>Kind</label>
              <select id={id("kind")} value={pick.kind} onChange={(e) => setPick(freshPick(e.currentTarget.value as OweKind, model, d))}>
                {kinds.map((kind) => <option key={kind} value={kind}>{KIND_LABELS[kind]}</option>)}
              </select>
            </div>
            {pick.kind === "assertion" ? (
              <>
                <div class="defect-form__field">
                  <label for={id("akind")}>Test kind</label>
                  <select id={id("akind")} value={pick.assertionKind} onChange={(e) => setPick({ ...pick, assertionKind: e.currentTarget.value })}>
                    {testKinds.map((k) => (
                      <option key={k} value={k}>
                        {k}
                      </option>
                    ))}
                  </select>
                </div>
                <div class="defect-form__field">
                  <label for={id("platform")}>Platform</label>
                  <select id={id("platform")} value={pick.platform} onChange={(e) => setPick({ ...pick, platform: e.currentTarget.value })}>
                    {model.config.platforms.map((p) => (
                      <option key={p} value={p}>
                        {platformLabel(p)}
                      </option>
                    ))}
                  </select>
                </div>
                <div class="defect-form__field">
                  <label for={id("symbol")}>Test</label>
                  <input
                    id={id("symbol")}
                    type="text"
                    list={id("tests")}
                    autocomplete="off"
                    placeholder="TabBarIOSTests.testOrder"
                    value={pick.symbol}
                    onInput={(e) => setPick({ ...pick, symbol: e.currentTarget.value })}
                    onKeyDown={addOnEnter}
                    aria-describedby={id("symbol-hint")}
                  />
                  <datalist id={id("tests")}>
                    {suggestedTests(app.lint.value?.tests, pick.platform, pick.symbol).map((name) => <option key={name} value={name} />)}
                  </datalist>
                  <span id={id("symbol-hint")} class="defect-form__hint" role="status">
                    {isUnknown ? <span class="assertion-missing">{missingWords(typed, platformLabel(typed.platform))}</span> : "A test in this project, by name. Gantry checks that it exists; your test runner runs it."}
                  </span>
                </div>
              </>
            ) : null}
            {pick.kind === "primer" ? (
              <div class="defect-form__field">
                <label for={id("primer")}>Primer line</label>
                <select
                  id={id("primer")}
                  value={oweString(pick) ?? ""}
                  onChange={(e) => {
                    const [, platform = "", line = ""] = e.currentTarget.value.split(":");
                    setPick({ kind: "primer", platform, line });
                  }}
                >
                  <option value="">{primers.length === 0 ? "This project has no primer lines" : "Choose a line…"}</option>
                  {primers.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
            ) : null}
            {pick.kind === "gate" ? (
              <>
                <div class="defect-form__field">
                  <label for={id("gate")}>Gate</label>
                  <select id={id("gate")} value={pick.gate} onChange={(e) => setPick({ ...pick, gate: e.currentTarget.value, check: "" })}>
                    <option value="">{gates.length === 0 ? "gantry.yaml declares no gates" : "Choose a gate…"}</option>
                    {gates.map((g) => <option key={g} value={g}>{g}</option>)}
                  </select>
                </div>
                <div class="defect-form__field">
                  <label for={id("check")}>Check</label>
                  <select id={id("check")} aria-describedby={id("check-hint")} value={pick.check} disabled={pick.gate === ""} onChange={(e) => setPick({ ...pick, check: e.currentTarget.value })}>
                    <option value="">{pick.gate === "" ? "Choose a gate first" : checks.length === 0 ? "This gate lists no checks" : "Choose a check…"}</option>
                    {checks.map((c) => <option key={c} value={c}>{c}</option>)}
                  </select>
                  <span id={id("check-hint")} class="defect-form__hint">Unverified. Closing records the check without running it. Choose a check that catches this defect and run {pick.gate ? <code>gantry sweep --gate {pick.gate}</code> : <code>gantry sweep</code>} before closing.</span>
                </div>
              </>
            ) : null}
            {pick.kind === "amendment" ? (
              <div class="defect-form__field">
                <label for={id("amendment")}>Amendment</label>
                <select
                  id={id("amendment")}
                  value={oweString(pick) ?? ""}
                  onChange={(e) => {
                    const v = e.currentTarget.value.slice("amendment:".length);
                    const at = v.lastIndexOf("@");
                    setPick(at < 0 ? { kind: "amendment", ruling: "", date: "" } : { kind: "amendment", ruling: v.slice(0, at), date: v.slice(at + 1) });
                  }}
                >
                  <option value="">{amendments.length === 0 ? "No ruling has an amendment" : "Choose an amendment…"}</option>
                  {amendments.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
            ) : null}
            <button type="button" class="button" disabled={!canAdd} onClick={add}>
              Add proof
            </button>
          </div>
        </section>

        <section class="defect-form__owed" aria-labelledby={id("owed")} aria-live="polite">
          <h3 id={id("owed")}>Missing proof</h3>
          {owed.length === 0 ? (
            <p class="defect-form__hint">Nothing is missing: this can be closed.</p>
          ) : (
            <ul aria-label="Missing proof">
              {owed.map((o) => (
                <li key={o}>{o}</li>
              ))}
            </ul>
          )}
        </section>

        <EditPreview preview={preview} asked={op !== null} />

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {mode === "queue" ? "Close for download" : "Close defect"}
          </button>
          <button type="button" class="button" onClick={() => shut(null)}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
