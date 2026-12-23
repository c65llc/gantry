// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Fill in a pass, or land it, in a modal dialog: its title, date and
// status, what it looked at, what it found and its account. Like NewDefect
// it shows what core.edit would write before anything is saved, keeps what
// is typed when Escape shuts it (drafts.ts), and holds a failed save for
// Retry save (retained.ts). It borrows the defect dialog's look.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Model, Pass } from "@c65llc/gantry-core";

import { DOWNLOAD_HINT } from "../copy.ts";
import { draftOf, forgetDraft, keepDraft, passDraftKey } from "../drafts.ts";
import { beginWrite, isWriting } from "../in-flight.ts";
import { saveMode } from "../model/amend.ts";
import { changesPass, draftOfPass, editPassOp } from "../model/pass.ts";
import type { PassDraft } from "../model/pass.ts";
import { platformLabel } from "../platform-label.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { Checks } from "./NewDefect.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

interface Props {
  model: Model;
  pass: Pass;
  /** Called once the dialog has shut, with what to tell the view, if anything. */
  onDone: (status: string | null) => void;
}

const RELOADED = "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.";

/** options is known, then what is picked that is not in it: a record the project no longer has can still be taken off. */
function options(known: readonly string[], picked: readonly string[]): string[] {
  return [...new Set([...known, ...picked])];
}

export function EditPass({ model, pass, onDone }: Props) {
  const ids = useId();
  const id = (name: string) => `${ids}-${name}`;
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<string | null>(null);
  const key = passDraftKey(pass.id);
  const draft = draftOf<PassDraft>(key) ?? draftOfPass(pass);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => setStatus(RELOADED));
  const mode = saveMode(app.host.value);
  const op = changesPass(pass, draft) ? editPassOp(pass, draft) : null;
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  // A save may outlive the dialog it began in: until it ends, the pass cannot be changed under it.
  const isBeingWritten = isWriting(key);
  const canSave = retained ? !saving : ready && !saving && !isBeingWritten && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const set = <K extends keyof PassDraft>(k: K, v: PassDraft[K]) => {
    const next = { ...draft, [k]: v };
    keepDraft(key, changesPass(pass, next) ? next : undefined);
  };
  const shut = (said: string | null) => {
    forgetDraft(key, draft);
    result.current = said;
    dialog.current?.close();
  };
  // Shut while it holds a change (Cancel, Escape), the dialog says where its write went.
  const held = () => (retained ? `Pass ${pass.id} is not saved yet: Save again, in the notice, writes it.` : null);

  function settle(outcome: EditOutcome) {
    if (outcome === "saved") shut(`Saved pass ${pass.id}.`);
    else if (outcome === "pending") shut(`Queued pass ${pass.id} for download: ${DOWNLOAD_HINT}`);
    else if (outcome === "discarded") shut("Another project was opened, so the change was dropped.");
    else if (outcome === "failed") {
      // Closed meanwhile: the write is kept, and Save again in the notice makes it.
      if (!dialog.current) {
        forgetDraft(key, draft);
        return;
      }
      hold(pass.id);
      setStatus(retainedStatus(`Retry save writes pass ${pass.id} again; it changes nothing twice.`));
    } else {
      release();
      setStatus(outcome === "reloaded" ? RELOADED : null);
    }
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    const endWrite = beginWrite(key, draft);
    setSaving(true);
    setStatus(null);
    try {
      if (retained) settle(await app.retrySave());
      else if (preview && !("error" in preview)) settle((await app.edit([preview.op])).outcome);
    } catch (err) {
      setStatus(`Not saved: ${err instanceof Error && err.message ? err.message : String(err)}`);
    } finally {
      endWrite();
      setSaving(false);
    }
  }

  const { config } = model;
  const named = (list: readonly string[], name = (value: string) => value) => list.map((value) => ({ value, label: name(value) }));
  return (
    <dialog
      ref={dialog}
      class="defect-dialog"
      aria-labelledby={id("h")}
      onCancel={() => {
        const kept = draftOf(key) !== undefined ? "What you typed is kept: edit the pass again to go on." : null;
        if (retained) keepDraft(key, undefined);
        const running = saving ? `Pass ${pass.id} is still being saved.` : null;
        result.current = held() ?? running ?? kept;
      }}
      onClose={() => onDone(result.current)}
    >
      <form class="defect-form defect-form--filing" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={id("h")}>Edit pass {pass.id}</h2>
        </div>
        <p class="defect-form__status" role="status">
          {isBeingWritten && !saving ? "This pass is still being saved." : status}
        </p>
        <fieldset class="form-fields" disabled={retained !== null || isBeingWritten}>
          <div class="defect-form__field">
            <label for={id("title")}>Title</label>
            <input id={id("title")} type="text" autofocus autocomplete="off" value={draft.title} onInput={(e) => set("title", e.currentTarget.value)} />
          </div>
          <div class="defect-form__row">
            <div class="defect-form__field">
              <label for={id("date")}>Date</label>
              <input id={id("date")} type="date" required value={draft.date} onInput={(e) => set("date", e.currentTarget.value)} />
            </div>
            <div class="defect-form__field">
              <label for={id("status")}>Status</label>
              <select id={id("status")} value={draft.status} onChange={(e) => set("status", e.currentTarget.value)}>
                <option value="open">open: still being worked on</option>
                <option value="landed">landed: its work is done</option>
              </select>
            </div>
          </div>
          <div class="defect-form__field">
            <label for={id("body")}>Account</label>
            <textarea id={id("body")} rows={5} aria-describedby={id("body-hint")} value={draft.body} onInput={(e) => set("body", e.currentTarget.value)} />
            <span id={id("body-hint")} class="defect-form__hint">What you looked at and what it showed. Markdown.</span>
          </div>
          <div class="defect-form__row">
            <Checks legend="Platforms" empty="gantry.yaml names no platforms." picked={draft.platforms} onChange={(v) => set("platforms", v)} options={named(options(config.platforms, pass.platforms), platformLabel)} />
            <Checks legend="Appearances" empty="gantry.yaml names no appearances." picked={draft.appearances} onChange={(v) => set("appearances", v)} options={named(options(config.appearances, pass.appearances))} />
            {options(config.apps, pass.apps).length > 0 ? <Checks legend="Apps" empty="gantry.yaml names no apps." picked={draft.apps} onChange={(v) => set("apps", v)} options={named(options(config.apps, pass.apps))} /> : null}
          </div>
          <Checks
            legend="Rulings it touched"
            empty="This project has no rulings."
            picked={draft.rulings}
            onChange={(v) => set("rulings", v)}
            options={options(model.rulings.map((r) => r.id), pass.rulings).map((value) => ({
              value,
              label: <><code>{value}</code> {model.rulings.find((r) => r.id === value)?.noun ?? "(not in this project)"}</>,
            }))}
          />
          <Checks
            legend="Defects it found"
            empty="This project has no defects."
            picked={draft.defects}
            onChange={(v) => set("defects", v)}
            options={options(model.defects.map((d) => d.id), pass.defects).map((value) => ({
              value,
              label: <><code>{value}</code> {model.defects.find((d) => d.id === value)?.title ?? "(not in this project)"}</>,
            }))}
          />
        </fieldset>

        {retained ? null : <EditPreview preview={preview} asked={op !== null} />}

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {retained ? "Retry save" : mode === "queue" ? "Queue pass for download" : "Save changes"}
          </button>
          <button type="button" class="button" onClick={() => shut(held())}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
