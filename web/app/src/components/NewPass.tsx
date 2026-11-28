// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Start a pass, in a modal dialog: a slug and a title, as `gantry new pass`
// takes them, dated from the browser's clock. Like NewDefect it shows what
// core.edit would write before anything is saved, and saves through
// app.apply. It borrows the defect dialog's look.

import { useEffect, useId, useRef, useState } from "preact/hooks";

import { localDate, saveMode } from "../model/amend.ts";
import { newPassOp } from "../model/pass.ts";
import { DOWNLOAD_HINT } from "../copy.ts";
import type { EditOutcome } from "../state.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";

interface Props {
  /** Called once the dialog has shut: what to tell the view, and the new pass's ID when it was written. */
  onDone: (status: string | null, filed: string | null) => void;
}

const STAYS: Partial<Record<EditOutcome, string>> = {
  reloaded: "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then start the pass again.",
  failed: "Not saved: the notice says why.",
};

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

export function NewPass({ onDone }: Props) {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<{ said: string | null; filed: string | null }>({ said: null, filed: null });
  const [slug, setSlug] = useState("");
  const [title, setTitle] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const mode = saveMode(app.host.value);
  const op = slug !== "" || title !== "" ? newPassOp(slug, title, localDate(new Date())) : null;
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  const canSave = ready && !saving && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const shut = (said: string | null, filed: string | null = null) => {
    result.current = { said, filed };
    dialog.current?.close();
  };

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave || !preview || "error" in preview) return;
    const made = preview.created[0] ?? "the pass";
    setSaving(true);
    setStatus(null);
    try {
      const outcome = await app.apply([preview.op]);
      if (outcome === "saved") shut(`Started pass ${made}.`, preview.created[0] ?? null);
      else if (outcome === "pending") shut(`Queued pass ${made} for download: ${DOWNLOAD_HINT}`);
      else if (outcome === "discarded") shut("Another project was opened, so the pass was dropped.");
      else setStatus(STAYS[outcome] ?? null);
    } catch (err) {
      setStatus(`Not saved: ${message(err)}`);
    } finally {
      setSaving(false);
    }
  }

  return (
    <dialog ref={dialog} class="defect-dialog" aria-labelledby={`${ids}-h`} onClose={() => onDone(result.current.said, result.current.filed)}>
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>New pass</h2>
        </div>
        <p class="defect-form__status" role="status">
          {status}
        </p>
        <div class="defect-form__field">
          <label for={`${ids}-slug`}>Slug</label>
          <input
            id={`${ids}-slug`}
            type="text"
            autofocus
            autocomplete="off"
            aria-describedby={`${ids}-slug-hint`}
            value={slug}
            onInput={(e) => setSlug(e.currentTarget.value)}
          />
          <span id={`${ids}-slug-hint`} class="defect-form__hint">
            Lower-case words joined by hyphens; it names the pass's folder.
          </span>
        </div>
        <div class="defect-form__field">
          <label for={`${ids}-title`}>Title</label>
          <input id={`${ids}-title`} type="text" value={title} onInput={(e) => setTitle(e.currentTarget.value)} />
        </div>

        <EditPreview preview={preview} asked={op !== null} what="pass" />

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {mode === "queue" ? "Queue pass for download" : "Start pass"}
          </button>
          <button type="button" class="button" onClick={() => shut(null)}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
