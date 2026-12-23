// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// File a defect, or change one already filed, in a modal dialog: title, class, severity, the rulings it
// breaks, the platforms and apps it was seen on and the frames that show
// it. The form builds one new-defect op and shows what core.edit would
// write (the new file, as a diff) and the lint findings in it before
// anything is saved. Save goes through app.apply, so the write is checked
// against the disk like every other; a view-only folder queues the file
// for download instead, and a host that can do neither keeps Save
// disabled. Escape shuts the dialog and keeps what was typed for the next
// time it opens (drafts.ts); Cancel drops it. Neither writes. A save
// that fails leaves the defect filed in memory and its write kept: the
// dialog then holds it (retained.ts) and offers Retry save, never a
// second filing.

import type { ComponentChildren } from "preact";
import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Defect, Model } from "@c65llc/gantry-core";

import { saveMode } from "../model/amend.ts";
import { DEFECT_CLASS_MEANINGS, meaningOf } from "../model/labels.ts";
import { changesDefect, draftOfDefect, editDefectOp, emptyNewDefect, newDefectOp } from "../model/defects.ts";
import type { NewDefectDraft } from "../model/defects.ts";
import { DOWNLOAD_HINT } from "../copy.ts";
import { defectDraftKey, draftOf, forgetDraft, keepDraft } from "../drafts.ts";
import { beginWrite, isWriting } from "../in-flight.ts";
import type { EditOutcome } from "../state.ts";
import { platformLabel } from "../platform-label.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { FramePicker } from "./FramePicker.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

interface Props {
  model: Model;
  /** What the form starts with, over an empty draft: a frame's disagreement pre-fills it. */
  initial?: Partial<NewDefectDraft>;
  /** The defect to change; without one the form files a new defect. */
  defect?: Defect;
  /**
   * Called once the dialog has shut, with what to tell the view, if
   * anything, and the ID of the defect written (null when nothing was, or
   * the file was only queued for download).
   */
  onDone: (status: string | null, filed: string | null) => void;
}

function touched(d: NewDefectDraft): boolean {
  return Object.values(d).some((v) => (Array.isArray(v) ? v.length > 0 : v !== ""));
}

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

/** What a save that keeps the dialog open says. */
const EMPTY_PATHS: readonly string[] = [];
const STAYS: Partial<Record<EditOutcome, string>> = {
  reloaded: "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.",
};

/**
 * Checks is a group of checkboxes for picking any of options, kept in the
 * order they are picked, as the CLI keeps its repeated flags in the order
 * given.
 */
export function Checks({
  legend,
  options,
  picked,
  onChange,
  empty,
}: {
  legend: string;
  options: { value: string; label: ComponentChildren }[];
  picked: readonly string[];
  onChange: (next: string[]) => void;
  empty: string;
}) {
  return (
    <fieldset class="defect-form__checks">
      <legend>{legend}</legend>
      {options.length === 0 ? (
        <p class="defect-form__hint">{empty}</p>
      ) : (
        options.map((o) => (
          <label key={o.value} class="defect-form__check">
            <input
              type="checkbox"
              checked={picked.includes(o.value)}
              onChange={(e) =>
                onChange(
                  e.currentTarget.checked ? [...picked, o.value] : picked.filter((v) => v !== o.value),
                )
              }
            />{" "}
            {o.label}
          </label>
        ))
      )}
    </fieldset>
  );
}

