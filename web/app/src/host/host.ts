// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A Host is where a project's files live. Everything in the app that reads
// or writes a file goes through one, so other shells (a desktop app, VS
// Code) can supply their own. Three ship here: fsaccess (a folder opened
// with the File System Access API, read and write), readonly (a folder
// picked or dropped where that API is missing; edits collect as downloads)
// and memory (tests and the bundled example); vscode (VS Code's panel) and
// tauri (the desktop app) are the shells' own.

import type { GitHeld } from "./history-port.ts";
import type { Texts } from "../undo-steps.ts";
import type { CaptureInput, CaptureOptions, CaptureResult, EditOp, EditResult, Files, GantryCore } from "@c65llc/gantry-core";

// selectFiles, the two-step read every host shares, lives in core so the
// VS Code extension reads a project exactly as the app does.
export {
  CONFIG_FILE,
  HEAD_BYTES,
  manifestPath,
  selectFiles,
  SKIPPED_DIRS,
  skipped,
  STARBOARD_FILE,
} from "@c65llc/gantry-core";
export type { Files, ScopeFn, Selection, Tree } from "@c65llc/gantry-core";

/** A file's modified time (ms since the epoch, or a host's own counter) and size in bytes. */
export interface Stamp {
  mtime: number;
  size: number;
}

/** What a write is called and which of its files a History keeps: all but the generated pages. */
export interface SaveAbout {
  label: string;
  kept: string[];
}

export interface Host {
  kind: "fsaccess" | "readonly" | "memory" | "vscode" | "tauri";
  /** The project folder's name, shown in the header. */
  name: string;
  /** The content directory as the host last read it; DEFAULT_CONTENT when absent. */
  readonly content?: string;
  /** Whether write changes the files themselves; false collects them for download. */
  canWrite: boolean;
  /**
   * The project's files, read as docs/reference/core.md says (selectFiles):
   * each file core.scope's read names, in full, and the first HEAD_BYTES
   * of each evidence blob its heads names.
   */
  readAll(): Promise<Files>;
  /** The paths listed by the last read, including files read by name only. */
  readonly paths?: readonly string[];
  /** The current file names, without loading contents or collecting stamps. */
  listPaths?(): Promise<string[]>;
  /**
   * One file's text now, or null when it does not exist; absent when the
   * host can only read the whole project (readAll).
   */
  read?(path: string): Promise<string | null>;
  /** The first n bytes of a file, as text, or null when it does not exist. */
  readHead(path: string, n: number): Promise<string | null>;
  /** A file's bytes (an evidence image), or null when it does not exist. */
  readBlob(path: string): Promise<Blob | null>;
  /** The file's stamp now, or null when it does not exist. */
  stat(path: string): Promise<Stamp | null>;
  /**
   * Every file under the directory dir now, at any depth, as project-relative
   * slash paths ([] when there is no such directory); SKIPPED_DIRS are
   * skipped. The app lists the directory a new record's ID is allocated
   * from before it files one, so a record written meanwhile is counted.
   * Absent when the folder cannot change underneath the app (a view-only
   * folder is a snapshot).
   */
  listDir?(dir: string): Promise<string[]>;
  /**
   * Writes each file; a null value deletes it. Deleting anything outside
   * <content>/generated/ is refused with DeletionRefusedError, and nothing
   * of that call is written, unless this host created the file and it still
   * holds what it wrote there (undoing its creation). blobs (base64, by
   * path) are binary files to write as well, which only a host with capture
   * takes: a capture's result. about is for a host that keeps a History.
   */
  write(changes: Record<string, string | null>, blobs?: Record<string, string>, about?: SaveAbout): Promise<void>;
  /**
   * The paths the last readAll gave only in part (the evidence heads),
   * which the app never writes; it stamps them apart, so that a head Git
   * LFS replaced (a pointer pulled) is read again alone; absent when every
   * file is read in full.
   */
  partial?(): ReadonlySet<string>;
  /**
   * The changes not yet on disk, for a host that cannot write (canWrite
   * false): text to write, or null to delete. Absent on a host that writes.
   */
  pending?(): Readonly<Record<string, string | null>>;
  /**
   * core.edit of ops as this host will write its result: on its own read
   * of the project, whatever files are passed, so that write takes only a
   * change core made. Absent on a host that writes whatever it is given.
   */
  edit?(files: Files, ops: EditOp[]): Promise<EditResult>;
  /**
   * What `gantry fmt` (format) or `gantry generate` (generate) would
   * change, as this host will write it: on its own read, as edit is, and
   * kept with the pending edits. Absent on a host that writes whatever it
   * is given (the app runs core itself).
   */
  tidy?(files: Files, kind: Tidy): Promise<Record<string, string | null>>;
  /**
   * replayed of texts, as this host will write it: on its own read, as edit
   * is, and kept with the pending edits. Every text must be one this host
   * has read, written or been given by the app's History for that file, so
   * that a page cannot pass text of its own as an older version. Absent on
   * a host that writes whatever it is given.
   */
  replay?(texts: Texts, rebuild: boolean): Promise<Replayed>;
  /** What git has of the file at path, whose text is text now; absent where there is no git to ask. */
  gitHeld?(path: string, text: string): Promise<GitHeld>;
  /**
   * core.capture of inputs as this host will write its result (on its own
   * read, stamped with the commit it reads), so that write takes its files
   * and blobs. Absent on a host that records no captures: only the desktop
   * app's does.
   */
  capture?(inputs: CaptureInput[], options: CaptureOptions): Promise<CaptureResult>;
  /**
   * Asks the host to have the app check the files on disk (the desktop
   * app emits files-changed); absent where the app checks them itself.
   */
  refresh?(): Promise<void>;
  /**
   * Tells a host that writes only core's results (edit) that the app took
   * the stamps of everything its last write wrote: that write is final.
   * Until then the host keeps it, so Save again after a write whose stat
   * failed may write it again. Absent on a host that writes whatever it
   * is given.
   */
  confirm?(): void;
}

