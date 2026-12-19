// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Propose a ruling, in a modal dialog: an ID and a noun, as `gantry new
// ruling` takes them. Like NewPass it shows what core.edit would write
// before anything is saved, and saves through app.edit, and a failed save
// holds the ruling for Retry save (retained.ts). It borrows the defect
// dialog's look.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import { slugFromNoun } from "../model/slug.ts";

import { saveMode } from "../model/amend.ts";
import { newRulingOp } from "../model/pass.ts";
import { DOWNLOAD_HINT } from "../copy.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

interface Props {
  /** Called once the dialog has shut: what to tell the view, and the new ruling's ID when it was written. */
  onDone: (status: string | null, filed: string | null) => void;
}

const STAYS: Partial<Record<EditOutcome, string>> = {
  reloaded: "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then propose the ruling again.",
};

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

export function NewRuling({ onDone }: Props) {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<{ said: string | null; filed: string | null }>({ said: null, filed: null });
  const [id, setId] = useState("");
  const [noun, setNoun] = useState("");
  // The ID follows the noun until someone types their own.
  const [isIdEdited, setIdEdited] = useState(false);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => setStatus(STAYS.reloaded ?? null));
  const mode = saveMode(app.host.value);
  const op = id !== "" || noun !== "" ? newRulingOp(id, noun) : null;
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  const canSave = retained ? !saving : ready && !saving && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const shut = (said: string | null, filed: string | null = null) => {
    result.current = { said, filed };
    dialog.current?.close();
  };
  // Shut while it holds a change (Cancel, Escape), the dialog says where its write went.
  const held = () => (retained ? `${retained.id ? `Ruling ${retained.id}` : "The ruling"} is not saved yet: Save again, in the notice, writes it.` : null);

  /** settle acts on a save's outcome, for the ruling id it proposed. */
  function settle(outcome: EditOutcome, made: string | null) {
    const name = made ?? "the ruling";
    if (outcome === "saved") shut(`Proposed ruling ${name}.`, made);
    else if (outcome === "pending") shut(`Queued ruling ${name} for download: ${DOWNLOAD_HINT}`);
    else if (outcome === "discarded") shut("Another project was opened, so the ruling was dropped.");
    else if (outcome === "failed") {
      hold(made);
      setStatus(retainedStatus(`Retry save writes ruling ${name} again; it proposes nothing new.`));
    } else {
      release();
      setStatus(STAYS[outcome] ?? null);
    }
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    setSaving(true);
    setStatus(null);
    try {
      if (retained) settle(await app.retrySave(), retained.id);
      else if (preview && !("error" in preview)) {
        const { outcome, created } = await app.edit([preview.op]);
        settle(outcome, created[0] ?? null);
      }
    } catch (err) {
      setStatus(`Not saved: ${message(err)}`);
    } finally {
      setSaving(false);
    }
  }

  return (
    <dialog
      ref={dialog}
      class="defect-dialog"
      aria-labelledby={`${ids}-h`}
      onCancel={() => {
        result.current = { said: held(), filed: null };
      }}
      onClose={() => onDone(result.current.said, result.current.filed)}
    >
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>New ruling</h2>
        </div>
        <p class="defect-form__status" role="status">
          {status}
        </p>
        <fieldset class="form-fields" disabled={retained !== null}>
          <div class="defect-form__field">
            <label for={`${ids}-noun`}>Noun</label>
            <input
              id={`${ids}-noun`}
              type="text"
              autofocus
              aria-describedby={`${ids}-noun-hint`}
              value={noun}
              onInput={(e) => {
                const typed = e.currentTarget.value;
                setNoun(typed);
                if (!isIdEdited) setId(slugFromNoun(typed));
              }}
            />
            <span id={`${ids}-noun-hint`} class="defect-form__hint">
              What the ruling is about, as people say it, such as Primary button.
            </span>
          </div>
          <div class="defect-form__field">
            <label for={`${ids}-id`}>ID</label>
            <input
              id={`${ids}-id`}
              type="text"
              autocomplete="off"
              aria-describedby={`${ids}-id-hint`}
              value={id}
              onInput={(e) => {
                setId(e.currentTarget.value);
                setIdEdited(e.currentTarget.value !== "");
              }}
            />
            <span id={`${ids}-id-hint`} class="defect-form__hint">
              Lower-case words joined by hyphens, such as primary-button; it names the ruling's file. Filled in from the noun until you change it.
            </span>
          </div>
        </fieldset>

        {retained ? null : <EditPreview preview={preview} asked={op !== null} what="ruling" />}

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {retained ? "Retry save" : mode === "queue" ? "Queue ruling for download" : "Propose ruling"}
          </button>
          <button type="button" class="button" onClick={() => shut(held())}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
