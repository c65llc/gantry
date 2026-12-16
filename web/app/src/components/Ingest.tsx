// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Record captures, in a modal dialog: the files the desktop app brought in
// (dropped onto its window, or settled in the project's watch folder),
// each with its size, and what was refused of them; then the platform,
// appearance and pass, as selects from gantry.yaml and the passes, and the
// device, app and note `gantry evidence add` takes. Save records them
// through core.capture, stamped with the commit HEAD names, and writes the
// manifest and blobs; the new frames' IDs and core's warnings are shown.
// Cancel drops the files. Files that arrive while it is open join the
// list. Loaded only in the desktop app (App.tsx imports it when a capture
// comes in), and borrows the defect dialog's look.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { CaptureResult } from "@c65llc/gantry-core";

import type { IncomingFile } from "../host/tauri-messages.ts";
import {
  byteSize,
  captureInputs,
  captureOptions,
  defaultForm,
  formatSize,
  ingestChoices,
  problem,
  recordedText,
  refusalText,
} from "../model/ingest.ts";
import type { IngestForm } from "../model/ingest.ts";
import { navigate, route } from "../router.ts";
import { app, intake } from "../store.ts";
import "./ingest.css";

interface Props {
  /** Called once the dialog has shut; the files it held are dropped by then. */
  onClose: () => void;
}

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