export function NewDefect({ model, initial, defect, onDone }: Props) {
  const ids = useId();
  const id = (name: string) => `${ids}-${name}`;
  const dialog = useRef<HTMLDialogElement>(null);
  const result = useRef<{ said: string | null; filed: string | null }>({ said: null, filed: null });
  const draftKey = defectDraftKey(defect?.id, initial);
  const draft: NewDefectDraft = draftOf<NewDefectDraft>(draftKey) ?? { ...(defect ? draftOfDefect(defect) : emptyNewDefect()), ...initial };
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => setStatus(STAYS.reloaded ?? null));
  const host = app.host.value;
  const mode = saveMode(host);
  const op = defect ? (changesDefect(defect, draft) ? editDefectOp(defect, draft) : null) : touched(draft) ? newDefectOp(draft) : null;
  // The embedded editor lints its own disk snapshot. Its edit operation carries the prospective diagnostics.
  const projectScope = host?.kind !== "vscode";
  const projectPaths = projectScope ? host?.paths ?? EMPTY_PATHS : undefined;
  const preview = usePreview(op, app.files.value, app.reads.value, projectPaths);
  // The form can be sent before the preview is worked out: the save runs the same edit, and refuses what it would.
  const isRefused = preview !== null && "error" in preview;
  const ready = op !== null && !isRefused && draft.title.trim() !== "" && draft.class !== "" && draft.severity !== "";
  // A save may outlive the dialog it began in: one opened again meanwhile must not file the same defect twice,
  // nor may what is typed under a running save be dropped with the draft when it ends.
  const isBeingWritten = isWriting(draftKey);
  const canSave = retained ? !saving : ready && !saving && !isBeingWritten && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const set = <K extends keyof NewDefectDraft>(k: K, v: NewDefectDraft[K]) => {
    const next = { ...draft, [k]: v };
    keepDraft(draftKey, (defect ? changesDefect(defect, next) : touched(next)) ? next : undefined);
  };
  const shut = (said: string | null, filed: string | null = null) => {
    forgetDraft(draftKey, draft);
    result.current = { said, filed };
    dialog.current?.close();
  };
  // Shut while it holds a change (Cancel, Escape), the dialog says where its write went.
  const held = () => (retained ? `${retained.id ?? "The defect"} is not saved yet: Save again, in the notice, writes it.` : null);
  const missing = draft.title.trim() === "" ? "Give it a title" : draft.class === "" || draft.severity === "" ? "Choose a class and severity" : null;

  /** settle acts on a save's outcome, for the defect id it filed. */
  function settle(outcome: EditOutcome, id: string | null) {
    const filed = id ?? "the defect";
    if (outcome === "saved") shut(defect ? `Saved ${filed}.` : `Filed ${filed}.`, id);
    else if (outcome === "pending") shut(`Queued ${filed} for download: ${DOWNLOAD_HINT}`);
    else if (outcome === "discarded") shut(`Another project was opened, so the ${defect ? "change" : "defect"} was dropped.`);
    else if (outcome === "failed") {
      // Closed meanwhile: the write is kept, and Save again in the notice makes it. The draft would file it a second time.
      if (!dialog.current) {
        forgetDraft(draftKey, draft);
        return;
      }
      hold(id);
      setStatus(retainedStatus(`Retry save writes ${filed} again; it ${defect ? "changes nothing twice" : "files nothing new"}.`));
    } else {
      release();
      setStatus(STAYS[outcome] ?? null);
    }
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    const endWrite = beginWrite(draftKey, draft);
    setSaving(true);
    setStatus(null);
    try {
      if (retained) settle(await app.retrySave(), retained.id);
      else if (op) {
        const { outcome, created } = await app.edit([op]);
        settle(outcome, defect?.id ?? created[0] ?? null);
      }
    } catch (err) {
      setStatus(`Not saved: ${message(err)}`);
    } finally {
      endWrite();
      setSaving(false);
    }
  }

  const { config } = model;
  return (
    <dialog
      ref={dialog}
      class="defect-dialog"
      aria-labelledby={id("h")}
      onCancel={() => {
        const kept = draftOf(draftKey) !== undefined ? `What you typed is kept: ${defect ? `edit ${defect.id}` : "open the form"} again to go on.` : null;
        if (retained) keepDraft(draftKey, undefined);
        const running = saving ? `${defect ? defect.id : "The defect"} is still being saved.` : null;
        result.current = { said: held() ?? running ?? kept, filed: null };
      }}
      onClose={() => onDone(result.current.said, result.current.filed)}
    >
      <form class="defect-form defect-form--filing" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={id("h")}>{defect ? `Edit ${defect.id}` : "New defect"}</h2>
        </div>
        <p class="defect-form__status" role="status">
          {isBeingWritten && !saving ? "This defect is still being saved." : status}
        </p>
        <fieldset class="form-fields" disabled={retained !== null || isBeingWritten}>
          <div class="defect-form__field">
            <label for={id("title")}>Title</label>
            <input id={id("title")} type="text" autofocus value={draft.title} onInput={(e) => set("title", e.currentTarget.value)} />
          </div>
          <div class="defect-form__field">
            <label for={id("body")}>What is wrong</label>
            <textarea id={id("body")} rows={4} aria-describedby={id("body-hint")} value={draft.body} onInput={(e) => set("body", e.currentTarget.value)} />
            <span id={id("body-hint")} class="defect-form__hint">What you saw, and what the ruling asks for. Markdown, optional.</span>
          </div>
          <div class="defect-form__row">
            <div class="defect-form__field">
              <label for={id("class")}>Class</label>
              <select id={id("class")} value={draft.class} required aria-describedby={id("class-hint")} aria-invalid={draft.title.trim() && draft.class === "" ? true : undefined} onChange={(e) => set("class", e.currentTarget.value)}>
                <option value="">Choose a class</option>
                {config.classes.map((c) => (
                  <option key={c} value={c}>
                    {meaningOf(DEFECT_CLASS_MEANINGS, c) ? `${c}: ${meaningOf(DEFECT_CLASS_MEANINGS, c)}` : c}
                  </option>
                ))}
              </select>
              <span id={id("class-hint")} class="defect-form__hint">
                Why it happened. It decides the proof that closes the defect.
              </span>
            </div>
            <div class="defect-form__field">
              <label for={id("severity")}>Severity</label>
              <select id={id("severity")} value={draft.severity} required aria-invalid={draft.title.trim() && draft.severity === "" ? true : undefined} onChange={(e) => set("severity", e.currentTarget.value)}>
                <option value="">Choose a severity</option>
                {config.severities.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <Checks
            legend="Rulings"
            empty="This project has no rulings."
            picked={draft.rulings}
            onChange={(v) => set("rulings", v)}
            options={model.rulings.map((r) => ({
              value: r.id,
              label: (
                <>
                  <code>{r.id}</code> {r.noun}
                </>
              ),
            }))}
          />
          <div class="defect-form__row">
            <Checks
              legend="Platforms"
              empty="gantry.yaml names no platforms."
              picked={draft.platforms}
              onChange={(v) => set("platforms", v)}
              options={config.platforms.map((p) => ({ value: p, label: platformLabel(p) }))}
            />
            {config.apps.length > 0 ? (
              <Checks
                legend="Apps"
                empty="gantry.yaml names no apps."
                picked={draft.apps}
                onChange={(v) => set("apps", v)}
                options={config.apps.map((a) => ({ value: a, label: a }))}
              />
            ) : null}
          </div>
          <FramePicker legend="Frames" model={model} picked={draft.frames} onChange={(v) => set("frames", v)} />
        </fieldset>

        {retained ? null : <EditPreview preview={preview} asked={op !== null} projectScope={projectScope} />}

        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave} aria-describedby={missing && !retained ? id("missing") : undefined}>
            {retained ? "Retry save" : mode === "queue" ? "Queue defect for download" : defect ? "Save changes" : "File defect"}
          </button>
          <button type="button" class="button" onClick={() => shut(held())}>
            Cancel
          </button>
          {missing && !retained ? (
            <span id={id("missing")} class="defect-form__hint">
              {config.classes.length === 0 || config.severities.length === 0
                ? `Set defects.classes and defects.severities in gantry.yaml before ${defect ? "saving" : "filing"}.`
                : `${missing} before ${defect ? "saving" : "filing"}.`}
            </span>
          ) : null}
        </div>
      </form>
    </dialog>
  );
}
