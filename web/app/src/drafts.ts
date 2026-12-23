// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Text typed into a form on a page and not saved yet, kept while the reader
// looks at something else: a form that lived only in its component would
// lose it on the way to another view. Drafts are held by key, for the open
// project only (another project starts with none), and the toolbar and the
// sidebar say which records have one.

import { signal } from "@preact/signals";

import type { Host } from "./host/host.ts";
import { app } from "./store.ts";

interface Held {
  owner: Host | null;
  entries: ReadonlyMap<string, unknown>;
}

const NONE: ReadonlyMap<string, unknown> = new Map();
const held = signal<Held>({ owner: null, entries: NONE });

/** entries is the open project's drafts by key. */
function entries(): ReadonlyMap<string, unknown> {
  const { owner, entries: kept } = held.value;
  return owner === app.host.value ? kept : NONE;
}

/** draftOf is the draft kept under key, or undefined. The caller that wrote it knows its type. */
export function draftOf<T>(key: string): T | undefined {
  return entries().get(key) as T | undefined;
}

/** keepDraft keeps value under key for the open project; undefined forgets it. */
export function keepDraft(key: string, value: unknown): void {
  const next = new Map(entries());
  if (value === undefined) {
    if (!next.delete(key)) return;
  } else next.set(key, value);
  held.value = { owner: app.host.value, entries: next };
}

/**
 * forgetDraft forgets draft, whose save has ended, if it is what key still
 * holds. A save can outlive its project: what is typed since under the same
 * key, in the project opened after it, is not the save's to drop.
 */
export function forgetDraft(key: string, draft: unknown): void {
  if (entries().get(key) === draft) keepDraft(key, undefined);
}

/** current counts the drafts of records the project still has, and those of new ones; while the project does not load, they all wait. */
function current(): number {
  const model = app.model.value;
  if (!model) return entries().size;
  return [...entries().keys()].filter((key) => {
    const at = key.indexOf(":");
    const [form, id] = [key.slice(0, at), key.slice(at + 1)];
    if (form.startsWith("new-")) return true;
    const records = form === "defect" ? model.defects : form === "pass" ? model.passes : model.rulings;
    return records.some((r) => r.id === id);
  }).length;
}

/** countDrafts is how many things typed in the open project are not saved. */
export function countDrafts(): number {
  return current();
}

/** hasDrafts reports whether anything typed in the open project is not saved. */
export function hasDrafts(): boolean {
  return current() > 0;
}

/**
 * rulingDraftKey is the key what is typed in one of a ruling's forms is kept
 * under. The two forms have keys of their own: an answer's draft is not an
 * amendment, and the amend form takes the answer form's place on the page.
 */
export function rulingDraftKey(form: "answer" | "amend", id: string): string {
  return `${form}:${id}`;
}

/**
 * defectDraftKey is the key what is typed in a defect's form is kept under:
 * the defect being changed, or for a new one what its form started with, so
 * that each frame's "Disagrees with…" opens on its own words.
 */
export function defectDraftKey(id: string | undefined, initial?: object): string {
  return id === undefined ? `new-defect:${initial ? JSON.stringify(initial) : ""}` : `defect:${id}`;
}

/** The keys what is typed for a new ruling and a new pass is kept under. */
export const NEW_RULING_DRAFT = "new-ruling:";
export const NEW_PASS_DRAFT = "new-pass:";

/** passDraftKey is the key what is typed in a pass's form is kept under. */
export function passDraftKey(id: string): string {
  return `pass:${id}`;
}

/** hasDefectDraft reports whether a defect's changes, or without an ID a new defect, are typed and not saved. */
export function hasDefectDraft(id?: string): boolean {
  return draftOf(defectDraftKey(id)) !== undefined;
}

/** hasRulingDraft reports whether a ruling has an answer or an amendment typed and not saved. */
export function hasRulingDraft(id: string): boolean {
  return draftOf(rulingDraftKey("answer", id)) !== undefined || draftOf(rulingDraftKey("amend", id)) !== undefined;
}
