// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Amend a ruling: summary, what it replaces (a section of the ruling as of
// an earlier pass, or nothing), the kind of change, who, in which pass,
// the assertions that now hold it and the frames that show it. The form
// builds one amend op, dated from the browser's clock, and shows what
// core.edit would write (a line diff against the file as it is) and the
// lint findings in it before anything is saved. Save goes through
// app.apply, so the write is checked against the disk like every other.
// A view-only folder queues the change for download instead; a host that
// can do neither keeps Save disabled. A save that fails leaves the
// amendment in memory and its write kept: the form then holds it
// (retained.ts) and offers Retry save, never a second amendment. What is
// typed and not saved is kept as the ruling's draft (drafts.ts), so looking
// at evidence elsewhere and coming back finds the form as it was left.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Diagnostic, EditOp, Model, Ruling } from "@c65llc/gantry-core";

import { getCore } from "../core.ts";
import { gateChecks, isMissing, missingWords, suggestedTests } from "../model/assertions.ts";
import { evidencePasses } from "../model/evidence.ts";
import { amendOp, emptyDraft, localDate, replacesOptions, saveMode } from "../model/amend.ts";
import type { AmendDraft } from "../model/amend.ts";
import { lineDiff } from "../model/linediff.ts";
import type { DiffLine } from "../model/linediff.ts";
import { DOWNLOAD_HINT } from "../copy.ts";
import type { EditOutcome } from "../state.ts";
import { draftOf, keepDraft, rulingDraftKey } from "../drafts.ts";
import { beginWrite, isWriting } from "../in-flight.ts";
import { refusal } from "../model/refusal.ts";
import { app } from "../store.ts";
import { FramePicker } from "./FramePicker.tsx";
import { RulingContentFields } from "./RulingContentFields.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

const CONTEXT = 3;

/**
 * A preview of op on the files as of one read of the project (reads):
 * the changed files with their diffs and findings, or why core refused it.
 */
type Preview =
  | { key: string; op: EditOp; files: { path: string; diff: DiffLine[] }[]; diagnostics: Diagnostic[] }
  | { key: string; op: EditOp; error: string };

/** hunks is diff with runs of unchanged lines beyond CONTEXT of a change folded to null. */
function hunks(diff: DiffLine[]): (DiffLine | null)[] {
  const near = diff.map((_, i) =>
    diff.slice(Math.max(0, i - CONTEXT), i + CONTEXT + 1).some((l) => l.op !== "same"),
  );
  const out: (DiffLine | null)[] = [];
  diff.forEach((l, i) => {
    if (near[i]) out.push(l);
    else if (out[out.length - 1] !== null) out.push(null);
  });
  return out;
}

const MARK: Record<DiffLine["op"], string> = { same: " ", add: "+", del: "-" };

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

const OUTCOME: Record<EditOutcome, string> = {
  saved: "Amendment saved.",
  pending: `Amendment queued for download: ${DOWNLOAD_HINT}`,
  reloaded: "The ruling changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.",
  failed: "Not saved.",
  discarded: "Another project was opened, so the amendment was dropped.",
};

const EMPTY = emptyDraft();

function touched(d: AmendDraft): boolean {
  const { body, cells, ...metadata } = d;
  return body !== undefined || Object.keys(cells ?? {}).length > 0 || Object.values(metadata).some((value) => Array.isArray(value) ? value.length > 0 : value !== "");
}

/**
 * AmendForm amends ruling: on the ruling's page behind its toggle, or open
 * from the start in the ledger's sheet (inDrawer), where the sheet's title
 * is the form's and Cancel or Close shut the sheet through onDone.
 */
