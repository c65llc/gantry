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

/** current counts the drafts of rulings the project still has; while it does not load, they all wait. */
function current(): number {
  const rulings = app.model.value?.rulings;
  return [...entries().keys()].filter((key) => !rulings || rulings.some((r) => key.slice(key.indexOf(":") + 1) === r.id)).length;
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

/** hasRulingDraft reports whether a ruling has an answer or an amendment typed and not saved. */
export function hasRulingDraft(id: string): boolean {
  return draftOf(rulingDraftKey("answer", id)) !== undefined || draftOf(rulingDraftKey("amend", id)) !== undefined;
}
