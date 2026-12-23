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

import {
  byteSize,
  captureInputs,
  captureOptions,
  defaultForm,
  describe,
  detailsFromName,
  fileKey,
  formatSize,
  ingestChoices,
  problem,
  recordBatches,
  recordedText,
  refusalText,
} from "../model/ingest.ts";
import type { DescribedFile, FileDetails, IngestChoices, IngestForm } from "../model/ingest.ts";
import { platformLabel } from "../platform-label.ts";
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

/** useThumb is an object URL of an image's bytes, or null for a file that is no image. */
function useThumb(name: string, base64: string): string | null {
  const [url, setUrl] = useState<string | null>(null);
  const type = IMAGE_TYPES[name.slice(name.lastIndexOf(".") + 1).toLowerCase()];
  useEffect(() => {
    if (type === undefined) return undefined;
    const made = URL.createObjectURL(new Blob([Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))], { type }));
    setUrl(made);
    return () => URL.revokeObjectURL(made);
  }, [base64, type]);
  return url;
}

const IMAGE_TYPES: Readonly<Record<string, string>> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp" };

/** FileRow is one file to record: its picture, its name and size, and what it is recorded as, which its name may have said. */
function FileRow({ described: { file, platform, appearance }, choices, form, labels, isSaving, onPick }: {
  described: DescribedFile;
  choices: IngestChoices;
  form: IngestForm;
  labels: Readonly<Record<string, string>> | undefined;
  isSaving: boolean;
  onPick: (own: FileDetails) => void;
}) {
  const url = useThumb(file.name, file.base64);
  const said = detailsFromName(file.name, choices, labels);
  // Where the name and the form disagree, say which one was taken.
  const isOther = (own: string | undefined, all: string, now: string) => own !== undefined && own === now && all !== "" && all !== own;
  const others = [
    ...(isOther(said.platform, form.platform, platform) ? [platformLabel(platform)] : []),
    ...(isOther(said.appearance, form.appearance, appearance) ? [appearance] : []),
  ];
  return (
    <li class="ingest__file">
      <span class="ingest__thumb" aria-hidden="true">{url === null ? <span>No preview</span> : <img src={url} alt="" />}</span>
      <span class="ingest__what">
        <span class="ingest__name">{file.name}</span>{" "}
        <span class="ingest__size">{formatSize(byteSize(file.base64))}</span>
        {others.length > 0 ? <span class="assertion-missing">Its name says {others.join(", ")}, so that is what is recorded.</span> : null}
      </span>
      <span class="ingest__own">
        <select aria-label={`${file.name}: platform`} disabled={isSaving} value={platform} onChange={(e) => onPick({ platform: e.currentTarget.value })}>
          <option value="">Platform…</option>
          {choices.platforms.map((p) => <option key={p} value={p}>{platformLabel(p)}</option>)}
        </select>
        <select aria-label={`${file.name}: appearance`} disabled={isSaving} value={appearance} onChange={(e) => onPick({ appearance: e.currentTarget.value })}>
          <option value="">Appearance…</option>
          {choices.appearances.map((a) => <option key={a} value={a}>{a}</option>)}
        </select>
      </span>
    </li>
  );
}

export function Ingest({ onClose }: Props) {
  const ids = useId();
  const id = (s: string) => `${ids}-${s}`;
  const dialog = useRef<HTMLDialogElement>(null);
  const choices = ingestChoices(app.model.value);
  const [form, setForm] = useState<IngestForm>(() => {
    const active = route.value;
    return defaultForm(active.name === "pass" && choices.passes.some((pass) => pass.id === active.id) ? active.id : choices.openPass);
  });
  const [picked, setPicked] = useState<ReadonlyMap<string, FileDetails>>(new Map());
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const [recorded, setRecorded] = useState<CaptureResult | null>(null);
  const held = intake.value ?? { files: [], refused: [] };
  const labels = app.model.value?.config.platformLabels;
  const described = describe(held.files, form, picked, choices, labels);
  const blocked = problem(described);
  const canSave = blocked === null && !saving;

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const set = (k: keyof IngestForm, v: string) => setForm({ ...form, [k]: v });

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    setSaving(true);
    setStatus(null);
    let done: CaptureResult | null = null;
    try {
      const project = app.host.value;
      const end = await recordBatches(described, {
        isSameProject: () => app.host.value === project,
        isHeld: (file) => intake.value?.files.includes(file) ?? false,
        // One call takes files of one platform and appearance, so a mixed batch is recorded in several.
        record: async (batch) => {
          const files = batch.map((f) => f.file);
          const { platform = "", appearance = "" } = batch[0] ?? {};
          const { outcome, result } = await app.capture(captureInputs(files), captureOptions({ ...form, platform, appearance }));
          if (outcome === "reloaded") return "reloaded";
          if (outcome !== "saved" || !result) return "discarded";
          done = done ? { ...result, frames: [...done.frames, ...result.frames], warnings: [...new Set([...done.warnings, ...result.warnings])] } : result;
          setRecorded(done);
          // What was recorded leaves the list; anything that came in meanwhile stays.
          const left = (intake.value?.files ?? []).filter((f) => !files.includes(f));
          intake.value = left.length > 0 ? { files: left, refused: [] } : null;
          return "saved";
        },
      });
      const before = done ? "Some of the files are recorded; the rest are still listed. " : "";
      if (end === "reloaded") {
        setStatus(`${before}The evidence manifest changed on disk, so Gantry reloaded the project and recorded nothing${done ? " more" : ""}. Save again records the files.`);
      } else if (end === "discarded") {
        setStatus(`${done ? "Some of the files are recorded. " : ""}Another project was opened, so nothing${done ? " more" : ""} was recorded.`);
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
                <ul class="ingest__files" aria-labelledby={id("files")}>
                  {described.map((f) => (
                    <FileRow key={fileKey(f.file)} described={f} choices={choices} isSaving={saving} form={form} labels={labels}
                      onPick={(own) => setPicked(new Map([...picked, [fileKey(f.file), { ...picked.get(fileKey(f.file)), ...own }]]))} />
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
                          {platformLabel(p)}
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
