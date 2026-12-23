// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The calls between the page and the desktop app's Rust side
// (web/desktop/src-tauri/src/main.rs), and the guards each crosses: the
// arguments the page sends, checked before invoke, so a bad path is
// refused here as well as in Rust; each command's answer, checked against
// what was asked; a refusal's name and message; and the events Rust
// sends: files-changed, and the captures brought in by a drop onto the
// window (capture-dropped) or from the project's watch folder
// (capture-ready). Every file is named by root_id (rootId here: Tauri maps the
// case) and a project-relative slash path. The page never sends an
// absolute path, but to reopen a recent checkout by the path Rust itself
// listed (openRecent).

import { figmaNodeURL } from "@c65llc/gantry-core";
import { STUDIO_CATALOG_COMMANDS } from "./suite-catalog.ts";

import { checkPath, HEAD_BYTES } from "./host.ts";
import type { SaveAbout } from "./host.ts";

/** inTauri reports whether the page runs in the desktop app's window. */
export function inTauri(win: object = globalThis): boolean {
  return "__TAURI_INTERNALS__" in win;
}

/** The event the page checks the files on disk on (state.checkDisk). */
export const FILES_CHANGED = "files-changed";

/** The event a drop onto the window brings its files in as (Rust's intake.rs). */
export const CAPTURE_DROPPED = "capture-dropped";

/** The event a file settled in the project's watch folder comes in as (Rust's watch.rs). */
export const CAPTURE_READY = "capture-ready";

/** The event File → Open Folder… and Open Recent send (Rust's menu.rs, from tarmac): {kind: "folder"}, or {kind: "recent", path}. */
export const MENU_OPEN = "menu-open";

/** The event the menu sends for one of the page's own commands (menu-commands.ts), with its id. */
export const MENU_COMMAND = "menu-command";

/** The most bytes read_head may ask for: Rust's MAX_HEAD_BYTES. */
export const MAX_HEAD_BYTES = 64 * HEAD_BYTES;

/** A folder Rust opened: the id the page names it by, and its name. */
export interface Opened {
  rootId: number;
  name: string;
}

/** One recent checkout, newest first: its path (Rust's own), its folder name, and when it was opened (ms). */
export interface RecentCheckout {
  path: string;
  name: string;
  openedAt: number;
}

/**
 * The commit HEAD names. The desktop app reads it from the repository's
 * files and runs no git, so it cannot tell whether tracked files differ:
 * dirty is false and dirtyChecked says it was not checked.
 */
export interface GitHead {
  commit: string;
  dirty: boolean;
  dirtyChecked: boolean;
}

/** The watch folder a project was given: its name alone, never its path. */
export interface WatchFolder {
  name: string;
}

/**
 * The CLI commands the desktop app runs for the page (src-tauri/src/cli_run.rs):
 * sweep, doctor, evidence pull, evidence verify, and extends status, update
 * --dry-run (check), vendor and update.
 */
export const CLI_ACTIONS = ["sweep", "doctor", "lint-base", "evidence-pull", "evidence-verify", "extends-status", "extends-check", "extends-vendor", "extends-update"] as const;
export type CliAction = (typeof CLI_ACTIONS)[number];

/** What a CLI run printed and how it ended: code is null when it was stopped (timedOut) or ended by a signal. */
export interface CliRan {
  command: string;
  code: number | null;
  stdout: string;
  stderr: string;
  truncated: boolean;
  timedOut: boolean;
}

/** A file brought in for a capture: its base name, and its bytes, base64. */
export interface IncomingFile {
  name: string;
  base64: string;
}

/** Something dropped that Rust did not read (a folder, a file over the cap), and why. */
export interface RefusedFile {
  name: string;
  reason: string;
}

/** capture-dropped's payload: the files read, and what was refused. */
export interface CaptureDropped {
  files: IncomingFile[];
  refused: RefusedFile[];
}

/**
 * capture-ready's payload: the root whose watch folder the file settled
 * in, and the file, in files when Rust read it or in refused (with why)
 * when it could not take it.
 */
export interface CaptureReady extends CaptureDropped {
  rootId: number;
}

export interface StampValue {
  mtime: number;
  size: number;
}

