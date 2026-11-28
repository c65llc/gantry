// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A Host is where a project's files live. Everything in the app that reads
// or writes a file goes through one, so other shells (a desktop app, VS
// Code) can supply their own. Three ship here: fsaccess (a folder opened
// with the File System Access API, read and write), readonly (a folder
// picked or dropped where that API is missing; edits collect as downloads)
// and memory (tests and the bundled example).

import type { Files, ScopeResult } from "@c65llc/gantry-core";

export type { Files };

/** A file's modified time (ms since the epoch, or a host's own counter) and size in bytes. */
export interface Stamp {
  mtime: number;
  size: number;
}

export interface Host {
  kind: "fsaccess" | "readonly" | "memory";
  /** The project folder's name, shown in the header. */
  name: string;
  /** Whether write changes the files themselves; false collects them for download. */
  canWrite: boolean;
  /**
   * The project's files, read as docs/reference/core.md says (selectFiles):
   * each file core.scope's read names, in full, and the first HEAD_BYTES
   * of each evidence blob its heads names.
   */
  readAll(): Promise<Files>;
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
   * of that call is written.
   */
  write(changes: Record<string, string | null>): Promise<void>;
  /**
   * The paths the last readAll gave only in part (the evidence heads),
   * which the app never writes and so need no stamp; absent when every
   * file is read in full.
   */
  partial?(): ReadonlySet<string>;
  /**
   * The changes not yet on disk, for a host that cannot write (canWrite
   * false): text to write, or null to delete. Absent on a host that writes.
   */
  pending?(): Readonly<Record<string, string | null>>;
}

/** Asks core which of a folder's files the project uses (GantryCore.scope). */
export type ScopeFn = (files: Files) => Promise<ScopeResult>;

/** The content directory when the folder has not been scoped yet. */
export const DEFAULT_CONTENT = "docs/design";

export const CONFIG_FILE = "gantry.yaml";

/** Read in full in the first listing, beside CONFIG_FILE, when present: core.scope reads its screens registry from it. */
export const STARBOARD_FILE = "starboard.yaml";

/** How much of each evidence blob is read: enough to tell a Git LFS pointer from the image. */
export const HEAD_BYTES = 1024;

/** manifestPath is the evidence manifest of the content directory content. */
export function manifestPath(content: string): string {
  return content === "." ? "evidence/manifest.yaml" : `${content}/evidence/manifest.yaml`;
}

/** A write tried to delete a file that is not a generated page. */
export class DeletionRefusedError extends Error {
  override name = "DeletionRefusedError";
  readonly path: string;
  constructor(path: string) {
    super(
      `Gantry deletes only generated pages, under the content directory's generated/ folder; ` +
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
function generatedDir(content: string): string {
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
 * checkChanges validates a write before any of it happens: every path is
 * clean, none is a file the host read only in part (partial: the evidence
 * heads), and only files under <content>/generated/ are deleted.
 */
export function checkChanges(
  changes: Record<string, string | null>,
  content: string,
  partial: ReadonlySet<string> = new Set(),
): void {
  const generated = generatedDir(content);
  for (const [path, value] of Object.entries(changes)) {
    checkPath(path);
    if (partial.has(path)) throw new PartialWriteError(path);
    if (value === null && !path.startsWith(generated)) throw new DeletionRefusedError(path);
  }
}

/** byteLength is the UTF-8 size of text, as a file holding it would have. */
export function byteLength(text: string): number {
  return new TextEncoder().encode(text).length;
}

/** A project folder as selectFiles reads it. */
export interface Tree {
  /** Every file in the folder as a project-relative slash path, skipping SKIPPED_DIRS. */
  list(): Promise<string[]>;
  /** The text of a file list found. */
  read(path: string): Promise<string>;
  /** The first n bytes of a file list found, as text. */
  readHead(path: string, n: number): Promise<string>;
}

/**
 * Folders a listing skips anywhere: version control, and installed
 * packages, which can be most of a JS checkout's files and are never
 * ledger records. A test glob that reaches into node_modules therefore
 * finds nothing in the app, where the CLI would (ruled; the app guide says
 * so).
 */
export const SKIPPED_DIRS: ReadonlySet<string> = new Set([".git", "node_modules"]);

/** skipped reports whether path lies under a SKIPPED_DIRS folder. */
export function skipped(path: string): boolean {
  return path.split("/").slice(0, -1).some((part) => SKIPPED_DIRS.has(part));
}

/** What selectFiles read: the files, the content directory, and the paths read only in part (heads). */
export interface Selection {
  files: Files;
  content: string;
  heads: ReadonlySet<string>;
}

/**
 * selectFiles reads the project out of a folder in the steps
 * docs/reference/core.md gives. It lists the folder, every file as "" but
 * gantry.yaml and starboard.yaml, which it reads, and asks core.scope. When
 * the listing holds <content>/evidence/manifest.yaml it reads that in and
 * asks again, so heads names the evidence blobs. Then it reads each of
 * read in full and the first HEAD_BYTES of each of heads, and only those.
 */
export async function selectFiles(tree: Tree, scope: ScopeFn): Promise<Selection> {
  const listing: Files = {};
  for (const path of await tree.list()) if (!skipped(path)) listing[path] = "";
  // What the listing already holds read, so no file is read twice.
  const known = new Map<string, string>();
  const readIn = async (path: string) => {
    const text = await tree.read(path);
    known.set(path, text);
    listing[path] = text;
  };
  await readIn(CONFIG_FILE);
  if (Object.hasOwn(listing, STARBOARD_FILE)) await readIn(STARBOARD_FILE);

  let scoped = await scope(listing);
  const manifest = manifestPath(scoped.content);
  if (Object.hasOwn(listing, manifest)) {
    await readIn(manifest);
    scoped = await scope(listing);
  }

  const files: Files = {};
  const [full, heads] = await Promise.all([
    Promise.all(scoped.read.map((p) => known.get(p) ?? tree.read(p))),
    Promise.all(scoped.heads.map((p) => tree.readHead(p, HEAD_BYTES))),
  ]);
  scoped.read.forEach((p, i) => {
    files[p] = full[i] ?? "";
  });
  scoped.heads.forEach((p, i) => {
    files[p] = heads[i] ?? "";
  });
  return { files, content: scoped.content, heads: new Set(scoped.heads) };
}
