// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Undo and redo, as the Edit menu, the project menu, the toast and the keys
// ask for them. What is typed and not saved in the ruling showing is taken
// back first, one change at a time, and then the saved edits (state.ts).
// The app shows the record a step was made on. A record git already has is
// not taken back: the notice offers the edit that amends it instead.

import { computed, signal } from "@preact/signals";

import { arrivalFor, recordOf } from "./arrival.ts";
import { amendAsked, canUndoDraft, rulingDraftKey, undoDraft } from "./drafts.ts";
import { routeTo } from "./record-files.ts";
import { navigate, route } from "./router.ts";
import type { Route } from "./router.ts";
import { unmadeNotice } from "./state.ts";
import type { EditOutcome, Place } from "./state.ts";
import { app } from "./store.ts";
import { undoKey } from "./undo-steps.ts";
import type { Direction, UndoStep } from "./undo-steps.ts";

/** The notice of the last undo or redo, and the way back it offers. */
export const stepNotice = signal<{ notice: string; offers: Direction } | null>(null);

/** isShowing reports whether key is what a form on the page showing keeps its draft under. */
function isShowing(key: string): boolean {
  const at = route.value;
  return at.name === "ruling" && (key === rulingDraftKey("answer", at.id) || key === rulingDraftKey("amend", at.id));
}

const hasDraftStep = computed(() => app.host.value !== null && canUndoDraft(isShowing));

export const canUndo = computed(() => hasDraftStep.value || app.canUndo.value);
export const canRedo = computed(() => app.canRedo.value);
/** What Undo would take: the draft's last change, or a saved edit by its name. */
export const undoLabel = computed(() => (hasDraftStep.value ? "Unsaved Change" : app.undoLabel.value));
export const redoLabel = computed(() => app.redoLabel.value);

/** goBack shows the record step was made on, where it was made on one that is still there. The editor's panel shows one record alone. */
function goBack(step: UndoStep<Place>): void {
  const at = step.place.showing as Route | undefined;
  if (!at || app.host.value?.kind === "vscode") return;
  const wanted = recordOf(at);
  if (wanted === null || wanted === recordOf(route.value)) return;
  if (arrivalFor(at, app.model.value).to === at) navigate(at);
}

/** run takes one step, says what it was, and goes back to where it was made. */
async function run(dir: Direction): Promise<EditOutcome | null> {
  const from = route.value;
  let taken: UndoStep<Place> | undefined;
  let unmade: string | null = null;
  let outcome: EditOutcome | null;
  try {
    outcome = await app[dir]((step, cause) => {
      taken = step;
      unmade = cause;
    });
  } catch (error) {
    app.notices.value = `Could not ${dir}: ${error instanceof Error ? error.message : String(error)}`;
    return null;
  }
  if (!taken) return outcome;
  if (outcome === "saved" || outcome === "pending") {
    const notice = `${dir === "undo" ? "Undid" : "Redid"} ${taken.label}.${unmade === null ? "" : ` ${unmadeNotice(unmade)}`}`;
    stepNotice.value = { notice, offers: dir === "undo" ? "redo" : "undo" };
    app.notices.value = notice;
  }
  // Whoever has gone on to somewhere else meanwhile keeps their place.
  if (route.value === from) goBack(taken);
  return outcome;
}

/** undo takes back the last change to the draft showing, or the last saved edit, its generated pages included. */
export async function undo(): Promise<EditOutcome | null> {
  if (hasDraftStep.peek() && undoDraft(isShowing)) return null;
  return run("undo");
}

/** redo makes the last undone edit again. */
export function redo(): Promise<EditOutcome | null> {
  return run("redo");
}

/** insteadOfUndo is what the notice offers for the record in the file at path, which git has: the ruling's amend form, or the defect or pass to edit; null for a file with no record of its own. */
export function insteadOfUndo(path: string): { label: string; run: () => void } | null {
  const record = routeTo(path);
  if (!record) return null;
  const ruling = record.kind === "ruling" ? app.model.value?.rulings.find((r) => r.id === record.id) : undefined;
  const isAmended = ruling !== undefined && ruling.status !== "proposed";
  const label = record.kind === "defect" ? "Open Defect" : record.kind === "pass" ? "Open Pass" : isAmended ? "Amend Ruling" : "Open Ruling";
  return {
    label,
    run: () => {
      app.notices.value = null;
      if (isAmended) amendAsked.value = record.id;
      navigate(record.to);
    },
  };
}

/**
 * listenUndo undoes and redoes from the keyboard (undoKey), outside text
 * fields, whose own undo those keys are. The desktop menu's Undo and Redo
 * press the same keys (host/desktop-edit.ts). It returns the way to stop.
 */
export function listenUndo(target: Document): () => void {
  const listen = (event: KeyboardEvent) => {
    const what = undoKey(event);
    if (what === "undo" && canUndo.peek()) void undo();
    else if (what === "redo" && canRedo.peek()) void redo();
    else return;
    event.preventDefault();
  };
  target.addEventListener("keydown", listen);
  return () => target.removeEventListener("keydown", listen);
}