/** Each command's arguments, as the page sends them. */
export interface Args {
  open_dialog: Record<string, never>;
  /** Opens a validated Figma node in the system browser. */
  open_figma_node: { id: string };
  /** New Project: core.init's files, which Rust writes into the empty folder its own dialog picks. The page names no folder. */
  initialize_project: { files: Record<string, string> };
  open_recent: { path: string };
  recents: Record<string, never>;
  list: { rootId: number };
  read_text: { rootId: number; path: string };
  read_head: { rootId: number; path: string; n: number };
  read_blob: { rootId: number; path: string };
  stat: { rootId: number; path: string };
  /** changes: text, or null to delete; blobs: base64 bytes; about: what the change is called and the files History keeps. Rust reads the content directory from gantry.yaml itself. */
  write: { rootId: number; changes: Record<string, string | null>; blobs: Record<string, string>; about: SaveAbout };
  git_head: { rootId: number };
  refresh: { rootId: number };
  /** Rust asks the user for the folder through its own dialog: the page names none. */
  set_watch_folder: { rootId: number };
  get_watch_folder: { rootId: number };
  clear_watch_folder: { rootId: number };
  /** The dock or taskbar badge (and the window title on Windows and Linux): count 0 clears it; the tooltip is plain text of at most MAX_TOOLTIP characters. */
  set_badge: { count: number; tooltip: string };
  /** Runs one fixed CLI command in the project, after Rust asks the user in its own dialog. The page names the action only. */
  cli_run: { rootId: number; action: CliAction };
}

/** What each command answers. */
export interface Results {
  open_dialog: Opened | null;
  open_figma_node: null;
  initialize_project: Opened | null;
  open_recent: Opened;
  recents: RecentCheckout[];
  list: string[];
  read_text: string | null;
  read_head: string | null;
  read_blob: Uint8Array;
  stat: StampValue | null;
  write: string[];
  git_head: GitHead | null;
  refresh: null;
  set_watch_folder: WatchFolder | null;
  get_watch_folder: WatchFolder | null;
  clear_watch_folder: null;
  set_badge: null;
  /** null: the user said no in Rust's dialog, and nothing ran. */
  cli_run: CliRan | null;
}

export type Command = keyof Args;

export const COMMANDS: readonly Command[] = [
  "open_dialog",
  "open_figma_node",
  "initialize_project",
  "open_recent",
  "recents",
  "list",
  "read_text",
  "read_head",
  "read_blob",
  "stat",
  "write",
  "git_head",
  "refresh",
  "set_watch_folder",
  "get_watch_folder",
  "clear_watch_folder",
  "set_badge",
  "cli_run",
];

/**
 * The Agent panel's commands. Its own modules send and check them
 * (agent/keys.ts, agent/local.ts), so they are not in COMMANDS.
 */
export const AGENT_COMMANDS: readonly string[] = [
  "agent_request",
  "agent_audit",
  "agent_key_status",
  "agent_key_set",
  "agent_key_delete",
  "acp_agents",
  "acp_set_custom",
  "acp_start",
  "acp_prompt",
  "acp_permission",
  "acp_cancel",
  "acp_stop",
];

/**
 * The start screen's offer of the command line tool (components/CliPrompt.tsx,
 * through store.ts's cliSetup), so they are not in COMMANDS either.
 */
export const CLI_COMMANDS: readonly string[] = ["cli_offer", "cli_install"];

/**
 * The page's commands for the menu bar (menu-commands.ts, through
 * store.ts's nativeMenu), which Rust only shows, so they are not in
 * COMMANDS either.
 */
export const MENU_COMMANDS: readonly string[] = ["menu_commands", "menu_undo"];

/** History and git. The shared host/history-port.ts sends and checks them, so they are not in COMMANDS. */
export const HISTORY_COMMANDS: readonly string[] = [
  "history_sync",
  "history_list",
  "history_texts",
  "history_clear",
  "git_look",
  "git_versions",
  "git_version_text",
];

/**
 * Settings…'s Git access switch. The shared host/git-access.ts sends and
 * checks them, so they are not in COMMANDS.
 */
export const GIT_ACCESS_COMMANDS: readonly string[] = ["git_access_state", "git_access_set"];

/** The most characters of tooltip set_badge takes: Rust's TOOLTIP_MAX. */
export const MAX_TOOLTIP = 200;

/** A refusal from Rust: its error's name and its sentence. */
export interface Refusal {
  name: string;
  message: string;
}

/** A guard's verdict: the value, typed, or why it was refused. */
export type Checked<T> = { ok: true; value: T } | { ok: false; error: string };

