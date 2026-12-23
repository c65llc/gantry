// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Text typed into a form on a page and not saved yet, kept while the reader
// looks at something else: a form that lived only in its component would
// lose it on the way to another view. Drafts are held by key, for the open
// project only (another project starts with none), and the toolbar and the
// sidebar say which records have one.

import { batch, signal } from "@preact/signals";

import type { Host } from "./host/host.ts";
import { app } from "./store.ts";
import { MERGE_MS } from "./undo-steps.ts";

interface Held {
  owner: Host | null;
  entries: ReadonlyMap<string, unknown>;
}

const NONE: ReadonlyMap<string, unknown> = new Map();
const held = signal<Held>({ owner: null, entries: NONE });

/** What a draft was before one change to it, for Undo to take the change back before anything saved. */
interface DraftChange {
  key: string;
  was: unknown;
  /** The fields it changed: more typed into the same one soon after joins it. */
  fields: string;
  at: number;
}

const NO_CHANGES: readonly DraftChange[] = [];
/** The changes to the drafts there are, the newest last. */
const changes = signal<readonly DraftChange[]>(NO_CHANGES);
const isFields = (v: unknown): v is Readonly<Record<string, unknown>> => typeof v === "object" && v !== null && !Array.isArray(v);

/** fieldsChanged names the fields two values of a draft differ in. */
function fieldsChanged(was: unknown, now: unknown): string {
  const [a, b] = [isFields(was) ? was : {}, isFields(now) ? now : {}];
  return [...new Set([...Object.keys(a), ...Object.keys(b)])].filter((name) => a[name] !== b[name]).sort().join(" ");
}

/** The ruling whose amend form is asked for from elsewhere, until its page opens it. */
export const amendAsked = signal<string | null>(null);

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
  const was = next.get(key);
  if (value === undefined) {
    if (!next.delete(key)) return;
  } else next.set(key, value);
  // Another project's drafts are gone, and what was done to them.
  const past = held.value.owner === app.host.value ? changes.value : NO_CHANGES;
  batch(() => {
    held.value = { owner: app.host.value, entries: next };
    // Saved or discarded, there is nothing in it left to take back.
    changes.value = value === undefined ? past.filter((change) => change.key !== key) : withChange(past, { key, was, fields: fieldsChanged(was, value), at: Date.now() });
  });
}

/** withChange is past and change, which joins the last when it goes on with the same fields of the same draft. */
function withChange(past: readonly DraftChange[], change: DraftChange): readonly DraftChange[] {
  const last = past.at(-1);
  const joins = last !== undefined && last.key === change.key && last.fields === change.fields && change.at - last.at <= MERGE_MS;
  return joins ? [...past.slice(0, -1), { ...last, at: change.at }] : [...past, change];
}

/** canUndoDraft reports whether one of the drafts whose key isShowing names has a change to take back. */
export function canUndoDraft(isShowing: (key: string) => boolean): boolean {
  return held.value.owner === app.host.value && changes.value.some(({ key }) => isShowing(key));
}

/** undoDraft takes back the last change to the drafts whose key isShowing names, and reports whether there was one. */
export function undoDraft(isShowing: (key: string) => boolean): boolean {
  if (!canUndoDraft(isShowing)) return false;
  const change = changes.value.findLast(({ key }) => isShowing(key));
  if (!change) return false;
  const next = new Map(entries());
  if (change.was === undefined) next.delete(change.key);
  else next.set(change.key, change.was);
  batch(() => {
    held.value = { owner: app.host.value, entries: next };
    changes.value = changes.value.filter((each) => each !== change);
  });
  return true;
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
