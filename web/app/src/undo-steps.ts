// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The steps Undo and Redo go over. A step is one saved change: what it is
// called, each file's text before and after, and the place it was made (the
// app's own). The app writes the texts, in its own save queue; this keeps
// the two stacks, says whether a step can still be taken, and names it.
//
// A step is checked against the files as they are when its turn comes, so
// another program's change blocks only the steps that touch the files it
// changed. Files the app generates from the others are left out of that
// check (blockedBy's generated), since the app makes them again.

import { computed, signal } from "@preact/signals";
import type { ReadonlySignal } from "@preact/signals";

/** Files' texts by path; null is no such file. */
export type Texts = Readonly<Record<string, string | null>>;

export type Direction = "undo" | "redo";

export interface UndoStep<Place> {
  /** What was done, as the Edit menu names it after Undo: "Rename Token". */
  label: string;
  before: Texts;
  after: Texts;
  /** Where the change was made, for the app to go back to. */
  place: Place;
  /** When it was made, or last merged into, in milliseconds. */
  at: number;
  /** Changes with the same key, made in quick succession, are one step: a value nudged or dragged. */
  merge?: string | undefined;
}

/** The most steps kept; the oldest is dropped past it. */
export const MAX_STEPS = 100;

/** How soon after the last a change with the same merge key joins its step, in milliseconds. */
export const MERGE_MS = 1000;

export interface UndoSteps<Place> {
  /** The steps Undo takes, the next one last. */
  readonly undos: ReadonlySignal<readonly UndoStep<Place>[]>;
  /** The steps Redo takes, the next one last. */
  readonly redos: ReadonlySignal<readonly UndoStep<Place>[]>;
  readonly canUndo: ReadonlySignal<boolean>;
  readonly canRedo: ReadonlySignal<boolean>;
  /** What Undo and Redo would take, or null when there is nothing. */
  readonly undoLabel: ReadonlySignal<string | null>;
  readonly redoLabel: ReadonlySignal<string | null>;
  /** record adds a change as a step and forgets what could be redone; it does nothing, and gives undefined, when no text differs. */
  record(step: { label: string; before: Texts; after: Texts; place: Place; merge?: string | undefined }): UndoStep<Place> | undefined;
  /** next is the step Undo or Redo would take. */
  next(dir: Direction): UndoStep<Place> | undefined;
  /** took moves step to the other stack, once its texts are written. */
  took(dir: Direction, step: UndoStep<Place>): void;
  /** drop forgets step, which can no longer be taken; the steps under it stay. */
  drop(step: UndoStep<Place>): void;
  clear(): void;
}

/** textIn is the text of path in files, or null when it is not there. */
export function textIn(files: Texts, path: string): string | null {
  return Object.hasOwn(files, path) ? (files[path] ?? null) : null;
}

/** A restore was confirmed over files that changed before its turn to be saved came. */
export class RestoreOverChangedError extends Error {
  override name = "RestoreOverChangedError";
  constructor(path: string) {
    super(`Not restored: ${path} changed after you chose this. Check what restoring would do now, then restore again.`);
  }
}

/**
 * checkShown throws RestoreOverChangedError unless files holds each text of
 * shown, the files as they were when a restore of texts was confirmed, and
 * still lacks each file of texts that shown lacks: a change queued ahead of
 * the restore may have saved newer ones.
 */
export function checkShown(files: Texts, shown: Texts, texts: Texts): void {
  const changed = [...Object.keys(shown), ...Object.keys(texts)].find((path) => textIn(files, path) !== textIn(shown, path));
  if (changed !== undefined) throw new RestoreOverChangedError(changed);
}

/**
 * createUndoSteps keeps one project's steps. mergePlaces joins the places of
 * two changes made one step: where the first began and where the last ended.
 */
export function createUndoSteps<Place>(options: { now?: () => number; mergePlaces?: (first: Place, last: Place) => Place } = {}): UndoSteps<Place> {
  const now = options.now ?? (() => Date.now());
  const mergePlaces = options.mergePlaces ?? ((first: Place) => first);
  const undos = signal<readonly UndoStep<Place>[]>([]);
  const redos = signal<readonly UndoStep<Place>[]>([]);

  /** changed is the change without the paths whose text it leaves as it was. */
  const changed = (before: Texts, after: Texts): { before: Texts; after: Texts } | null => {
    const paths = Object.keys(after).filter((p) => textIn(before, p) !== textIn(after, p));
    if (paths.length === 0) return null;
    return {
      before: Object.fromEntries(paths.map((p) => [p, textIn(before, p)])),
      after: Object.fromEntries(paths.map((p) => [p, textIn(after, p)])),
    };
  };

  return {
    undos,
    redos,
    canUndo: computed(() => undos.value.length > 0),
    canRedo: computed(() => redos.value.length > 0),
    undoLabel: computed(() => undos.value.at(-1)?.label ?? null),
    redoLabel: computed(() => redos.value.at(-1)?.label ?? null),
    record({ label, before, after, place, merge }) {
      const change = changed(before, after);
      if (!change) return undefined;
      const at = now();
      const last = undos.value.at(-1);
      const joins =
        last !== undefined &&
        merge !== undefined &&
        last.merge === merge &&
        redos.value.length === 0 &&
        at - last.at <= MERGE_MS &&
        // Only a change made to what the step left: anything between them keeps them apart.
        Object.entries(change.before).every(([p, text]) => !Object.hasOwn(last.after, p) || last.after[p] === text);
      redos.value = [];
      if (!joins) {
        const step: UndoStep<Place> = { label, ...change, place, at, merge };
        undos.value = [...undos.value, step].slice(-MAX_STEPS);
        return step;
      }
      const rest = undos.value.slice(0, -1);
      const whole = changed({ ...change.before, ...last.before }, { ...last.after, ...change.after });
      if (!whole) {
        // Nudged back to where it began: nothing is left to undo.
        undos.value = rest;
        return undefined;
      }
      const step: UndoStep<Place> = { label, ...whole, place: mergePlaces(last.place, place), at, merge };
      undos.value = [...rest, step];
      return step;
    },
    next: (dir) => (dir === "undo" ? undos : redos).value.at(-1),
    took(dir, step) {
      const [from, to] = dir === "undo" ? [undos, redos] : [redos, undos];
      from.value = from.value.filter((s) => s !== step);
      // A step taken back is whole: what comes next does not join it.
      to.value = [...to.value, { ...step, merge: undefined }];
    },
    drop(step) {
      undos.value = undos.value.filter((s) => s !== step);
      redos.value = redos.value.filter((s) => s !== step);
    },
    clear() {
      undos.value = [];
      redos.value = [];
    },
  };
}