const refuse = (error: string): { ok: false; error: string } => ({ ok: false, error });

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v) && !ArrayBuffer.isView(v) && !(v instanceof ArrayBuffer);
}

function isRootId(v: unknown): v is number {
  return typeof v === "number" && Number.isSafeInteger(v) && v >= 0 && v <= 0xffff_ffff;
}

/** isPath reports whether v is a clean project-relative slash path (host.ts's checkPath). */
export function isPath(v: unknown): v is string {
  if (typeof v !== "string") return false;
  try {
    checkPath(v);
    return true;
  } catch {
    return false;
  }
}

const BASE64 = /^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/;

/** keysAre reports whether v has exactly the keys named. */
function keysAre(v: Record<string, unknown>, keys: string[]): boolean {
  const have = Object.keys(v);
  return have.length === keys.length && keys.every((k) => Object.hasOwn(v, k));
}

function isCliRan(v: unknown): v is CliRan {
  if (!isObject(v) || !keysAre(v, ["command", "code", "stdout", "stderr", "truncated", "timedOut"])) return false;
  const code = v["code"];
  return (
    typeof v["command"] === "string" &&
    (code === null || (typeof code === "number" && Number.isSafeInteger(code))) &&
    typeof v["stdout"] === "string" &&
    typeof v["stderr"] === "string" &&
    typeof v["truncated"] === "boolean" &&
    typeof v["timedOut"] === "boolean"
  );
}

function checkWriteArgs(a: Record<string, unknown>): string | undefined {
  const about = a["about"];
  const changes = a["changes"];
  const blobs = a["blobs"];
  if (!isObject(changes) || !isObject(blobs)) return "a write carries changes and blobs";
  if (Object.keys(changes).length + Object.keys(blobs).length === 0) return "a write changes at least one file";
  for (const [path, text] of Object.entries(changes)) {
    if (!isPath(path)) return `${JSON.stringify(path)} is not a path inside the project`;
    if (!(typeof text === "string" || text === null)) return `${path}: a change is text, or null to delete`;
  }
  for (const [path, data] of Object.entries(blobs)) {
    if (!isPath(path)) return `${JSON.stringify(path)} is not a path inside the project`;
    if (Object.hasOwn(changes, path)) return `${path} is both a change and a blob`;
    if (typeof data !== "string" || !BASE64.test(data)) return `${path}: a blob is base64`;
  }
  if (!isObject(about) || Object.keys(about).sort().join() !== "kept,label" || typeof about["label"] !== "string") return "a write says what it is called";
  if (!Array.isArray(about["kept"]) || !about["kept"].every(isPath)) return "a write names the files History keeps";
  return undefined;
}

/** checkArgs checks a command's arguments before the page sends them. */
export function checkArgs<C extends Command>(cmd: C, args: unknown): Checked<Args[C]> {
  if (!(COMMANDS as readonly unknown[]).includes(cmd)) return refuse(`no command ${JSON.stringify(cmd)}`);
  if (!isObject(args)) return refuse(`${cmd} takes an object of arguments`);
  const a = args;
  const shape = (keys: string[], bad?: string): Checked<Args[C]> => {
    if (!keysAre(a, keys)) return refuse(`${cmd} takes ${keys.length === 0 ? "no arguments" : keys.join(", ")}`);
    if (keys.includes("rootId") && !isRootId(a["rootId"])) return refuse(`${cmd}: rootId is not a root's id`);
    if (keys.includes("path") && cmd !== "open_recent" && !isPath(a["path"])) {
      return refuse(`${cmd}: ${JSON.stringify(a["path"])} is not a path inside the project`);
    }
    return bad === undefined ? { ok: true, value: a as Args[C] } : refuse(`${cmd}: ${bad}`);
  };
  switch (cmd) {
    case "open_dialog":
    case "recents":
      return shape([]);
    case "open_figma_node":
      return shape(["id"], typeof a["id"] === "string" && figmaNodeURL(a["id"]) !== null ? undefined : "id must be a Figma file key and numeric node ID");
    case "open_recent":
      return shape(["path"], typeof a["path"] === "string" && a["path"] !== "" ? undefined : "path is a recent checkout's path");
    case "initialize_project": {
      const files = a["files"];
      const good = isObject(files) && Object.entries(files).every(([path, text]) => isPath(path) && typeof text === "string");
      return shape(["files"], good ? undefined : "files maps paths inside the project to text");
    }
    case "list":
    case "git_head":
    case "refresh":
    case "clear_watch_folder":
    case "get_watch_folder":
    case "set_watch_folder":
      return shape(["rootId"]);
    case "read_text":
    case "read_blob":
    case "stat":
      return shape(["rootId", "path"]);
    case "cli_run":
      return shape(["rootId", "action"], (CLI_ACTIONS as readonly unknown[]).includes(a["action"]) ? undefined : `action is one of ${CLI_ACTIONS.join(", ")}`);
    case "read_head": {
      const n = a["n"];
      const good = typeof n === "number" && Number.isSafeInteger(n) && n >= 0 && n <= MAX_HEAD_BYTES;
      return shape(["rootId", "path", "n"], good ? undefined : `n is not 0 to ${MAX_HEAD_BYTES}`);
    }
    case "write":
      return shape(["rootId", "changes", "blobs", "about"], checkWriteArgs(a));
    case "set_badge": {
      const { count, tooltip } = a;
      const good = typeof count === "number" && Number.isSafeInteger(count) && count >= 0 && count <= 0xffff_ffff;
      if (!good) return shape(["count", "tooltip"], "count is a whole number from 0");
      return shape(["count", "tooltip"], typeof tooltip === "string" && [...tooltip].length <= MAX_TOOLTIP ? undefined : `tooltip is text of at most ${MAX_TOOLTIP} characters`);
    }
  }
  return refuse(`no command ${JSON.stringify(cmd)}`);
}

