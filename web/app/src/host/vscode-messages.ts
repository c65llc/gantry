// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The messages between the VS Code extension and the app embedded in its
// webview (embed.tsx), and the guards each side reads them through. Both
// sides import this file, so the two agree on one shape. A message that is
// not one of these, or that names a path other than a clean
// project-relative one, is refused before anything acts on it.
//
// The webview asks; the extension answers with a reply of the same id:
// the project's files (the WorkspaceHost, unsaved buffers laid over the
// disk), one file, a blob's bytes, a stat, a directory's listing, a write
// (through the extension's WorkspaceEdit path), or a core call answered by
// the extension's own core for the project, so the panel and the editor
// read one model and the webview runs no WebAssembly. A core call's files
// are checked here for their shape alone: the extension ignores them and
// passes core its own read of the project, so a page can never have core
// speak of files the extension did not read. An edit to save (edit) is
// core.edit on that read with the panel's edits not yet confirmed laid
// over, which the extension keeps: a write is taken only when it is all of
// them, exactly, and they are kept until the webview says it took the
// write's stamps (confirm). The extension also tells the webview when the
// project changed (reload), and the webview asks it to open another
// record in a panel of its own (open).

import { checkPath, HEAD_BYTES } from "./host.ts";
import type { GitHeld } from "./history-port.ts";

/** The core calls the webview may make: those the app's state and its edit previews use. */
export const CORE_FNS = ["model", "lint", "edit", "rules"] as const;
export type CoreFn = (typeof CORE_FNS)[number];

/** The most bytes of text one write may carry, all its files together. */
export const MAX_WRITE_BYTES = 4 * 1024 * 1024;
/**
 * The most text, in UTF-16 code units (so at most 192 MiB of UTF-8), a
 * core call's files may hold together: far past any real project, and
 * counted without encoding it.
 */
export const MAX_CORE_CHARS = 64 * 1024 * 1024;
/** The most bytes readHead may ask for. */
export const MAX_HEAD_BYTES = 64 * HEAD_BYTES;

/** The record views a panel shows. */
export type EmbedView = "ruling" | "pass";

/** What the panel's page sets on window.__GANTRY_EMBED__ before the bundle loads. */
export interface EmbedConfig {
  view: EmbedView;
  id: string;
  /** The project folder's name, shown in the header. */
  name: string;
  /** Set only under the integration tests (GANTRY_PANEL_TEST): turns on the test-only messages. */
  test?: boolean;
}

// ---------------------------------------------------------------------
// Webview → extension.

export type Request =
  | { type: "readAll"; id: number }
  | { type: "read"; id: number; path: string }
  | { type: "readHead"; id: number; path: string; n: number }
  | { type: "readBlob"; id: number; path: string }
  | { type: "stat"; id: number; path: string }
  | { type: "listDir"; id: number; dir: string }
  /**
   * changes is the new text of each file; base is each file's text as
   * the webview last read it (null: it had no such file), and the write
   * is refused if the editor now holds anything else. Nothing is deleted.
   */
  | { type: "write"; id: number; changes: Record<string, string>; base: Record<string, string | null> }
  | { type: "core"; id: number; fn: CoreFn; args: unknown[] }
  /** core.edit of ops to save, which the extension keeps so its result may be written (Host.edit). */
  | { type: "edit"; id: number; ops: Record<string, unknown>[] }
  /**
   * Undo or redo: texts the extension has read or worked out before, to put
   * back, with the generated pages they make (rebuild), kept so the result
   * may be written (Host.replay).
   */
  | { type: "replay"; id: number; texts: Record<string, string>; rebuild: boolean }
  /** What git has of the file at path, whose text is text now (Host.gitHeld). */
  | { type: "gitHeld"; id: number; path: string; text: string };

export type RequestType = Request["type"];

export type ToExtension =
  | Request
  /** Open another record in a panel of its own. */
  | { type: "open"; ref: { kind: EmbedView; id: string } }
  /** The app took the stamps of the last write's files: that write is final (Host.confirm). */
  | { type: "confirm" }
  /**
   * Test-only: the view rendered, with its h1's text, how many evidence
   * images loaded, and whether embed.css applied (the header is drawn).
   */
  | { type: "rendered"; heading: string; images: number; styled: boolean }
  /** Test-only: the outcome of a test-apply. */
  | { type: "applied"; outcome: string };

// ---------------------------------------------------------------------
// Extension → webview.

export type Reply =
  | { type: "reply"; id: number; ok: true; value: unknown }
  | { type: "reply"; id: number; ok: false; error: string; name: string };

export type FromExtension =
  | Reply
  /** The project changed (a file, or a buffer typed in): check it again. */
  | { type: "reload" }
  /** Test-only: apply these ops through the app's state, as a form's Save would. */
  | { type: "test-apply"; ops: Record<string, unknown>[] };