/** An edit computed while another was added, or across a fresh read: its result is dropped, never written. */
export class EditRaceError extends Error {
  override name = "EditRaceError";
  constructor() {
    super("Another edit or a fresh read came while this edit was worked out, so it was dropped. Try again.");
  }
}

/** Where an edit's computation started: PendingEdits.mark. */
export interface EditMark {
  readonly epoch: number;
  readonly seq: number;
}

/**
 * PendingEdits is what a host that writes only core's results (Host.edit)
 * has computed for the app and not yet seen confirmed: every edit result
 * since the last confirmed write or fresh read, laid one over the next in
 * the order core made them. That is exactly what the app's state holds
 * unsaved plus its newest change, so:
 *
 * - each edit is computed from the host's read with these laid over (over),
 *   as the app's files hold them, and a later edit never drops an earlier
 *   one whose write failed;
 * - edits are added one at a time: an edit is taken (add) only if nothing
 *   was added, and no fresh read or confirm came, since its mark, so no
 *   result computed without an earlier one is ever laid over it (a host
 *   runs its edits one at a time, so an honest page never meets this);
 * - a write is taken only when it equals all of them together (matches):
 *   never one of them alone once a later edit is made, so no result is
 *   replayed over a later one;
 * - a write that lands keeps them until confirm, so a Save again after a
 *   failed stat writes the same text again; but only while every file it
 *   wrote, or may have written, holds a text it allows (begin, landed):
 *   once anything else has written one, nothing is taken until a fresh read.
 *   A write is taken as possibly landed before it starts (begin records,
 *   for each file, its text then and the text the write gives it), since a
 *   host writes file by file and one that fails part way leaves some
 *   written; once it lands, only the text it gave is allowed (landed).
 *
 * clear (a fresh read) and confirm forget them.
 */
/** A project command that rewrites files: `gantry fmt` or `gantry generate`. */
export type Tidy = "format" | "generate";

/** tidyChanges is what kind changes in files, by core: a null deletes an obsolete generated page. */
export async function tidyChanges(core: Pick<GantryCore, "format" | "generate">, files: Files, kind: Tidy): Promise<Record<string, string | null>> {
  if (kind === "format") return core.format(files);
  const res = await core.generate(files);
  const out: Record<string, string | null> = { ...res.write };
  for (const path of res.remove) out[path] = null;
  return out;
}

/** What putting older texts back writes, and why the generated pages could not be made again; null when they were, or were not asked for. */
export interface Replayed {
  files: Record<string, string | null>;
  unmade: string | null;
}

/**
 * replayed is what putting texts back in files writes: texts, and, when
 * rebuild, the generated pages the files then make, by core, and without
 * those that makes obsolete: one obsolete before is not deleted. When core
 * cannot make them, the pages under content are left as they are, whatever
 * texts has of them, and unmade says why.
 */
