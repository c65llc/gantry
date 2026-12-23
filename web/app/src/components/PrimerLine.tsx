// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// New Primer Line… and Rename Primer Line…, in modal dialogs: `gantry new
// primer-line` and `gantry rename-id primer:<platform>:<id>`. Like NewPass
// each shows what core.edit would write before anything is saved, saves
// through app.edit, and holds a change whose save failed for Retry save
// (retained.ts). A rename can change several files: the primer, the
// defects that owe the line, citations and the generated pages.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { ComponentChildren } from "preact";
import type { EditOp, Model } from "@c65llc/gantry-core";

import { DOWNLOAD_HINT } from "../copy.ts";
import { saveMode } from "../model/amend.ts";
import { confinesToContent, newPrimerLineOp, outsideContent, primerLineAddresses, renamePrimerLineOp } from "../model/primer.ts";
import type { PrimerLineFields } from "../model/primer.ts";
import type { EditOutcome } from "../state.ts";
import { platformLabel } from "../platform-label.ts";
import { app } from "../store.ts";
import { EditPreview, usePreview } from "./EditPreview.tsx";
import { retainedStatus, useRetained } from "./retained.ts";

interface Props {
  model: Model;
  /** Called once the dialog has shut, with what to tell the view. */
  onDone: (status: string | null) => void;
}

const RELOADED = "The project changed on disk, so Gantry reloaded it and wrote nothing. Check the preview, then save again.";

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

interface DialogProps {
  title: string;
  what: string;
  verb: string;
  op: EditOp | null;
  saved: string;
  onDone: (status: string | null) => void;
  /** The CLI command that makes the same change, for a host that cannot write all of it. */
  cli?: string;
  children: ComponentChildren;
}

/** PrimerDialog is the shared dialog: preview, save, Retry save and Cancel around a form's fields. */
function PrimerDialog({ title, what, verb, op, saved, onDone, cli, children }: DialogProps) {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const said = useRef<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const { retained, hold, release } = useRetained(() => setStatus(RELOADED));
  const mode = saveMode(app.host.value);
  const preview = usePreview(op, app.files.value, app.reads.value);
  const ready = preview !== null && !("error" in preview);
  const content = app.model.value?.config.content ?? "";
  const outside = ready && confinesToContent(app.host.value) ? outsideContent(preview.files.map((f) => f.path), content) : [];
  const canSave = retained ? !saving : ready && outside.length === 0 && !saving && mode !== "none";

  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);

  const shut = (text: string | null) => {
    said.current = text;
    dialog.current?.close();
  };
  const held = () => (retained ? `The ${what} is not saved yet: Save again, in the notice, writes it.` : null);

  function settle(outcome: EditOutcome) {
    if (outcome === "saved") shut(saved);
    else if (outcome === "pending") shut(`Queued the ${what} for download: ${DOWNLOAD_HINT}`);
    else if (outcome === "discarded") shut(`Another project was opened, so the ${what} was dropped.`);
    else if (outcome === "failed") {
      hold(null);
      setStatus(retainedStatus(`Retry save writes the ${what} again; it changes nothing more.`));
    } else {
      release();
      setStatus(RELOADED);
    }
  }

  async function save(e: Event) {
    e.preventDefault();
    if (!canSave) return;
    setSaving(true);
    setStatus(null);
    try {
      if (retained) settle(await app.retrySave());
      else if (preview && !("error" in preview)) settle((await app.edit([preview.op])).outcome);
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
        said.current = held();
      }}
      onClose={() => onDone(said.current)}
    >
      <form class="defect-form" onSubmit={save}>
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>{title}</h2>
        </div>
        <p class="defect-form__status" role="status">
          {status}
        </p>
        <fieldset class="form-fields" disabled={retained !== null}>
          {children}
        </fieldset>
        {retained ? null : <EditPreview preview={preview} asked={op !== null} />}
        {mode === "none" ? <p class="defect-form__hint">This folder is open view-only and cannot take changes here.</p> : null}
        {outside.length > 0 ? (
          <p class="defect-form__hint" role="alert">
            This {what} also changes {outside.join(", ")}, outside the content folder {content}, which this app writes nothing outside of.
            {cli ? <> Run <code>{cli}</code> in a terminal in the project folder instead.</> : null}
          </p>
        ) : null}
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={!canSave}>
            {retained ? "Retry save" : mode === "queue" ? `Queue ${what} for download` : verb}
          </button>
          <button type="button" class="button" onClick={() => shut(held())}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}