/** The text of each file the webview wrote, as the editor now holds it. */
export type WriteResult = Record<string, string>;

/** What readAll answers: the files, the content directory, and the evidence blobs read only in part. */
export interface ReadAllResult {
  files: Record<string, string>;
  content: string;
  heads: string[];
}

// ---------------------------------------------------------------------
// The guards.

/** A guard's verdict: the message, typed, or why it was refused. */
export type Checked<T> = { ok: true; value: T } | { ok: false; error: string };

const refuse = (error: string): { ok: false; error: string } => ({ ok: false, error });

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v) && !ArrayBuffer.isView(v);
}

function isId(v: unknown): v is number {
  return typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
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

const GIT_HELD: ReadonlySet<unknown> = new Set<GitHeld>(["saved", "changed", "untracked", "unknown"]);
const isGitHeld = (v: unknown): v is GitHeld => GIT_HELD.has(v);

/** isFiles reports whether v is project-relative paths to text. */
function isFiles(v: unknown): v is Record<string, string> {
  return isObject(v) && Object.entries(v).every(([k, t]) => isPath(k) && typeof t === "string");
}

function isRef(v: unknown): v is { kind: EmbedView; id: string } {
  return isObject(v) && (v["kind"] === "ruling" || v["kind"] === "pass") && typeof v["id"] === "string" && v["id"] !== "";
}

/** coreFilesTooBig reports whether a core call's files hold more than MAX_CORE_CHARS of text together. */
function coreFilesTooBig(files: Record<string, string>): boolean {
  let n = 0;
  for (const [k, t] of Object.entries(files)) {
    n += k.length + t.length;
    if (n > MAX_CORE_CHARS) return true;
  }
  return false;
}

/** checkCoreArgs checks a core call's arguments: files for every call but rules, then edit's ops or lint's options. */
function checkCoreArgs(fn: CoreFn, args: unknown[]): string | undefined {
  if (fn !== "rules" && isFiles(args[0]) && coreFilesTooBig(args[0])) return `the files are over ${MAX_CORE_CHARS} characters`;
  switch (fn) {
    case "rules":
      return args.length === 0 ? undefined : "rules takes no arguments";
    case "model":
      return args.length === 1 && isFiles(args[0]) ? undefined : "model takes the project's files";
    case "edit":
      return args.length === 2 && isFiles(args[0]) && Array.isArray(args[1]) && args[1].every(isObject)
        ? undefined
        : "edit takes the project's files and a list of ops";
    case "lint": {
      if (!(args.length === 1 || args.length === 2) || !isFiles(args[0])) return "lint takes the project's files";
      const opts = args[1];
      if (opts === undefined) return undefined;
      if (!isObject(opts) || Object.keys(opts).some((k) => k !== "strict")) return "lint's options may only be strict";
      return opts["strict"] === undefined || typeof opts["strict"] === "boolean" ? undefined : "strict is true or false";
    }
  }
}

function byteLength(s: string): number {
  return new TextEncoder().encode(s).length;
}

/** checkWrite checks a write's changes and base: the same paths, clean, text only, within MAX_WRITE_BYTES. */
function checkWrite(changes: unknown, base: unknown): string | undefined {
  if (!isObject(changes) || !isObject(base)) return "a write carries changes and base";
  const paths = Object.keys(changes);
  if (paths.length === 0) return "a write changes at least one file";
  let bytes = 0;
  for (const path of paths) {
    if (!isPath(path)) return `${JSON.stringify(path)} is not a path inside the project`;
    const text = changes[path];
    if (typeof text !== "string") return `${path}: the panel writes text and deletes nothing`;
    const was = base[path];
    if (!(typeof was === "string" || was === null)) return `${path} has no base`;
    bytes += byteLength(text);
    if (bytes > MAX_WRITE_BYTES) return `the write is over ${MAX_WRITE_BYTES} bytes`;
  }
  if (Object.keys(base).length !== paths.length) return "base names a file the write does not change";
  return undefined;
}

/** checkToExtension reads a message from the webview; the extension acts on nothing else. */
export function checkToExtension(msg: unknown): Checked<ToExtension> {
  if (!isObject(msg) || typeof msg["type"] !== "string") return refuse("not a message");
  const m = msg;
  const pathOf = (key: string) => (isPath(m[key]) ? undefined : `${JSON.stringify(m[key])} is not a path inside the project`);
  const withId = (check?: string): Checked<ToExtension> => {
    if (!isId(m["id"])) return refuse(`${String(m["type"])} has no id`);
    return check === undefined ? { ok: true, value: m as unknown as ToExtension } : refuse(check);
  };
  switch (m["type"]) {
    case "readAll":
      return withId();
    case "read":
    case "readBlob":
    case "stat":
      return withId(pathOf("path"));
    case "readHead": {
      const n = m["n"];
      const bad = typeof n === "number" && Number.isSafeInteger(n) && n >= 0 && n <= MAX_HEAD_BYTES ? undefined : `n is not 0 to ${MAX_HEAD_BYTES}`;
      return withId(pathOf("path") ?? bad);
    }
    case "listDir":
      return withId(pathOf("dir"));
    case "write":
      return withId(checkWrite(m["changes"], m["base"]));
    case "core": {
      const fn = m["fn"];
      if (!(CORE_FNS as readonly unknown[]).includes(fn)) return withId(`core has no call ${JSON.stringify(fn)} here`);
      const args = m["args"];
      return withId(Array.isArray(args) ? checkCoreArgs(fn as CoreFn, args) : "core's args are a list");
    }
    case "edit": {
      const ops = m["ops"];
      return withId(Array.isArray(ops) && ops.every(isObject) ? undefined : "edit takes a list of ops");
    }
    case "replay":
      return withId(!isFiles(m["texts"]) ? "replay takes each file's text" : typeof m["rebuild"] === "boolean" ? undefined : "rebuild is true or false");
    case "gitHeld":
      return withId(pathOf("path") ?? (typeof m["text"] === "string" ? undefined : "gitHeld takes the file's text"));
    case "confirm":
      return { ok: true, value: { type: "confirm" } };
    case "open":
      return isRef(m["ref"]) ? { ok: true, value: m as unknown as ToExtension } : refuse("open names a ruling or a pass");
    case "rendered":
      return typeof m["heading"] === "string" && isId(m["images"]) && typeof m["styled"] === "boolean"
        ? { ok: true, value: m as unknown as ToExtension }
        : refuse("rendered carries a heading and a count");
    case "applied":
      return typeof m["outcome"] === "string" ? { ok: true, value: m as unknown as ToExtension } : refuse("applied carries an outcome");
    default:
      return refuse(`unknown message type ${JSON.stringify(m["type"])}`);
  }
}

/** checkFromExtension reads a message from the extension; the webview acts on nothing else. */
export function checkFromExtension(msg: unknown): Checked<FromExtension> {
  if (!isObject(msg) || typeof msg["type"] !== "string") return refuse("not a message");
  switch (msg["type"]) {
    case "reply": {
      if (!isId(msg["id"]) || typeof msg["ok"] !== "boolean") return refuse("a reply has an id and ok");
      if (!msg["ok"] && !(typeof msg["error"] === "string" && typeof msg["name"] === "string")) return refuse("a failed reply has an error");
      return { ok: true, value: msg as unknown as FromExtension };
    }
    case "reload":
      return { ok: true, value: { type: "reload" } };
    case "test-apply":
      return Array.isArray(msg["ops"]) && msg["ops"].every(isObject)
        ? { ok: true, value: msg as unknown as FromExtension }
        : refuse("test-apply carries ops");
    default:
      return refuse(`unknown message type ${JSON.stringify(msg["type"])}`);
  }
}

/**
 * checkValue checks a successful reply's value against what its request
 * asked for, so a reply to readBlob is bytes and a stat is a stamp.
 */
export function checkValue(type: RequestType, value: unknown): Checked<unknown> {
  const ok = (good: boolean, what: string): Checked<unknown> => (good ? { ok: true, value } : refuse(`${type} did not answer ${what}`));
  switch (type) {
    case "readAll":
      return ok(
        isObject(value) &&
          isFiles(value["files"]) &&
          typeof value["content"] === "string" &&
          Array.isArray(value["heads"]) &&
          value["heads"].every(isPath),
        "the project's files",
      );
    case "read":
    case "readHead":
      return ok(value === null || typeof value === "string", "text");
    case "readBlob":
      return ok(value === null || value instanceof Uint8Array, "bytes");
    case "stat":
      return ok(
        value === null || (isObject(value) && typeof value["mtime"] === "number" && typeof value["size"] === "number"),
        "a stamp",
      );
    case "listDir":
      return ok(Array.isArray(value) && value.every(isPath), "a listing");
    case "write":
      return ok(isFiles(value), "the files written");
    case "core":
      return ok(typeof value === "object" && value !== null, "a result");
    case "edit":
      return ok(isObject(value) && isFiles(value["files"]), "an edit's result");
    case "replay":
      return ok(isObject(value) && isFiles(value["files"]) && (value["unmade"] === null || typeof value["unmade"] === "string"), "the files to write");
    case "gitHeld":
      return ok(isGitHeld(value), "what git has of the file");
  }
}