/** sides is what the files hold before step is taken (from) and what taking it writes (to). */
export function sides(dir: Direction, step: { before: Texts; after: Texts }): { from: Texts; to: Texts } {
  return dir === "undo" ? { from: step.after, to: step.before } : { from: step.before, to: step.after };
}

/**
 * blockedBy is the first file that no longer holds what step left in it, or
 * null when step can be taken. A file generated says the app makes from the
 * others blocks nothing, unless the step is of such files alone.
 */
export function blockedBy(dir: Direction, step: { before: Texts; after: Texts }, files: Texts, generated: (path: string) => boolean = () => false): string | null {
  const { from } = sides(dir, step);
  const paths = Object.keys(from).sort();
  const written = paths.filter((p) => !generated(p));
  return (written.length > 0 ? written : paths).find((p) => textIn(files, p) !== from[p]) ?? null;
}

/** blockedNotice says why a step was not taken, and where the older text still is. */
export function blockedNotice(dir: Direction, label: string, path: string, history: boolean): string {
  const older = history ? " View › History has the older version." : " Its older version is in git, if it was committed.";
  return `Can't ${dir} ${label}: ${path} changed since. Nothing was written.${older}`;
}

/** menuTitle is Undo or Redo with the step it would take, as the Edit menu says it. */
export function menuTitle(dir: Direction, label: string | null): string {
  const verb = dir === "undo" ? "Undo" : "Redo";
  return label ? `${verb} ${label}` : verb;
}

let saving: string | undefined;

/**
 * saveAs runs start with label as the name of the change it asks to save,
 * for its undo step and for History. The app's state reads it (saveLabel) as
 * the change is asked for, in the same turn, and not once it is saved.
 */
export function saveAs<T>(label: string, start: () => T): T {
  const outer = saving;
  saving = label;
  try {
    return start();
  } finally {
    saving = outer;
  }
}

/** saveLabel is the name given to the change being asked for, or fallback for one asked for without. */
export function saveLabel(fallback: string): string {
  return saving ?? fallback;
}

/** The inputs whose text has no undo of its own. */
const NOT_TYPED = new Set(["checkbox", "radio", "range", "button", "submit", "reset", "color", "file"]);

/** keepsItsUndo reports whether el is in a control whose own undo the keys are, or in a dialog, which is not the project's to undo in. */
export function keepsItsUndo(el: EventTarget | null | undefined): boolean {
  if (!(el instanceof Element)) return false;
  if (el.closest("textarea, select, dialog, .cm-editor, [contenteditable]:not([contenteditable='false'])")) return true;
  const input = el.closest("input");
  return input !== null && !NOT_TYPED.has(input.type);
}

/**
 * undoKey says what a key press asks for: Mod+Z undo, Mod+Shift+Z or Ctrl+Y
 * redo; nothing where a text field keeps its own (keepsItsUndo), for a key
 * held down, or for a press something handled already.
 */
export function undoKey(e: KeyboardEvent): Direction | null {
  if (e.repeat || e.defaultPrevented || e.altKey || !(e.metaKey || e.ctrlKey)) return null;
  if (keepsItsUndo(e.composedPath()[0] ?? e.target)) return null;
  const key = e.key.toLowerCase();
  if (key === "z") return e.shiftKey ? "redo" : "undo";
  if (key === "y" && e.ctrlKey && !e.metaKey && !e.shiftKey) return "redo";
  return null;
}

/**
 * OwnFiles is the files a host created for the app since the project was
 * opened, with the text it last gave each. Undoing the edit that created a
 * file deletes it, which a host otherwise refuses, and only while the file
 * holds exactly that text.
 */
export class OwnFiles {
  readonly #texts = new Map<string, string>();

  /** wrote notes a write that landed: was is each path's text before it, and changes what it wrote. */
  wrote(was: Texts, changes: Texts): void {
    for (const [path, text] of Object.entries(changes)) {
      if (text === null) this.#texts.delete(path);
      else if (this.#texts.has(path) || textIn(was, path) === null) this.#texts.set(path, text);
    }
  }

  /** made reports whether the app created path and it still holds, as now, what the app gave it. */
  made(path: string, now: string | null): boolean {
    return now !== null && this.#texts.get(path) === now;
  }

  /** has reports whether the app created path. */
  has(path: string): boolean {
    return this.#texts.has(path);
  }

  clear(): void {
    this.#texts.clear();
  }
}