/** NewPrimerLine adds a line to a platform's primer, creating the primer when there is none. */
export function NewPrimerLine({ model, onDone }: Props) {
  const ids = useId();
  const platforms = [...model.config.platforms].sort();
  const defects = model.defects.map((d) => d.id);
  const [fields, setFields] = useState<PrimerLineFields>({ platform: platforms[0] ?? "", id: "", wrong: "", right: "", defect: defects[0] ?? "", reference: "", why: "" });
  const set = (key: keyof PrimerLineFields) => (e: { currentTarget: { value: string } }) => setFields({ ...fields, [key]: e.currentTarget.value });
  const op = fields.wrong.trim() !== "" || fields.right.trim() !== "" ? newPrimerLineOp(fields) : null;
  const text = (key: "id" | "wrong" | "right" | "reference" | "why", label: string, hint?: string) => (
    <div class="defect-form__field">
      <label for={`${ids}-${key}`}>{label}</label>
      <input id={`${ids}-${key}`} type="text" autocomplete="off" value={fields[key]} onInput={set(key)} aria-describedby={hint ? `${ids}-${key}-hint` : undefined} />
      {hint ? (
        <span id={`${ids}-${key}-hint`} class="defect-form__hint">
          {hint}
        </span>
      ) : null}
    </div>
  );
  return (
    <PrimerDialog title="New primer line" what="primer line" verb="Add line" op={op} saved={`Added the line to the ${fields.platform} primer.`} onDone={onDone}>
      <div class="defect-form__field">
        <label for={`${ids}-platform`}>Platform</label>
        <select id={`${ids}-platform`} value={fields.platform} onChange={set("platform")}>
          {platforms.map((p) => (
            <option key={p} value={p}>
              {platformLabel(p)}
            </option>
          ))}
        </select>
      </div>
      {text("wrong", "What went wrong")}
      {text("right", "The right way")}
      <div class="defect-form__field">
        <label for={`${ids}-defect`}>Defect</label>
        <select id={`${ids}-defect`} value={fields.defect} onChange={set("defect")} aria-describedby={`${ids}-defect-hint`}>
          {defects.map((d) => (
            <option key={d} value={d}>
              {d}
            </option>
          ))}
        </select>
        <span id={`${ids}-defect-hint`} class="defect-form__hint">
          The defect that taught this line.
        </span>
      </div>
      {text("id", "ID", "Kebab-case. Leave blank to make one from What went wrong.")}
      {text("reference", "Reference", "Optional: where the ruling or the implementation is, such as @ruling:safe-area.")}
      {text("why", "Why", "Optional: the reason for the guidance.")}
    </PrimerDialog>
  );
}

/** RenamePrimerLine gives a primer line a new ID, updating every owe and citation that names it. */
export function RenamePrimerLine({ model, onDone }: Props) {
  const ids = useId();
  const addresses = primerLineAddresses(model);
  const [address, setAddress] = useState(addresses[0] ?? "");
  const [newId, setNewId] = useState("");
  const op = newId.trim() !== "" ? renamePrimerLineOp(address, newId) : null;
  return (
    <PrimerDialog title="Rename primer line" what="rename" verb="Rename line" op={op} saved={`Renamed ${address} to ${newId.trim()}.`} onDone={onDone}
      cli={`gantry rename-id ${address} ${newId.trim()} --apply`}>
      <div class="defect-form__field">
        <label for={`${ids}-line`}>Line</label>
        <select id={`${ids}-line`} value={address} onChange={(e) => setAddress(e.currentTarget.value)}>
          {addresses.map((a) => (
            <option key={a} value={a}>
              {a}
            </option>
          ))}
        </select>
      </div>
      <div class="defect-form__field">
        <label for={`${ids}-new`}>New ID</label>
        <input id={`${ids}-new`} type="text" autocomplete="off" value={newId} onInput={(e) => setNewId(e.currentTarget.value)} aria-describedby={`${ids}-new-hint`} />
        <span id={`${ids}-new-hint`} class="defect-form__hint">
          Kebab-case. The defects that owe this line and the citations that name it change too.
        </span>
      </div>
    </PrimerDialog>
  );
}
