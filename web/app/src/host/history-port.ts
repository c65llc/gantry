// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// What the desktop app's Rust side answers of History and git (tarmac's
// history, project_git and kept), each answer checked before the page uses
// it. file-history.ts keeps what the page shows of it; the desktop host
// asks here too, and says when a write has landed (noteSaved).

import { signal } from "@preact/signals";

import type { Texts } from "../undo-steps.ts";

/** How a step came about: the app wrote it, another program, an agent, something while the app was closed, or git moved. */
export type HistoryKind = "app" | "outside" | "agent" | "closed" | "git";

export interface HistoryFile {
  path: string;
  change: "created" | "changed" | "deleted";
}

export interface HistoryStep {
  id: number;
  /** When, in milliseconds since 1970. */
  at: number;
  kind: HistoryKind;
  label: string;
  files: HistoryFile[];
}

/** What git has of a file: the text it has now, an earlier one, none, or it can't be told. */
export type GitHeld = "saved" | "changed" | "untracked" | "unknown";

export interface GitLook {
  /** The project is in a repository. */
  repository: boolean;
  /** HEAD's commit, when it can be told. */
  head: string | null;
  files: Readonly<Record<string, GitHeld>>;
}

export interface GitVersion {
  commit: string;
  at: number;
  author: string;
  subject: string;
}

/** Why Rust is asked to look at the files, which says how it tells of a change. */
export type HistoryCause = { why: "opened" } | { why: "changed" } | { why: "agent"; name: string };

/** Sends one command to the desktop app's Rust side. */
export type HistoryInvoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

/** HistoryPort is what the desktop app answers of the open project. */
export interface HistoryPort {
  sync(paths: string[], cause: HistoryCause): Promise<void>;
  steps(): Promise<HistoryStep[]>;
  texts(id: number): Promise<{ before: Texts; after: Texts }>;
  clear(): Promise<void>;
  /** look is null with Git access off. */
  look(paths: string[]): Promise<GitLook | null>;
  versions(path: string): Promise<GitVersion[]>;
  versionText(path: string, commit: string): Promise<string | null>;
}

const KINDS: ReadonlySet<unknown> = new Set(["app", "outside", "agent", "closed", "git"]);
const CHANGES: ReadonlySet<unknown> = new Set(["created", "changed", "deleted"]);
const HELD: ReadonlySet<unknown> = new Set(["saved", "changed", "untracked", "unknown"]);

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const isText = (v: unknown): v is string => typeof v === "string";
const isTextOrNull = (v: unknown): v is string | null => v === null || typeof v === "string";
const listOf =
  <T>(is: (v: unknown) => v is T) =>
  (v: unknown): v is T[] =>
    Array.isArray(v) && v.every(is);
const recordOf =
  <T>(is: (v: unknown) => v is T) =>
  (v: unknown): v is Record<string, T> =>
    isRecord(v) && Object.values(v).every(is);

const isNothing = (v: unknown): v is null => v === null || v === undefined;
const isFile = (v: unknown): v is HistoryFile => isRecord(v) && isText(v["path"]) && CHANGES.has(v["change"]);
const isStep = (v: unknown): v is HistoryStep =>
  isRecord(v) && Number.isSafeInteger(v["id"]) && Number.isFinite(v["at"]) && KINDS.has(v["kind"]) && isText(v["label"]) && listOf(isFile)(v["files"]);
const isTexts = recordOf(isTextOrNull);
const isBothTexts = (v: unknown): v is { before: Texts; after: Texts } => isRecord(v) && isTexts(v["before"]) && isTexts(v["after"]);
const isHeld = (v: unknown): v is GitHeld => HELD.has(v);
const isLook = (v: unknown): v is GitLook => isRecord(v) && typeof v["repository"] === "boolean" && isTextOrNull(v["head"]) && recordOf(isHeld)(v["files"]);
const isLookOrNull = (v: unknown): v is GitLook | null => v === null || isLook(v);
const isVersion = (v: unknown): v is GitVersion => isRecord(v) && isText(v["commit"]) && Number.isFinite(v["at"]) && isText(v["author"]) && isText(v["subject"]);

/** reason is what a refusal from Rust ({name, message}) or the page's own error says. */
const reason = (err: unknown): string => (isRecord(err) && isText(err["message"]) ? err["message"] : err instanceof Error ? err.message : String(err));

/** createHistoryPort asks Rust through invoke about the project it knows as rootId. */
export function createHistoryPort(invoke: HistoryInvoke, rootId: number): HistoryPort {
  const ask = async <T>(cmd: string, args: Record<string, unknown>, is: (v: unknown) => v is T): Promise<T> => {
    let value: unknown;
    try {
      value = await invoke(cmd, args);
    } catch (err) {
      throw new Error(reason(err), { cause: err });
    }
    if (!is(value)) throw new Error("The app gave an answer the window can't read. Restart the app and try again.");
    return value;
  };
  return {
    sync: async (paths, cause) => void (await ask("history_sync", { rootId, paths, cause }, isNothing)),
    steps: () => ask("history_list", { rootId }, listOf(isStep)),
    texts: (id) => ask("history_texts", { rootId, id }, isBothTexts),
    clear: async () => void (await ask("history_clear", {}, isNothing)),
    look: (paths) => ask("git_look", { rootId, paths }, isLookOrNull),
    versions: (path) => ask("git_versions", { rootId, path }, listOf(isVersion)),
    versionText: (path, commit) => ask("git_version_text", { rootId, path, commit }, isTextOrNull),
  };
}

/** The project's saves so far: Rust has kept each by the time it is counted. */
export const saves = signal(0);

/** noteSaved says a write landed: a host calls it, and the lists are read again. */
export function noteSaved(): void {
  saves.value++;
}