export function AmendForm({ model, ruling, inDrawer = false, onDone }: { model: Model; ruling: Ruling; inDrawer?: boolean; onDone?: () => void }) {
  const ids = useId();
  const id = (name: string) => `${ids}-${name}`;
  const draftKey = rulingDraftKey("amend", ruling.id);
  const typed = draftOf<AmendDraft>(draftKey);
  // A form left with something in it is open when its reader comes back.
  const [open, setOpen] = useState(inDrawer || typed !== undefined);
  // The amendment a failed save holds: shown until its write lands, and no
  // longer a draft, as saving it again would amend the ruling twice.
  const [written, setWritten] = useState<AmendDraft | null>(null);
  const draft = typed ?? written ?? EMPTY;
  const [preview, setPreview] = useState<Preview | null>(null);
  const request = useRef(0);
  const mounted = useRef(true);
  // An identical ruling in a replacement host is still a different owner.
  const context = useRef({ host: app.host.value, reads: app.reads.value, ruling: ruling.id });
  const contextRevision = useRef(0);
  if (context.current.host !== app.host.value || context.current.reads !== app.reads.value || context.current.ruling !== ruling.id) {
    context.current = { host: app.host.value, reads: app.reads.value, ruling: ruling.id };
    contextRevision.current++;
  }
  const inFlight = useRef<typeof context.current | null>(null);
  const [saving, setSaving] = useState<typeof context.current | null>(null);
  const isSaving = saving === context.current;
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; request.current++; inFlight.current = null; };
  }, []);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => {
    if (written !== null && draftOf(draftKey) === undefined) keepDraft(draftKey, written);
    setWritten(null);
    setStatus(OUTCOME.reloaded);
  });
  const toggle = useRef<HTMLButtonElement>(null);
  /** close shuts the form and gives focus back to its toggle, as the form it held is gone. */
  const close = () => {
    setOpen(false);
    toggle.current?.focus();
  };
  /** cancel shuts the form; one holding a change says where its write went, and forgets the change. */
  const cancel = () => {
    // Closing cancels UI completion, but cannot cancel a write already applied.
    request.current++;
    if (retained) {
      release();
      setWritten(null);
      keepDraft(draftKey, undefined);
      setStatus("The amendment is not saved yet: Save again, in the notice, writes it.");
    }
    if (inDrawer && onDone) onDone();
    else close();
  };
  /** discard forgets what is typed and shuts the form. */
  const discard = () => {
    keepDraft(draftKey, undefined);
    cancel();
  };
  const files = app.files.value;
  const reads = app.reads.value;
  const mode = saveMode(app.host.value);
  const op = amendOp(ruling.id, draft, localDate(new Date()), ruling);
  // A preview is of this op on the files of this read: once the project is
  // read afresh (a reload), a preview of the older files is not ready.
  const key = JSON.stringify([contextRevision.current, reads, op]);

  // The preview follows the form and the files: core.edit on the files as
  // they are, compared with them. A late answer for an older form is dropped.
  useEffect(() => {
    if (!open || !touched(draft)) {
      setPreview(null);
      return;
    }
    let live = true;
    const asked = op;
    const askedKey = key;
    getCore()
      .edit(files, [asked])
      .then(
        (res) => {
          if (!live) return;
          const changed = Object.keys(res.files).sort();
          setPreview({
            key: askedKey,
            op: asked,
            files: changed.map((path) => ({ path, diff: lineDiff(files[path] ?? "", res.files[path] ?? "") })),
            diagnostics: res.diagnostics,
          });
        },
        (err: unknown) => {
          if (live) setPreview({ key: askedKey, op: asked, error: refusal(err) });
        },
      );
    return () => {
      live = false;
    };
  }, [open, key, files]);

  const updateDraft = (update: (previous: AmendDraft) => AmendDraft) => {
    const next = update(draftOf<AmendDraft>(draftKey) ?? written ?? EMPTY);
    keepDraft(draftKey, touched(next) ? next : undefined);
  };
  const set = <K extends keyof AmendDraft>(k: K, v: AmendDraft[K]) => updateDraft((d) => ({ ...d, [k]: v }));
  const ready = preview !== null && !("error" in preview) && preview.key === key;
  // A newer amendment may follow one still being written, but the same one is written once.
  const isWritingRecord = isSaving || isWriting(draftKey, draft);
  const canSave = !isWritingRecord && (retained !== null || (ready && mode !== "none"));

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave || inFlight.current === context.current) return;
    const submitted = retained ? written : typed;
    // Whether the draft kept now is what this save took, not something typed since.
    const isUnchanged = () => {
      const kept = draftOf<AmendDraft>(draftKey);
      return kept === undefined || kept === submitted;
    };
    const askedRequest = ++request.current;
    const askedContext = context.current;
    inFlight.current = askedContext;
    const sameRecord = () => mounted.current && app.host.value === askedContext.host && context.current.host === askedContext.host
      && context.current.ruling === askedContext.ruling;
    const ownsRecord = () => sameRecord() && request.current === askedRequest;
    const ownsWrite = () => sameRecord() && inFlight.current === askedContext
      && context.current === askedContext && app.reads.value === askedContext.reads;
    const owns = () => ownsWrite() && request.current === askedRequest;
    setSaving(askedContext);
    const endWrite = beginWrite(draftKey, submitted);
    setStatus(null);
    try {
      let outcome: EditOutcome;
      if (retained) outcome = await app.retrySave();
      else if (preview && !("error" in preview)) outcome = await app.apply([preview.op]);
      else return;
      // Save itself can reload a changed file instead of writing it. Its
      // recovery belongs to this record even though that read changed context.
      if (outcome === "reloaded" && ownsRecord()) {
        release();
        inFlight.current = null;
        setSaving(null);
        setStatus(OUTCOME.reloaded);
        return;
      }
      // A cancelled form must still retain a failed write: applying its op
      // again would append another amendment to the already changed files.
      if (outcome === "failed" && ownsWrite()) {
        if (isUnchanged()) keepDraft(draftKey, undefined);
        setWritten(submitted ?? null);
        hold(null);
        setStatus(retainedStatus("Retry save writes the amendment again; it amends nothing twice."));
        return;
      }
      if (!owns()) {
        // The form may be gone, but its amendment is in the files: saved, or kept there for the notice's Save again
        // after a failed write. Keeping the draft would offer to amend twice.
        const isApplied = outcome === "saved" || outcome === "pending" || outcome === "failed";
        if (app.host.value === askedContext.host && isApplied && isUnchanged()) keepDraft(draftKey, undefined);
        return;
      }
      release();
      setWritten(null);
      setStatus(OUTCOME[outcome]);
      if (outcome === "saved" || outcome === "pending") {
        if (isUnchanged()) {
          keepDraft(draftKey, undefined);
          close();
        } else {
          const earlier = outcome === "saved" ? "Earlier amendment saved." : "Earlier amendment queued for download.";
          setStatus(`${earlier} Your newer draft is kept; review its Preview, then save it separately.`);
        }
      }
    } catch (err) {
      if (owns()) setStatus(`Not saved: ${message(err)} Review the Preview, then save again.`);
    } finally {
      endWrite();
      if (inFlight.current === askedContext) {
        inFlight.current = null;
        if (mounted.current) setSaving((current) => current === askedContext ? null : current);
      }
    }
  }

  const passes = [...model.passes].sort((a, b) => (a.date === b.date ? b.id.localeCompare(a.id) : b.date.localeCompare(a.date)));
  return (
    <section class="ruling__section amend" aria-labelledby={id("h")}>
      <h2 id={id("h")} class={open ? undefined : "visually-hidden"}>Amend</h2>
      <p class="amend__status" role="status">
        {status}
      </p>
      {inDrawer ? (
        open ? null : (
          <button type="button" class="button" onClick={onDone}>
            Close
          </button>
        )
      ) : (
        <button
          ref={toggle}
          type="button"
          class="button"
          aria-expanded={open}
          aria-controls={open ? id("form") : undefined}
          onClick={() => (open ? cancel() : setOpen(true))}
        >
          Amend this ruling
        </button>
      )}
      {open ? (
        <form id={id("form")} class="amend__form" aria-label={`Amend ${ruling.id}`} onSubmit={save} onKeyDown={(event) => {
          if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
            event.preventDefault();
            if (canSave) event.currentTarget.requestSubmit();
          }
        }}>
          <fieldset class="form-fields" disabled={retained !== null}>
            <div class="amend__field">
              <label for={id("summary")}>Summary</label>
              <input id={id("summary")} type="text" value={draft.summary} onInput={(e) => set("summary", e.currentTarget.value)} />
            </div>
            <div class="amend__row">
              <div class="amend__field">
                <label for={id("replaces")}>{inDrawer ? "What decision is being updated?" : "Replaces"}</label>
                <select id={id("replaces")} value={draft.replaces} onChange={(e) => set("replaces", e.currentTarget.value)}>
                  <option value="">Choose what this replaces…</option>
                  {replacesOptions(
                    ruling,
                    evidencePasses(model, ruling).map((p) => p.id),
                  ).map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
              <div class="amend__field">
                <label for={id("change")}>Kind of change</label>
                <select id={id("change")} value={draft.change} onChange={(e) => set("change", e.currentTarget.value)}>
                  <option value="">Not specified</option>
                  <option value="answer">{inDrawer ? "Reverse or change the rule" : "answer: the rule itself changed"}</option>
                  <option value="scope">{inDrawer ? "Expand or narrow scope" : "scope: where it applies changed"}</option>
                  <option value="none">{inDrawer ? "Clarify the wording" : "none: wording only"}</option>
                </select>
              </div>
            </div>
            <div class="amend__row">
              <div class="amend__field">
                <label for={id("by")}>Decided by</label>
                <input id={id("by")} type="text" placeholder="Name, optional" value={draft.by} onInput={(e) => set("by", e.currentTarget.value)} />
              </div>
              <div class="amend__field">
                <label for={id("pass")}>Pass</label>
                <select id={id("pass")} value={draft.pass} onChange={(e) => set("pass", e.currentTarget.value)}>
                  <option value="">No pass</option>
                  {passes.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.id}
                      {p.title ? `: ${p.title}` : ""}
                    </option>
                  ))}
                </select>
              </div>
            </div>
            <div class="amend__field">
              <label for={id("assertions")}>Assertions</label>
              <textarea
                id={id("assertions")}
                rows={3}
                aria-describedby={id("assertions-hint")}
                value={draft.assertions}
                onInput={(e) => set("assertions", e.currentTarget.value)}
              />
              <span id={id("assertions-hint")} class="amend__hint">
                One per line, as kind:platform:symbol, such as <code>ui-test:ios:TabBarTests.testOrder</code>, or add one below.
              </span>
              <AssertionPicker
                config={model.config}
                onAdd={(line) => set("assertions", draft.assertions.trim() === "" ? line : `${draft.assertions.replace(/\n+$/, "")}\n${line}`)}
              />
            </div>
            <RulingContentFields config={model.config} ruling={ruling} value={draft} onChange={(update) => updateDraft((previous) => ({ ...previous, ...update(previous) }))} />
            <FramePicker
              legend="Evidence"
              model={model}
              picked={draft.evidence}
              onChange={(evidence) => set("evidence", evidence)}
            />
          </fieldset>

          {retained ? null : <PreviewPane preview={ready || (preview && "error" in preview) ? preview : null} pendingPreview={touched(draft) && !ready} split={inDrawer} />}

          {mode === "none" ? (
            <p class="amend__hint">This folder is open view-only and cannot take changes here.</p>
          ) : null}
          <div class={`amend__actions${inDrawer ? " amend__actions--sticky" : ""}`}>
            {inDrawer && touched(draft) ? (
              <>
                <span role="status">Not saved yet</span>
                <button type="button" class="button" onClick={() => {
                  document.getElementById(id("form"))?.querySelector<HTMLElement>(".amend__preview")?.scrollIntoView({ block: "start" });
                }}>Preview Diff</button>
              </>
            ) : null}
            <button type="submit" class="button button--primary" disabled={!canSave}>
              {retained ? "Retry save" : mode === "queue" ? "Queue amendment for download" : "Save amendment"}
            </button>
            {touched(draft) && !retained ? (
              <button type="button" class="button" onClick={discard}>
                Discard
              </button>
            ) : null}
            <button type="button" class="button" title={touched(draft) && !retained ? "Close the form and keep what you typed" : undefined} onClick={cancel}>
              Close
            </button>
          </div>
        </form>
      ) : null}
    </section>
  );
}