function isOpened(v: unknown): v is Opened {
  return isObject(v) && isRootId(v["rootId"]) && typeof v["name"] === "string";
}

function isRecent(v: unknown): v is RecentCheckout {
  return isObject(v) && typeof v["path"] === "string" && v["path"] !== "" && typeof v["name"] === "string" && typeof v["openedAt"] === "number";
}

/**
 * checkResult checks a command's answer against what it was asked for,
 * so a listing is paths inside the project, a stat is a stamp, and
 * read_blob's bytes are bytes. read_blob's ArrayBuffer is given as a
 * Uint8Array.
 */
export function checkResult<C extends Command>(cmd: C, value: unknown): Checked<Results[C]> {
  const ok = (good: boolean, what: string, v: unknown = value): Checked<Results[C]> =>
    good ? { ok: true, value: v as Results[C] } : refuse(`${cmd} did not answer ${what}`);
  switch (cmd) {
    case "open_dialog":
    case "initialize_project":
      return ok(value === null || isOpened(value), "a folder or nothing");
    case "open_recent":
      return ok(isOpened(value), "a folder");
    case "cli_run":
      return ok(value === null || isCliRan(value), "a run's output or nothing");
    case "recents":
      return ok(Array.isArray(value) && value.every(isRecent), "the recent checkouts");
    case "list":
    case "write":
      return ok(Array.isArray(value) && value.every(isPath), "paths inside the project");
    case "read_text":
    case "read_head":
      return ok(value === null || typeof value === "string", "text");
    case "read_blob":
      if (value instanceof ArrayBuffer) return ok(true, "bytes", new Uint8Array(value));
      return ok(value instanceof Uint8Array, "bytes");
    case "stat":
      return ok(
        value === null ||
          (isObject(value) && typeof value["mtime"] === "number" && Number.isFinite(value["mtime"]) && typeof value["size"] === "number" && Number.isSafeInteger(value["size"]) && value["size"] >= 0),
        "a stamp",
      );
    case "git_head":
      return ok(
        value === null || (isObject(value) && typeof value["commit"] === "string" &&
            /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/.test(value["commit"]) &&
            typeof value["dirty"] === "boolean" &&
            typeof value["dirtyChecked"] === "boolean"),
        "a commit",
      );
    case "open_figma_node":
    case "refresh":
    case "clear_watch_folder":
    case "set_badge":
      return ok(value === null || value === undefined, "nothing", null);
    case "get_watch_folder":
    case "set_watch_folder":
      return ok(value === null || (isObject(value) && keysAre(value, ["name"]) && isBaseName(value["name"])), "a folder's name or nothing");
  }
  return refuse(`no command ${JSON.stringify(cmd)}`);
}

