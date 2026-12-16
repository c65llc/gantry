// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The desktop app's Git access setting, in Settings…. Rust keeps and
// enforces it (tarmac's git_access module, in the app's config folder, for
// every project): when it is off the app runs no git, reads nothing in a
// .git folder, and starts its command line tool with UIJIG_DENY_GIT=1. The
// page only shows it and asks Rust to change it, so a page that misbehaves
// cannot turn git back on behind the user's back without the switch saying
// so. Outside the desktop app there is no such setting (gitAccess stays null).

import { signal } from "@preact/signals";

import { localAgent } from "../agent/store.ts";

/** What Rust says about the setting (git_access_state, git_access_set). */
export interface GitAccessState {
  /** Git is off now. */
  denied: boolean;
  /** Why the switch cannot be changed (UIJIG_DENY_GIT in the app's environment), or null. */
  locked: string | null;
  /** Why the saved setting could not be read (git is then off), or null. */
  problem: string | null;
}

/** Sends one command to the desktop app's Rust side. */
export type GitAccessInvoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

/** The setting as Rust last gave it; null outside the desktop app. Reactive. */
export const gitAccess = signal<GitAccessState | null>(null);

/** Settings… is open. */
export const settingsOpen = signal(false);

let invoke: GitAccessInvoke | null = null;
/** The latest change asked for: an older answer arriving later is dropped. */
let latest = 0;

const isTextOrNull = (v: unknown): v is string | null => v === null || typeof v === "string";

/** isGitAccessState reports whether v is an answer of git_access_state or git_access_set. */
export function isGitAccessState(v: unknown): v is GitAccessState {
  if (typeof v !== "object" || v === null) return false;
  const r = v as Record<string, unknown>;
  return typeof r["denied"] === "boolean" && isTextOrNull(r["locked"]) && isTextOrNull(r["problem"]);
}

/** messageOf is what an error from Rust (a refusal, {name, message}) or the page says. */
export function messageOf(err: unknown): string {
  if (typeof err === "object" && err !== null && typeof (err as { message?: unknown }).message === "string") {
    return (err as { message: string }).message;
  }
  return String(err);
}

/**
 * connectGitAccess reads the setting from Rust once the desktop app starts,
 * and keeps send for changing it. When it cannot be read Settings says so;
 * Rust still enforces what it has.
 */
export async function connectGitAccess(send: GitAccessInvoke): Promise<void> {
  invoke = send;
  const at = ++latest;
  let next: GitAccessState;
  try {
    const value = await send("git_access_state");
    if (!isGitAccessState(value)) throw new Error("its answer was not the setting");
    next = value;
  } catch (err) {
    next = {
      denied: true,
      locked: null,
      problem: `The Git access setting could not be read (${messageOf(err)}). Restart the app; if this keeps happening, change the setting to save it again.`,
    };
  }
  if (at === latest) gitAccess.value = next;
}

/**
 * setGitAccess asks Rust to turn git off (denied true) or on, and shows its
 * answer. A local agent already running was started with the old setting
 * (UIJIG_DENY_GIT is fixed when a process starts, for it and the CLI it
 * runs), so a change ends it, or one still starting, and its chat: the next message starts it
 * again under the new one. It resolves to whether an agent was ended, and
 * rejects with Rust's message (the setting is locked, or could not be
 * saved), when the setting and the agent stay as they were.
 */
export async function setGitAccess(denied: boolean): Promise<boolean> {
  if (!invoke) throw new Error("Git access is a setting of the desktop app only.");
  const at = ++latest;
  const before = gitAccess.value?.denied;
  const value = await invoke("git_access_set", { denied });
  if (!isGitAccessState(value)) throw new Error("The desktop app's answer was not the Git access setting. Restart the app and retry.");
  if (at === latest) gitAccess.value = value;
  const local = localAgent.value;
  // An agent still starting has its environment already: end it too.
  if (value.denied === before || !local?.live()) return false;
  local.reset();
  return true;
}

/** resetGitAccess forgets the connection, for tests. */
export function resetGitAccess(): void {
  invoke = null;
  latest++;
  gitAccess.value = null;
  settingsOpen.value = false;
}