/** The assertion kinds Gantry knows (internal/scaffold's assertKinds), offered first in the picker. */
export const ASSERTION_KINDS = ["ui-test", "unit-test", "gate-check", "geometry-fn"] as const;

/**
 * AssertionPicker builds one assertion line from a kind and a platform,
 * picked from the closed lists, and the test's symbol, so an assertion can
 * be added without knowing the kind:platform:symbol form.
 */
export function AssertionPicker({ config, onAdd }: { config: Model["config"]; onAdd: (line: string) => void }) {
  const ids = useId();
  // Core's tests hold a ruling too, though it is no surface with a cell of its own.
  const platforms = config.core ? [...config.platforms, "core"] : config.platforms;
  const [kind, setKind] = useState<string>(ASSERTION_KINDS[0]);
  const [platform, setPlatform] = useState(platforms[0] ?? "");
  const [symbol, setSymbol] = useState("");
  const trimmed = symbol.trim();
  const tests = app.lint.value?.tests;
  const isGate = kind === "gate-check";
  const checks = gateChecks(config);
  const typed = { kind, platform, ref: trimmed };
  const isUnknown = trimmed !== "" && isMissing(config, tests, typed);
  const add = () => {
    if (trimmed === "" || platform === "") return;
    onAdd(`${kind}:${platform}:${trimmed}`);
    setSymbol("");
  };
  return (
    <div class="amend__assertion-picker" role="group" aria-label="Add an assertion">
      <label class="visually-hidden" for={`${ids}-kind`}>Assertion kind</label>
      <select id={`${ids}-kind`} value={kind} onChange={(e) => {
        const next = e.currentTarget.value;
        // A gate's check is no name for a test, nor a test for a check.
        if ((next === "gate-check") !== isGate) setSymbol("");
        setKind(next);
      }}>
        {ASSERTION_KINDS.map((k) => <option key={k} value={k}>{k}</option>)}
      </select>
      <label class="visually-hidden" for={`${ids}-platform`}>Assertion platform</label>
      <select id={`${ids}-platform`} value={platform} onChange={(e) => setPlatform(e.currentTarget.value)}>
        {platforms.map((p) => <option key={p} value={p}>{p}</option>)}
      </select>
      {isGate && checks.length > 0 ? (
        <>
          <label class="visually-hidden" for={`${ids}-check`}>Gate check</label>
          <select id={`${ids}-check`} value={symbol} onChange={(e) => setSymbol(e.currentTarget.value)}>
            <option value="">Choose a check…</option>
            {checks.map((check) => <option key={check} value={check}>{check}</option>)}
          </select>
        </>
      ) : (
        <>
          {/* A base project declares no gates (the apps that extend it do), so its checks are typed. */}
          <label class="visually-hidden" for={`${ids}-symbol`}>{isGate ? "Gate check" : "Test symbol"}</label>
          <input id={`${ids}-symbol`} type="text" list={`${ids}-tests`} autocomplete="off" placeholder={isGate ? "Gate and check, such as chrome#grey" : "Test symbol, such as TabBarTests.testOrder"} value={symbol}
            aria-describedby={isUnknown ? `${ids}-unknown` : undefined}
            onInput={(e) => setSymbol(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key !== "Enter") return;
              e.preventDefault();
              add();
            }} />
          <datalist id={`${ids}-tests`}>
            {(isGate ? [] : suggestedTests(tests, platform, symbol)).map((name) => <option key={name} value={name} />)}
          </datalist>
        </>
      )}
      <button type="button" class="button button--small" disabled={trimmed === "" || platform === ""} onClick={add}>Add assertion</button>
      <p id={`${ids}-unknown`} class="amend__hint amend__unknown" role="status">{isUnknown ? missingWords(typed) : null}</p>
    </div>
  );
}

