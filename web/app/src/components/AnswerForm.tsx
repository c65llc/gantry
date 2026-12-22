// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Answer a proposed ruling: the answer, the rule on each platform and who
// owns it. "Save draft" writes what there is and leaves the ruling proposed;
// "Mark as ruled" settles it, and until it can the form lists what is
// missing. An answer that is ruled changes by amendment instead
// (AmendForm). What is typed is kept as the ruling's draft (drafts.ts), and
// a save that fails is held for Retry save as the other forms hold theirs.

import { useEffect, useId, useState } from "preact/hooks";
import type { Model, Ruling } from "@c65llc/gantry-core";

import { DOWNLOAD_HINT } from "../copy.ts";
import { draftOf, keepDraft, rulingDraftKey } from "../drafts.ts";
import { beginWrite, failedWrite, isWriting, keepFailedWrite } from "../in-flight.ts";
import { localDate, saveMode } from "../model/amend.ts";
import { answerFields, answerOp, changesAnswer, fieldText, missingAnswer, unheldPlatforms, unsavedAnswer } from "../model/answer.ts";
import type { AnswerDraft } from "../model/answer.ts";
import { isMissing, parseAssertion } from "../model/assertions.ts";
import { listed } from "../copy.ts";
import { FIELD_MEANINGS, meaningOf, OWNER_MEANINGS } from "../model/labels.ts";
import { refusal } from "../model/refusal.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { AssertionPicker } from "./AmendForm.tsx";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { retainedStatus, useRetained } from "./retained.ts";
import { RulingContentFields } from "./RulingContentFields.tsx";

const RELOADED = "The ruling changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.";
const EMPTY: AnswerDraft = {};

interface Props {
  model: Model;
  ruling: Ruling;
  /** Called when the form is done with, in the ledger's sheet: it was closed, or the ruling is ruled. */
  onDone?: () => void;
}

