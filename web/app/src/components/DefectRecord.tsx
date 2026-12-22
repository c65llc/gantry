// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The selected defect in the Inspector: its record, the whole of what was
// filed as wrong, the frames that show it, and what can be done with it:
// edit it, mark it as fixed or open it again, and close it with its proof.

import { useId, useRef, useState } from "preact/hooks";
import type { Defect, Model } from "@c65llc/gantry-core";

import { DOWNLOAD_HINT } from "../copy.ts";
import { saveMode } from "../model/amend.ts";
import { DONE, draftOfDefect, editDefectOp, statusLabel } from "../model/defects.ts";
import { DEFECT_CLASS_MEANINGS, meaningOf } from "../model/labels.ts";
import { refusal } from "../model/refusal.ts";
import { platformLabel } from "../platform-label.ts";
import { refHref } from "../refs.ts";
import { app } from "../store.ts";
import { Frame } from "./Frame.tsx";
import { Markdown } from "./Markdown.tsx";
import { RefText } from "./RefText.tsx";

interface Props {
  defect: Defect;
  model: Model;
  /** Opens the form that changes the defect; from is the button, for focus to go back to. */
  onEdit(id: string, from: HTMLElement): void;
  /** Opens the close dialog. */
  onClose(id: string, from: HTMLElement): void;
  /** Tells the board what came of a change of status. */
  onStatus(said: string): void;
}

export function DefectRecord({ defect: d, model, onEdit, onClose, onStatus }: Props) {
  const [isSaving, setSaving] = useState(false);
  const canWrite = saveMode(app.host.value) !== "none";
  const meaning = meaningOf(DEFECT_CLASS_MEANINGS, d.class);
  const frames = d.frames.map((id) => ({ id, frame: model.frames.find((frame) => frame.id === id) }));

  // Not fixing a defect needs a reason, which is asked for here rather than in a dialog of one field.
  const [reason, setReason] = useState<string | null>(null);
  const reasonId = useId();
  const wontFix = useRef<HTMLButtonElement>(null);

  async function setStatus(status: "open" | "fixed" | "wontfix", why?: string) {
    if (isSaving) return;
    setSaving(true);
    try {
      const outcome = await app.apply([editDefectOp(d, { ...draftOfDefect(d), status, ...(why === undefined ? {} : { why }) })]);
      const now = status === "fixed" ? `Marked ${d.id} as fixed. Close it once its proof is in.`
        : status === "wontfix" ? `Marked ${d.id} as won't fix.` : `Opened ${d.id} again.`;
      if (outcome === "saved" || outcome === "pending") setReason(null);
      if (outcome === "saved") onStatus(now);
      else if (outcome === "pending") onStatus(`Queued the change to ${d.id} for download: ${DOWNLOAD_HINT}`);
      else if (outcome === "reloaded") onStatus(`${d.id} changed on disk, so Gantry reloaded it and wrote nothing. Try again.`);
      else if (outcome === "failed") onStatus(`${d.id} is not saved yet: Save again, in the notice, writes it.`);
    } catch (err) {
      onStatus(`Not saved: ${refusal(err)}`);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section class="inspector" aria-labelledby="inspector-defect">
      <h2 id="inspector-defect" class="inspector__title">
        Defect
      </h2>
      <p class="defect-record__title"><RefText text={d.title} model={model} /></p>
      <div class="ledger__inspector-section">
        <h3>What is wrong</h3>
        {d.body.trim() ? <Markdown text={d.body} model={model} /> : <p>Nothing written yet. Edit the defect to say what you saw and what was expected.</p>}
      </div>
      {frames.length > 0 ? (
        <div class="ledger__inspector-section">
          <h3>Frames</h3>
          {frames.map(({ id, frame }) => (frame ? <Frame key={id} frame={frame} model={model} /> : <p key={id}><code class="ref-unknown">{id}</code> is not in the evidence manifest.</p>))}
        </div>
      ) : null}
      <dl class="inspector__form">
        <dt>ID</dt>
        <dd><code>{d.id}</code></dd>
        <dt>Status</dt>
        <dd>{statusLabel(d.status)}{d.wontfixReason ? `: ${d.wontfixReason}` : ""}</dd>
        <dt>Class</dt>
        <dd>{d.class || "not set"}{meaning ? `: ${meaning}` : ""}</dd>
        <dt>Severity</dt>
        <dd>{d.severity || "not set"}</dd>
        <dt>Platforms</dt>
        <dd>{d.platforms.length === 0 ? "none named" : d.platforms.map(platformLabel).join(", ")}</dd>
        {d.apps.length > 0 ? (
          <>
            <dt>Apps</dt>
            <dd>{d.apps.join(", ")}</dd>
          </>
        ) : null}
        <dt>Rulings</dt>
        <dd>
          {d.rulings.length === 0 ? "none cited" : d.rulings.map((ruling, i) => {
            const href = refHref("ruling", ruling, model);
            return <span key={ruling}>{i > 0 ? ", " : null}{href === null ? <code class="ref-unknown">{ruling}</code> : <a href={href}>{ruling}</a>}</span>;
          })}
        </dd>
        <dt>File</dt>
        <dd><code class="inspector__path">{d.file}</code></dd>
      </dl>
      {canWrite && reason !== null ? (
        <form class="defect-record__reason" onSubmit={(e) => {
          e.preventDefault();
          if (reason.trim() !== "") void setStatus("wontfix", reason);
        }}>
          <label for={reasonId}>Why it will not be fixed</label>
          <textarea id={reasonId} rows={3} required value={reason} aria-describedby={`${reasonId}-hint`} onInput={(e) => setReason(e.currentTarget.value)}
            ref={(el) => {
              if (el && !el.dataset["met"]) {
                el.dataset["met"] = "";
                el.focus();
              }
            }} />
          <span id={`${reasonId}-hint`} class="defect-form__hint">Required. It stays on the defect, for whoever finds the same thing next.</span>
          <div class="defect-record__reason-actions">
            <button type="submit" class="button button--small button--primary" disabled={isSaving || reason.trim() === ""}>Mark as won't fix</button>
            <button type="button" class="button button--small" onClick={() => {
              setReason(null);
              requestAnimationFrame(() => wontFix.current?.focus());
            }}>Cancel</button>
          </div>
        </form>
      ) : null}
      {canWrite && reason === null ? (
        <div class="ledger__inspector-actions">
          {DONE.has(d.status) ? null : <button type="button" class="button button--small button--primary" onClick={(e) => onClose(d.id, e.currentTarget)}>Close with proof</button>}
          {d.status === "open" ? <button type="button" class="button button--small" disabled={isSaving} onClick={() => void setStatus("fixed")}>Mark as fixed</button>
            : <button type="button" class="button button--small" disabled={isSaving} onClick={() => void setStatus("open")}>Open again</button>}
          {DONE.has(d.status) ? null : <button ref={wontFix} type="button" class="button button--small" disabled={isSaving} onClick={() => setReason("")}>Won't fix…</button>}
          <button type="button" class="button button--small" onClick={(e) => onEdit(d.id, e.currentTarget)}>Edit defect</button>
        </div>
      ) : null}
    </section>
  );
}