/** checkRefusal reads what a command rejected with; anything not a refusal is described, never trusted as one. */
export function checkRefusal(err: unknown): Refusal {
  if (isObject(err) && typeof err["name"] === "string" && /^[A-Za-z]{1,64}$/.test(err["name"]) && typeof err["message"] === "string") {
    return { name: err["name"], message: err["message"] };
  }
  return { name: "TauriError", message: typeof err === "string" ? err : `the desktop app failed (${String(err)})` };
}

/** checkFilesChanged reads the files-changed event's payload: the root that changed. */
export function checkFilesChanged(payload: unknown): Checked<{ rootId: number }> {
  return isObject(payload) && keysAre(payload, ["rootId"]) && isRootId(payload["rootId"])
    ? { ok: true, value: { rootId: payload["rootId"] } }
    : refuse("files-changed names a root");
}

/** What menu-open asks for: the folder dialog, or a recent checkout by the path Rust listed. */
export type MenuOpen = { kind: "folder" } | { kind: "recent"; path: string };

/** checkMenuOpen reads menu-open's payload: {kind: "folder"}, or {kind: "recent", path} naming a recent checkout. */
export function checkMenuOpen(payload: unknown): Checked<MenuOpen> {
  if (isObject(payload) && keysAre(payload, ["kind"]) && payload["kind"] === "folder") return { ok: true, value: { kind: "folder" } };
  return isObject(payload) && keysAre(payload, ["kind", "path"]) && payload["kind"] === "recent" && typeof payload["path"] === "string" && payload["path"] !== ""
    ? { ok: true, value: { kind: "recent", path: payload["path"] } }
    : refuse("menu-open asks for the folder dialog or names a recent checkout");
}

/** checkMenuCommand reads menu-command's payload: the id of one of the page's commands. */
export function checkMenuCommand(payload: unknown): Checked<{ id: string }> {
  return isObject(payload) && keysAre(payload, ["id"]) && typeof payload["id"] === "string" && payload["id"] !== ""
    ? { ok: true, value: { id: payload["id"] } }
    : refuse("menu-command names a command");
}

/** isBaseName reports whether v is a file's name alone: no folder, no path. */
export function isBaseName(v: unknown): v is string {
  return typeof v === "string" && v !== "" && v.length <= 255 && !/[/\\\0]/.test(v) && v !== "." && v !== "..";
}

function isIncoming(v: unknown): v is IncomingFile {
  return isObject(v) && keysAre(v, ["name", "base64"]) && isBaseName(v["name"]) && typeof v["base64"] === "string" && BASE64.test(v["base64"]);
}

function isRefused(v: unknown): v is RefusedFile {
  return isObject(v) && keysAre(v, ["name", "reason"]) && isBaseName(v["name"]) && typeof v["reason"] === "string";
}

/** checkIntake reads a files-and-refusals payload, of the event named. */
function checkIntake(event: string, files: unknown, refused: unknown): Checked<CaptureDropped> {
  if (!Array.isArray(files) || !files.every(isIncoming)) return refuse(`${event}'s files are base names and base64`);
  if (!Array.isArray(refused) || !refused.every(isRefused)) return refuse(`${event}'s refusals are base names and reasons`);
  return { ok: true, value: { files: files.map((f) => ({ name: f.name, base64: f.base64 })), refused: refused.map((r) => ({ name: r.name, reason: r.reason })) } };
}

/** checkCaptureDropped reads capture-dropped's payload: files by base name and base64, and refusals. */
export function checkCaptureDropped(payload: unknown): Checked<CaptureDropped> {
  if (!isObject(payload) || !keysAre(payload, ["files", "refused"])) return refuse("capture-dropped carries files and refused");
  return checkIntake("capture-dropped", payload["files"], payload["refused"]);
}

/** checkCaptureReady reads capture-ready's payload: a root, and its file read or refused. */
export function checkCaptureReady(payload: unknown): Checked<CaptureReady> {
  if (!isObject(payload) || !keysAre(payload, ["rootId", "files", "refused"]) || !isRootId(payload["rootId"])) {
    return refuse("capture-ready names a root, its files and its refusals");
  }
  const got = checkIntake("capture-ready", payload["files"], payload["refused"]);
  return got.ok ? { ok: true, value: { rootId: payload["rootId"], ...got.value } } : got;
}


/** The workspace reads its native metadata through the shell adapter. */
export const STUDIO_COMMANDS: readonly string[] = ["studio_branch", "studio_path", ...STUDIO_CATALOG_COMMANDS];