export function Ingest({ onClose }: Props) {
  const ids = useId();
  const id = (s: string) => `${ids}-${s}`;
  const dialog = useRef<HTMLDialogElement>(null);
  const choices = ingestChoices(app.model.value);
  const [form, setForm] = useState<IngestForm>(() => {
    const active = route.value;
    return defaultForm(active.name === "pass" && choices.passes.some((pass) => pass.id === active.id) ? active.id : "");
  });
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const [recorded, setRecorded] = useState<CaptureResult | null>(null);
  const held = intake.value ?? { files: [], refused: [] };
  const blocked = problem(held, form);
  const canSave = blocked === null && !saving;

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const set = (k: keyof IngestForm, v: string) => setForm({ ...form, [k]: v });

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    const files: IncomingFile[] = held.files;
    setSaving(true);
    setStatus(null);
    try {
      const { outcome, result } = await app.capture(captureInputs(files), captureOptions(form));
      if (outcome === "saved" && result) {
        setRecorded(result);
        // What was recorded leaves the list; anything that came in meanwhile stays.
        const left = (intake.value?.files ?? []).filter((f) => !files.includes(f));
        intake.value = left.length > 0 ? { files: left, refused: [] } : null;
      } else if (outcome === "reloaded") {
        setStatus("The evidence manifest changed on disk, so Gantry reloaded the project and recorded nothing. Save again records the files.");
      } else {
        setStatus("Another project was opened, so nothing was recorded.");
      }
    } catch (err) {
      setStatus(`Not recorded: ${message(err)}`);
    } finally {
      setSaving(false);
    }
  }

  // Cancel, Done or Escape drops the files shown, there and then: one that
  // comes in as the dialog shuts is kept, for the next prompt.
  const drop = () => {
    intake.value = null;
  };
  const shut = () => {
    drop();
    dialog.current?.close();
  };
  const waiting = held.files.length + held.refused.length > 0;

  return (
    <dialog
      ref={dialog}
      class="defect-dialog ingest"
      aria-labelledby={id("h")}
      onCancel={drop}
      onClose={onClose}
    >
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={id("h")}>Record captures</h2>
        </div>
        <p class="defect-form__status" role="status">
          {status}
        </p>

        {recorded ? (
          <section class="ingest__recorded" aria-labelledby={id("done")}>
            <h3 id={id("done")} class="ingest__heading">
              {recordedText(recorded)}
            </h3>
            {recorded.frames.length > 0 ? (
              <ul class="ingest__list" aria-label="New frames">
                {recorded.frames.map((f) => (
                  <li key={f.id}>
                    <code>{f.id}</code>
                  </li>
                ))}
              </ul>
            ) : null}
            {recorded.frames.length > 0 ? (
              <div class="defect-form__actions">
                {form.pass ? <button type="button" class="button" onClick={() => {
                  shut();
                  navigate({ name: "pass", id: form.pass });
                }}>Open in Pass</button> : null}
                <button type="button" class="button button--primary" onClick={() => {
                  const [first, second] = recorded.frames;
                  if (!first) return;
                  shut();
                  navigate({ name: "compare", query: second ? { a: first.id, b: second.id } : { a: first.id } });
                }}>Compare Now</button>
              </div>
            ) : null}
            {recorded.warnings.length > 0 ? (
              <>
                <h4 id={id("warn")} class="ingest__heading">
                  Warnings
                </h4>
                <ul class="ingest__list ingest__list--warn" aria-labelledby={id("warn")}>
                  {recorded.warnings.map((w) => (
                    <li key={w}>{w}</li>
                  ))}
                </ul>
              </>
            ) : null}
          </section>
        ) : null}

        {waiting ? (
          <>
            {held.files.length > 0 ? (
              <>
                <h3 id={id("files")} class="ingest__heading">
                  {held.files.length === 1 ? "1 file" : `${held.files.length} files`}
                </h3>
                <ul class="ingest__list" aria-labelledby={id("files")}>
                  {held.files.map((f) => (
                    <li key={`${f.name}:${f.base64.length}`}>
                      <span class="ingest__name">{f.name}</span> <span class="ingest__size">{formatSize(byteSize(f.base64))}</span>
                    </li>
                  ))}
                </ul>
              </>
            ) : null}
            {held.refused.length > 0 ? (
              <>
                <h3 id={id("refused")} class="ingest__heading">
                  Not taken
                </h3>
                <ul class="ingest__list ingest__list--warn" aria-labelledby={id("refused")}>
                  {held.refused.map((r, i) => (
                    <li key={`${r.name}:${i}`}>{refusalText(r)}</li>
                  ))}
                </ul>
              </>
            ) : null}

            {held.files.length > 0 ? (
              <fieldset class="form-fields" disabled={saving}>
                <div class="defect-form__row">
                  <div class="defect-form__field">
                    <label for={id("platform")}>Platform</label>
                    <select id={id("platform")} value={form.platform} onChange={(e) => set("platform", e.currentTarget.value)}>
                      <option value="">Choose platform</option>
                      {choices.platforms.map((p) => (
                        <option key={p} value={p}>
                          {p}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div class="defect-form__field">
                    <label for={id("appearance")}>Appearance</label>
                    <select id={id("appearance")} value={form.appearance} onChange={(e) => set("appearance", e.currentTarget.value)}>
                      <option value="">Choose appearance</option>
                      {choices.appearances.map((a) => (
                        <option key={a} value={a}>
                          {a}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div class="defect-form__field">
                    <label for={id("pass")}>Pass</label>
                    <select id={id("pass")} value={form.pass} onChange={(e) => set("pass", e.currentTarget.value)}>
                      <option value="">No pass</option>
                      {choices.passes.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.id} {p.title}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
                <div class="defect-form__row">
                  <div class="defect-form__field">
                    <label for={id("device")}>Device</label>
                    <input id={id("device")} type="text" autocomplete="off" value={form.device} onInput={(e) => set("device", e.currentTarget.value)} />
                  </div>
                  <div class="defect-form__field">
                    <label for={id("app")}>App</label>
                    <input
                      id={id("app")}
                      type="text"
                      autocomplete="off"
                      list={id("apps")}
                      value={form.app}
                      onInput={(e) => set("app", e.currentTarget.value)}
                    />
                    <datalist id={id("apps")}>
                      {(app.model.value?.config.apps ?? []).map((a) => (
                        <option key={a} value={a} />
                      ))}
                    </datalist>
                  </div>
                </div>
                <div class="defect-form__field">
                  <label for={id("note")}>Note</label>
                  <textarea id={id("note")} rows={2} value={form.note} onInput={(e) => set("note", e.currentTarget.value)} />
                </div>
              </fieldset>
            ) : null}
          </>
        ) : null}

        {waiting && blocked !== null && held.files.length > 0 ? <p class="defect-form__hint">{blocked}</p> : null}
        <div class="defect-form__actions">
          {held.files.length > 0 ? (
            <button type="submit" class="button button--primary" disabled={!canSave}>
              {saving ? "Recording…" : held.files.length === 1 ? "Record 1 capture" : `Record ${held.files.length} captures`}
            </button>
          ) : null}
          <button type="button" class="button" onClick={shut}>
            {recorded && held.files.length === 0 ? "Done" : "Cancel"}
          </button>
        </div>
      </form>
    </dialog>
  );
}