function PreviewPane({ preview, pendingPreview, split }: { preview: Preview | null; pendingPreview: boolean; split: boolean }) {
  const heading = useId();
  if (preview !== null && "error" in preview) {
    return (
      <p class="amend__error" role="alert">
        {preview.error}
      </p>
    );
  }
  return (
    <section class="amend__preview" aria-labelledby={heading}>
      <h3 id={heading}>Preview</h3>
      {preview === null ? (
        <p class="amend__hint">{pendingPreview ? "Working out the change…" : "Fill in the form to see what it writes."}</p>
      ) : (
        <>
          {preview.files.map((f) => (
            <div key={f.path} class="amend__file">
              <code class="amend__path">{f.path}</code>
              <div class="amend__diff" role="region" aria-label={`Changes to ${f.path}`} tabIndex={0}>
                {split ? (
                  <div class="amend__split">
                    <strong>Current</strong><strong>Draft</strong>
                    {hunks(f.diff).map((line, index) => (
                      <div class="amend__split-row" key={index}>
                        <code class={line?.op === "del" ? "amend__line--del" : undefined}>{line === null ? "…" : line.op !== "add" ? line.text : ""}</code>
                        <code class={line?.op === "add" ? "amend__line--add" : undefined}>{line === null ? "…" : line.op !== "del" ? line.text : ""}</code>
                      </div>
                    ))}
                  </div>
                ) : <pre>
                {hunks(f.diff).map((l, i) =>
                  l === null ? (
                    <span key={i} class="amend__fold">
                      {"…\n"}
                    </span>
                  ) : (
                    <span key={i} class={`amend__line amend__line--${l.op}`}>
                      {MARK[l.op]}
                      {l.text}
                      {"\n"}
                    </span>
                  ),
                )}
                </pre>}
              </div>
            </div>
          ))}
          {preview.diagnostics.length === 0 ? (
            <p class="amend__hint">Lint finds nothing in the changed files.</p>
          ) : (
            <ul class="amend__findings" aria-label="Lint findings in the changed files">
              {preview.diagnostics.map((d, i) => (
                <li key={i}>
                  <span class={`finding__severity finding__severity--${d.severity}`}>{d.severity}</span>{" "}
                  <code>{d.rule}</code> {d.message}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  );
}