export function AnswerForm({ model, ruling, onDone }: Props) {
  const ids = useId();
  const id = (name: string) => `${ids}-${name}`;
  const key = rulingDraftKey("answer", ruling.id);
  const typed = draftOf<AnswerDraft>(key);
  // What a failed save holds: shown until its write lands (retained.ts), also by a form drawn again meanwhile,
  // as saving the draft afresh would add its assertions twice.
  const written = failedWrite<AnswerDraft>(key);
  const draft = typed ?? written?.draft ?? EMPTY;
  const [saving, setSaving] = useState(false);
  const [isSettling, setSettling] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => {
    // Anything typed since the save is newer, and stays.
    if (written !== null && draftOf(key) === undefined) keepDraft(key, written.draft);
    keepFailedWrite(key, null);
    setStatus(RELOADED);
  }, written && { id: null, reads: written.reads });
  const mode = saveMode(app.host.value);
  const missing = missingAnswer(model.config, ruling, draft);
  const isChanged = changesAnswer(ruling, draft);
  const settles = missing.length === 0;
  const op = isChanged || settles ? answerOp(ruling, draft, localDate(new Date()), settles) : null;
  const preview = usePreview(retained ? null : op, app.files.value, app.reads.value);
  const isRefused = preview !== null && "error" in preview;
  const isWritingRecord = saving || isWriting(key);
  const canWrite = !isWritingRecord && !retained && mode !== "none" && !isRefused;

  const change = (update: (current: AnswerDraft) => AnswerDraft) => {
    setStatus(null);
    keepDraft(key, update(draftOf<AnswerDraft>(key) ?? EMPTY));
  };

  /** settle acts on a save's outcome; submitted is the draft it wrote, and isRuling whether it marked the ruling as ruled. */
  function settle(outcome: EditOutcome, submitted: AnswerDraft, isRuling: boolean) {
    const current = draftOf<AnswerDraft>(key);
    const isUnchanged = current === undefined || current === submitted;
    if (outcome === "saved" || outcome === "pending") {
      release();
      keepFailedWrite(key, null);
      keepDraft(key, isUnchanged ? undefined : unsavedAnswer(current, submitted));
      const what = isRuling ? `${ruling.noun || ruling.id} is ruled.` : "Draft saved. The ruling is still proposed.";
      const said = outcome === "pending" ? `${isRuling ? "The ruling" : "The draft"} is queued for download: ${DOWNLOAD_HINT}` : what;
      if (isRuling) {
        // The form goes with the proposal, so the notice says it.
        app.notices.value = said;
        onDone?.();
      } else setStatus(said);
    } else if (outcome === "failed") {
      if (isUnchanged) keepDraft(key, undefined);
      keepFailedWrite(key, { draft: submitted, settles: isRuling, reads: app.reads.value });
      hold(null);
      setStatus(retainedStatus("Retry save writes the answer again; it changes nothing twice."));
    } else if (outcome === "reloaded") {
      release();
      setStatus(RELOADED);
    }
  }

  // Save again, in the notice, may have written it while the form was away.
  useEffect(() => {
    if (written && written.reads === app.reads.value && app.dirty.value.size === 0) settle("saved", written.draft, written.settles);
  }, []);

  async function run(isRuling: boolean) {
    if (retained ? saving : !canWrite || (isRuling ? !settles : !isChanged)) return;
    setSaving(true);
    setSettling(isRuling);
    setStatus(null);
    // Retry writes the answer that failed, not what was typed after it.
    const submitted = retained ? (written?.draft ?? draft) : draft;
    const settling = retained ? written?.settles === true : isRuling;
    const endWrite = beginWrite(key, submitted);
    try {
      const outcome = retained
        ? await app.retrySave()
        : await app.apply([answerOp(ruling, submitted, localDate(new Date()), isRuling)]);
      settle(outcome, submitted, settling);
    } catch (err) {
      setStatus(`Not saved: ${refusal(err)}`);
    } finally {
      endWrite();
      setSaving(false);
      setSettling(false);
    }
  }

  const { owners } = model.config;
  const fields = answerFields(model.config, ruling);
  const added = draft.assertions ?? [];
  const tests = app.lint.value?.tests;
  const isMissingLine = (line: string) => {
    const assertion = parseAssertion(line);
    return assertion !== null && isMissing(model.config, tests, assertion);
  };
  const unheld = unheldPlatforms(model.config, tests, ruling, draft);
  const owner = draft.owner ?? ruling.owner;
  const meaning = meaningOf(OWNER_MEANINGS, owner);
  const queue = mode === "queue" ? " for download" : "";
  return (
    <section class="ruling__section answer" aria-labelledby={id("h")}>
      <h2 id={id("h")}>Write the answer</h2>
      <p class="amend__hint">
        This ruling is proposed: it asks a question and holds nobody to an answer yet. Write the answer, then mark it as ruled.
      </p>
      <form class="amend__form" aria-label={`Answer ${ruling.id}`} onSubmit={(e) => {
        e.preventDefault();
        void run(retained !== null || settles);
      }} onKeyDown={(event) => {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
          event.preventDefault();
          void run(false);
        }
      }}>
        {/* Marking as ruled replaces this form, so nothing is typed into it meanwhile. */}
        <fieldset class="form-fields" disabled={retained !== null || isSettling}>
          <RulingContentFields
            config={model.config}
            ruling={ruling}
            value={draft}
            legend="Answer"
            onChange={(update) => change((current) => ({ ...current, ...update(current) }))}
          />
          {fields.length > 0 ? (
            <fieldset class="amend__evidence">
              <legend>What the project asks of every ruling</legend>
              <p id={id("fields-hint")} class="amend__hint">Text, a number, or a list such as [rest, pressed].</p>
              {fields.map((name) => (
                <div class="amend__field" key={name}>
                  <label for={id(`field-${name}`)}>{[name, meaningOf(FIELD_MEANINGS, name)].filter(Boolean).join(": ")}</label>
                  <input id={id(`field-${name}`)} type="text" aria-describedby={id("fields-hint")} value={draft.fields?.[name] ?? fieldText(ruling, name)} onInput={(e) => {
                    const value = e.currentTarget.value;
                    change((current) => ({ ...current, fields: { ...current.fields, [name]: value } }));
                  }} />
                </div>
              ))}
            </fieldset>
          ) : null}
          <fieldset class="amend__evidence">
            <legend>What holds it</legend>
            <p class="amend__hint">An assertion names the test, gate check or function that fails when the product stops following the ruling.</p>
            {ruling.assertions.length + added.length > 0 ? (
              <ul class="answer__assertions">
                {ruling.assertions.map((a, i) => (
                  <li key={`kept-${i}`}><code>{`${a.kind}:${a.platform}:${a.ref}`}</code>{isMissing(model.config, tests, a) ? <> <span class="assertion-missing">Test not found</span></> : null}</li>
                ))}
                {added.map((line) => (
                  <li key={line}>
                    <code>{line}</code>{" "}
                    {isMissingLine(line) ? <><span class="assertion-missing">Test not found</span>{" "}</> : null}
                    <button type="button" class="button button--small" aria-label={`Remove ${line}`} onClick={() => change((current) => ({ ...current, assertions: (current.assertions ?? []).filter((a) => a !== line) }))}>Remove</button>
                  </li>
                ))}
              </ul>
            ) : null}
            <AssertionPicker config={model.config} onAdd={(line) => change((current) => ({ ...current, assertions: [...new Set([...(current.assertions ?? []), line])] }))} />
          </fieldset>
          <div class="amend__row">
            <div class="amend__field">
              <label for={id("owner")}>Who decides if the answer changes?</label>
              <select id={id("owner")} value={owner} aria-describedby={id("owner-hint")} onChange={(e) => {
                const value = e.currentTarget.value;
                change((current) => ({ ...current, owner: value }));
              }}>
                {/* An owner is changed, never cleared: an answer keeps the one it has. */}
                {ruling.owner === "" ? <option value="">Choose an owner</option> : null}
                {[...new Set([...owners, ...(ruling.owner ? [ruling.owner] : [])])].map((o) => (
                  <option key={o} value={o}>{o}</option>
                ))}
              </select>
              <span id={id("owner-hint")} class="amend__hint">{meaning ? `${meaning}.` : "Written as the ruling's owner."}</span>
            </div>
            <div class="amend__field">
              <label for={id("by")}>Decided by</label>
              <input id={id("by")} type="text" placeholder="Name, optional" value={draft.by ?? ""} onInput={(e) => {
                const value = e.currentTarget.value;
                change((current) => ({ ...current, by: value }));
              }} />
            </div>
          </div>
        </fieldset>
        {missing.length > 0 && !retained ? (
          <div class="answer__missing" role="status">
            <p>Before this can be marked as ruled it needs:</p>
            <ul>{missing.map((m) => <li key={m}>{m}</li>)}</ul>
          </div>
        ) : unheld.length > 0 && !retained ? (
          <p class="answer__missing" role="status">
            It can be marked as ruled, but no test that exists holds it on {listed(unheld)}, so the ledger will not count {unheld.length === 1 ? "that platform" : "those platforms"} as covered.
          </p>
        ) : null}
        {retained || op === null ? null : (
          <details class="answer__preview" open={isRefused}>
            <summary>{isRefused ? "Gantry cannot save this yet" : "Preview the file change"}</summary>
            <EditPreview preview={preview} asked />
          </details>
        )}
        {mode === "none" ? <p class="amend__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <p class="amend__status" role="status">{status}</p>
        <div class="amend__actions">
          {retained ? (
            <button type="submit" class="button button--primary" disabled={saving}>Retry save</button>
          ) : (
            <>
              <button type="submit" class="button button--primary" disabled={!canWrite || !settles}>Mark as ruled{queue}</button>
              <button type="button" class="button" disabled={!canWrite || !isChanged} onClick={() => void run(false)}>Save draft{queue}</button>
              {typed !== undefined ? <button type="button" class="button" onClick={() => keepDraft(key, undefined)}>Discard changes</button> : null}
            </>
          )}
          {onDone ? <button type="button" class="button" onClick={onDone}>Close</button> : null}
        </div>
      </form>
    </section>
  );
}