export async function replayed(core: Pick<GantryCore, "generate">, files: Files, texts: Texts, rebuild: boolean, content: string): Promise<Replayed> {
  if (!rebuild) return { files: { ...texts }, unmade: null };
  const next = Object.fromEntries(Object.entries({ ...files, ...texts }).filter((e): e is [string, string] => e[1] !== null));
  try {
    // Not a generate edit, which makes no page of a project with load errors, and does not say so.
    const { write, remove } = await core.generate(next);
    // Of files with load errors core can't say what was obsolete, so nothing is taken to be new.
    const before = remove.length === 0 ? [] : await core.generate(files).then((r) => r.remove, () => remove);
    return { files: { ...texts, ...write, ...Object.fromEntries(remove.filter((p) => !before.includes(p)).map((p) => [p, null])) }, unmade: null };
  } catch (error) {
    const pages = generatedDir(content);
    return { files: Object.fromEntries(Object.entries(texts).filter(([path]) => !path.startsWith(pages))), unmade: error instanceof Error && error.message ? error.message : String(error) };
  }
}

/** The most texts of one file KnownTexts keeps; the oldest is forgotten past it. */
const MAX_KNOWN = 200;

/** KnownTexts is the texts a host has seen of each file, which undo, redo and a restore may put back. */
export class KnownTexts {
  readonly #texts = new Map<string, Set<string>>();

  /** saw notes texts: a read, a result of core's, a version from the app's History. */
  saw(texts: Texts): void {
    for (const [path, text] of Object.entries(texts)) {
      if (text === null) continue;
      const known = this.#texts.get(path) ?? new Set<string>();
      this.#texts.set(path, known);
      // Seen again, it is the newest.
      known.delete(text);
      known.add(text);
      const oldest = known.values().next();
      if (known.size > MAX_KNOWN && !oldest.done) known.delete(oldest.value);
    }
  }

  /** unknown is the first path of texts whose text was never seen, or null. A deletion is for the write to refuse. */
  unknown(texts: Texts): string | null {
    return Object.keys(texts).find((path) => typeof texts[path] === "string" && !this.#texts.get(path)?.has(texts[path])) ?? null;
  }
}

/** A replay was asked to put back a text its host has never seen in that file. */
export class UnknownTextError extends Error {
  override name = "UnknownTextError";
  constructor(path: string) {
    super(`Gantry puts back only text ${path} has held, and this is not one it knows, so nothing was written. Reload the project and try again.`);
  }
}

export class PendingEdits {
  private merged: Record<string, string | null> = {};
  private epoch = 0;
  private seq = 0;
  // For each file a write of the pending edits touched, the texts it may
  // hold now: before that write and after it, or after it alone once it
  // landed (null: no file).
  private allowed: Record<string, (string | null)[]> = {};

  /** over is files with every pending change laid over (null deletes). */
  over(files: Readonly<Record<string, string>>): Files {
    const out: Record<string, string | null> = { ...files, ...this.merged };
    return Object.fromEntries(Object.entries(out).filter((e): e is [string, string] => e[1] !== null));
  }

  /** mark is where an edit's computation starts, to hand add. */
  mark(): EditMark {
    return { epoch: this.epoch, seq: this.seq };
  }

  /**
   * add lays an edit result over the pending ones. It throws EditRaceError,
   * dropping the result, when another edit was added, or a clear came,
   * since mark: the result was computed without what is pending now.
   */
  add(changes: Readonly<Record<string, string | null>>, mark: EditMark): void {
    if (mark.epoch !== this.epoch || mark.seq !== this.seq) throw new EditRaceError();
    this.seq++;
    this.merged = { ...this.merged, ...changes };
  }

  /** matches reports whether changes is every pending change, exactly: the same paths, the same text. */
  matches(changes: Readonly<Record<string, string | null>>): boolean {
    const paths = Object.keys(changes);
    return (
      paths.length > 0 &&
      paths.length === Object.keys(this.merged).length &&
      paths.every((p) => Object.hasOwn(this.merged, p) && this.merged[p] === changes[p])
    );
  }

  /**
   * begin is called before a write of changes (the pending edits, which
   * matches has taken), with read giving each file's text now (null: no
   * file). It reports false, and the write must not happen, when a file an
   * earlier write of them touched holds a text that write does not allow:
   * someone else wrote it since. Otherwise it records, for each file, its
   * text now and the text changes gives it, so a write that fails part
   * way is held to either.
   */
  async begin(changes: Readonly<Record<string, string | null>>, read: (path: string) => Promise<string | null>): Promise<boolean> {
    const now: Record<string, string | null> = {};
    for (const path of new Set([...Object.keys(this.allowed), ...Object.keys(changes)])) {
      const text = await read(path);
      const may = this.allowed[path];
      if (may && !may.includes(text)) return false;
      now[path] = text;
    }
    for (const [path, text] of Object.entries(changes)) this.allowed[path] = [now[path] ?? null, text];
    return true;
  }

