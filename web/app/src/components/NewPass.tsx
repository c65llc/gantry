// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Start a pass, in a modal dialog: a title and the slug it gives, as `gantry new pass`
// takes them, dated from the browser's clock. Like NewDefect it shows what
// core.edit would write before anything is saved, and saves through
// app.edit, and a failed save holds the pass for Retry save as NewDefect
// holds a defect (retained.ts). It borrows the defect dialog's look.

import { useEffect, useId, useRef, useState } from "preact/hooks";

import { localDate, saveMode } from "../model/amend.ts";
import { newPassOp } from "../model/pass.ts";
import { slugFromNoun } from "../model/slug.ts";
import { DOWNLOAD_HINT } from "../copy.ts";
import { draftOf, forgetDraft, keepDraft, NEW_PASS_DRAFT } from "../drafts.ts";
import { beginWrite, isWriting } from "../in-flight.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

interface Props {
  /** Called once the dialog has shut: what to tell the view, and the new pass's ID when it was written. */
  onDone: (status: string | null, filed: string | null) => void;
}

/** What the dialog holds; the slug follows the title until someone types their own. */
interface Draft {
  slug: string;
  title: string;
  isSlugEdited: boolean;
}

const EMPTY: Draft = { slug: "", title: "", isSlugEdited: false };

const STAYS: Partial<Record<EditOutcome, string>> = {
  reloaded: "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then start the pass again.",
};

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

export function NewPass({ onDone }: Props) {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<{ said: string | null; filed: string | null }>({ said: null, filed: null });
  // What was typed before the dialog was shut with Escape is still here; Cancel drops it.
  const draft = draftOf<Draft>(NEW_PASS_DRAFT) ?? EMPTY;
  const { slug, title } = draft;
  const set = (change: Partial<Draft>) => {
    const next = { ...draft, ...change };
    keepDraft(NEW_PASS_DRAFT, next.slug === "" && next.title === "" ? undefined : next);
  };
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => setStatus(STAYS.reloaded ?? null));
  const mode = saveMode(app.host.value);
  const op = slug !== "" || title !== "" ? newPassOp(slug, title, localDate(new Date())) : null;
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  // A save may outlive the dialog it began in: one opened again meanwhile must not start the same pass twice.
  const isBeingWritten = isWriting(NEW_PASS_DRAFT);
  const canSave = retained ? !saving : ready && !saving && !isBeingWritten && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const shut = (said: string | null, filed: string | null = null) => {
    forgetDraft(NEW_PASS_DRAFT, draft);
    result.current = { said, filed };
    dialog.current?.close();
  };
  // Shut while it holds a change (Cancel, Escape), the dialog says where its write went.
  const held = () => (retained ? `${retained.id ? `Pass ${retained.id}` : "The pass"} is not saved yet: Save again, in the notice, writes it.` : null);

  /** settle acts on a save's outcome, for the pass id it started. */
  function settle(outcome: EditOutcome, id: string | null) {
    const made = id ?? "the pass";
    if (outcome === "saved") shut(`Started pass ${made}.`, id);
    else if (outcome === "pending") shut(`Queued pass ${made} for download: ${DOWNLOAD_HINT}`);
    else if (outcome === "discarded") shut("Another project was opened, so the pass was dropped.");
    else if (outcome === "failed") {
      // Closed meanwhile: the write is kept, and Save again in the notice makes it. The draft would start it a second time.
      if (!dialog.current) {
        forgetDraft(NEW_PASS_DRAFT, draft);
        return;
      }
      hold(id);
      setStatus(retainedStatus(`Retry save writes pass ${made} again; it starts nothing new.`));
    } else {
      release();
      setStatus(STAYS[outcome] ?? null);
    }
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    const endWrite = beginWrite(NEW_PASS_DRAFT, draft);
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
      endWrite();
      setSaving(false);
    }
  }

  return (
    <dialog
      ref={dialog}
      class="defect-dialog"
      aria-labelledby={`${ids}-h`}
      onCancel={() => {
        const kept = slug === "" && title === "" ? null : "What you typed is kept: open the form again to go on.";
        if (retained) keepDraft(NEW_PASS_DRAFT, undefined);
        const running = saving ? "The pass is still being saved." : null;
        result.current = { said: held() ?? running ?? kept, filed: null };
      }}
      onClose={() => onDone(result.current.said, result.current.filed)}
    >
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>New pass</h2>
        </div>
        <p class="defect-form__status" role="status">
          {isBeingWritten && !saving ? "This pass is still being saved." : status}
        </p>
        <fieldset class="form-fields" disabled={retained !== null || isBeingWritten}>
          <div class="defect-form__field">
            <label for={`${ids}-title`}>Title</label>
            <input id={`${ids}-title`} type="text" autofocus autocomplete="off" value={title} onInput={(e) => {
              const typed = e.currentTarget.value;
              set(draft.isSlugEdited ? { title: typed } : { title: typed, slug: slugFromNoun(typed) });
            }} />
          </div>
          <div class="defect-form__field">
            <label for={`${ids}-slug`}>Slug</label>
            <input
              id={`${ids}-slug`}
              type="text"
              autocomplete="off"
              aria-describedby={`${ids}-slug-hint`}
              value={slug}
              onInput={(e) => {
                // Emptying the slug hands it back to the title.
                set({ slug: e.currentTarget.value, isSlugEdited: e.currentTarget.value !== "" });
              }}
            />
            <span id={`${ids}-slug-hint`} class="defect-form__hint">
              Names the pass's folder. It follows the title; change it here if you want another.
            </span>
          </div>
        </fieldset>

        {retained ? null : <EditPreview preview={preview} asked={op !== null} />}

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {retained ? "Retry save" : mode === "queue" ? "Queue pass for download" : "Start pass"}
          </button>
          <button type="button" class="button" onClick={() => shut(held())}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