  /**
   * landed narrows each file of a write that landed to the text it gave
   * it (null: deleted), or, for a file in saved, the text read straight
   * after the save: a host whose save may change the text (format on
   * save, a final newline) holds a file to either.
   */
  landed(texts: Readonly<Record<string, string | null>>, saved: Readonly<Record<string, string | null>> = {}): void {
    for (const [path, text] of Object.entries(texts)) {
      this.allowed[path] = Object.hasOwn(saved, path) && saved[path] !== text ? [text, saved[path] ?? null] : [text];
    }
  }

  /** empty reports whether nothing is pending. */
  get empty(): boolean {
    return Object.keys(this.merged).length === 0;
  }

  /** clear forgets every pending change and landed write (a fresh read, or a confirmed write). */
  clear(): void {
    this.merged = {};
    this.allowed = {};
    this.epoch++;
  }
}

/** The content directory when the folder has not been scoped yet. */
export const DEFAULT_CONTENT = "docs/design";

/** A write tried to delete a file that is not a generated page. */
export class DeletionRefusedError extends Error {
  override name = "DeletionRefusedError";
  readonly path: string;
  constructor(path: string) {
    super(
      `Gantry deletes only generated pages, under the content directory's generated/ folder, and files it made itself; ` +
        `${path} was not deleted. Delete it yourself if you meant to.`,
    );
    this.path = path;
  }
}

/** A path from a host's caller is not a project-relative slash path. */
export class InvalidPathError extends Error {
  override name = "InvalidPathError";
  readonly path: string;
  constructor(path: string) {
    super(`${JSON.stringify(path)} is not a path inside the project; use a relative path written with /.`);
    this.path = path;
  }
}

/** The folder holds no gantry.yaml. */
export class NoProjectError extends Error {
  override name = "NoProjectError";
  constructor(folder: string) {
    super(
      `${folder} has no gantry.yaml, so it is not a Gantry project. ` +
        `Choose the folder that holds gantry.yaml, or run \`gantry init\` in it first.`,
    );
  }
}

/** checkPath throws InvalidPathError unless path is a clean project-relative slash path. */
export function checkPath(path: string): void {
  const parts = path.split("/");
  if (path === "" || path.includes("\\") || parts.some((p) => p === "" || p === "." || p === "..")) {
    throw new InvalidPathError(path);
  }
}

/** generatedDir is the folder of generated pages under content, with a trailing slash. */
export function generatedDir(content: string): string {
  return content === "." ? "generated/" : `${content}/generated/`;
}

/** A write named a file the host read only in part (an evidence blob's head), which would truncate it. */
export class PartialWriteError extends Error {
  override name = "PartialWriteError";
  readonly path: string;
  constructor(path: string) {
    super(`${path} is an evidence file Gantry read only the start of, so it cannot be written here.`);
    this.path = path;
  }
}

/**
 * VENDOR_DIR holds the vendored copy of the base gantry.yaml extends
 * (`gantry extends vendor` writes .gantry/base/<name>/), which the core
 * reads the base's rulings from. The app never writes there.
 */
export const VENDOR_DIR = ".gantry/base";

/** A write named a file in the vendored copy of a base, which only `gantry extends vendor` writes. */
export class VendoredBaseError extends Error {
  override name = "VendoredBaseError";
  readonly path: string;
  constructor(path: string) {
    super(
      `${path} is in the vendored copy of the base (${VENDOR_DIR}/), which \`gantry extends vendor\` writes; ` +
        `Gantry does not edit it. Change the base in its own repository instead.`,
    );
    this.path = path;
  }
}

/** inVendorDir reports whether path is in the vendored base copy (VENDOR_DIR), compared as the file systems the apps run on would: case aside. */
export function inVendorDir(path: string): boolean {
  return path.toLowerCase().startsWith(`${VENDOR_DIR}/`);
}

/**
 * checkChanges validates a write before any of it happens: every path is
 * clean, none is a file the host read only in part (partial: the evidence
 * heads) or a file of the vendored copy of a base (VendoredBaseError), and
 * only files under <content>/generated/ and those the host made itself
 * (isOwn) are deleted.
 */
export function checkChanges(
  changes: Record<string, string | null>,
  content: string,
  partial: ReadonlySet<string> = new Set(),
  isOwn: (path: string) => boolean = () => false,
): void {
  const generated = generatedDir(content);
  for (const [path, value] of Object.entries(changes)) {
    checkPath(path);
    if (inVendorDir(path)) throw new VendoredBaseError(path);
    if (partial.has(path)) throw new PartialWriteError(path);
    if (value === null && !path.startsWith(generated) && !isOwn(path)) throw new DeletionRefusedError(path);
  }
}

/** byteLength is the UTF-8 size of text, as a file holding it would have. */
export function byteLength(text: string): number {
  return new TextEncoder().encode(text).length;
}

