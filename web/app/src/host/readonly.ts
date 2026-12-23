// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The view-only host, for browsers without the File System Access API
// (Safari, Firefox): a folder picked with <input webkitdirectory> or
// dropped on the page. The browser hands over a snapshot it cannot write
// back, so write collects changes as pending, and downloadPending gives
// them as one file or as a zip of project-relative paths to copy into the
// project.

import { strToU8, zipSync } from "fflate";

import { checkChanges, checkPath, CONFIG_FILE, DEFAULT_CONTENT, NoProjectError, selectFiles, skipped, SKIPPED_DIRS } from "./host.ts";
import type { Files, Host, ScopeFn, Stamp } from "./host.ts";

/** Every zip entry's modified time: 1980-01-01, the earliest a zip can hold. */
const ZIP_MTIME = new Date(1980, 0, 1);

export interface ReadonlyOptions {
  scope: ScopeFn;
}

/** The pending changes as the UI lists them: files to copy in, files to delete. */
export interface PendingSummary {
  changed: string[];
  deleted: string[];
}

/**
 * The file in a changes zip that lists the paths to delete, named so no
 * project file is likely to share it; write refuses that path.
 */
export const DELETED_LIST = ".gantry-deleted.txt";

/** A write named the deletions list's own path, which a download needs for itself. */
export class ReservedPathError extends Error {
  override name = "ReservedPathError";
  readonly path: string;
  constructor(path: string) {
    super(`${path} is the name Gantry gives the list of files to delete in a download, so it cannot be changed here.`);
    this.path = path;
  }
}

export class ReadonlyHost implements Host {
  readonly kind = "readonly";
  readonly canWrite = false;
  readonly name: string;
  paths: readonly string[] = [];
  private content = DEFAULT_CONTENT;
  private heads: ReadonlySet<string> = new Set();
  private readonly files: Map<string, File>;
  private readonly scope: ScopeFn;
  // Changes not yet downloaded: text to write, or null to delete.
  private changes: Record<string, string | null> = {};
  // Changes already downloaded: the user copies them into the project, so
  // the app goes on showing them rather than the folder as first picked.
  private downloaded: Record<string, string | null> = {};
  // The change set downloaded last, kept until the next edit so it can be
  // downloaded again: the browser may have blocked or lost the download.
  private lastDownload: Record<string, string | null> = {};

  constructor(name: string, files: ReadonlyMap<string, File>, scope: ScopeFn) {
    this.name = name;
    this.files = new Map(files);
    this.scope = scope;
  }

  async readAll(): Promise<Files> {
    const file = (path: string) => this.files.get(path) as File;
    const selected = await selectFiles(
      {
        list: () => Promise.resolve([...this.files.keys()]),
        read: (path) => file(path).text(),
        readHead: (path, n) => file(path).slice(0, n).text(),
      },
      this.scope,
    );
    this.content = selected.content;
    this.paths = selected.paths.filter((path) => this.changes[path] !== null &&
      (this.changes[path] !== undefined || this.downloaded[path] !== null));
    this.heads = selected.heads;
    const merged: Files = {};
    for (const [path, text] of Object.entries({ ...selected.files, ...this.downloaded, ...this.changes })) {
      if (text !== null) merged[path] = text;
    }
    return merged;
  }

  async read(path: string): Promise<string | null> {
    checkPath(path);
    const file = this.files.get(path);
    return file ? file.text() : Promise.resolve(null);
  }

  async readHead(path: string, n: number): Promise<string | null> {
    checkPath(path);
    const file = this.files.get(path);
    return file ? file.slice(0, n).text() : Promise.resolve(null);
  }

  async readBlob(path: string): Promise<Blob | null> {
    checkPath(path);
    return Promise.resolve(this.files.get(path) ?? null);
  }

  /** The stamp of the file as picked: pending changes are not on disk. */
  async stat(path: string): Promise<Stamp | null> {
    checkPath(path);
    const file = this.files.get(path);
    return Promise.resolve(file ? { mtime: file.lastModified, size: file.size } : null);
  }

  partial(): ReadonlySet<string> {
    return this.heads;
  }

  pending(): Readonly<Record<string, string | null>> {
    return this.changes;
  }

  async write(changes: Record<string, string | null>): Promise<void> {
    // A file the folder never had is the app's own, and undoing it only stops keeping it.
    checkChanges(changes, this.content, this.heads, (path) => !this.files.has(path));
    if (DELETED_LIST in changes) throw new ReservedPathError(DELETED_LIST);
    if (Object.keys(changes).length > 0) this.lastDownload = {};
    const next = new Map(Object.entries(this.changes));
    for (const [path, text] of Object.entries(changes)) {
      // Deleting a file the project does not hold (one only this session
      // created) just forgets its creation: there is nothing to remove.
      if (text === null && !this.held(path)) next.delete(path);
      else next.set(path, text);
    }
    this.changes = Object.fromEntries(next);
  }

  /** The pending changed and deleted paths, each sorted. */
  summary(): PendingSummary {
    return summarize(this.changes);
  }

  /**
   * Whether nothing is pending but the last download can be had again: it
   * stays so until the next edit (and the host is gone with its project).
   */
  isDownloaded(): boolean {
    return Object.keys(this.changes).length === 0 && Object.keys(this.lastDownload).length > 0;
  }

  /** The changed and deleted paths a download gives now: the pending ones, or else the last download's. */
  downloadSummary(): PendingSummary {
    return summarize(this.toDownload());
  }

  /** What a download gives: the pending changes, or, when none, the last download again. */
  private toDownload(): Record<string, string | null> {
    return Object.keys(this.changes).length > 0 ? this.changes : this.lastDownload;
  }

  /**
   * The project-relative path of the one changed file, when the download is
   * that file alone (one changed, nothing deleted); null when it is a zip.
   * The browser saves the download by its base name, so the UI shows this.
   */
  downloadPath(): string | null {
    const { changed, deleted } = this.downloadSummary();
    return changed.length === 1 && deleted.length === 0 ? (changed[0] as string) : null;
  }

  /**
   * The pending changes: one changed file as itself; otherwise a zip of the
   * changed files at their project-relative paths, plus .gantry-deleted.txt
   * listing the paths to remove when there are any.
   */
  downloadPending(): Blob {
    const changes = this.toDownload();
    const only = this.downloadPath();
    if (only !== null) return new Blob([changes[only] as string], { type: "text/plain" });
    const { changed, deleted } = this.downloadSummary();
    const entries: Record<string, Uint8Array> = {};
    for (const path of changed) entries[path] = strToU8(changes[path] as string);
    if (deleted.length > 0) {
      // One path per line and nothing else, so `xargs rm < .gantry-deleted.txt` works.
      entries[DELETED_LIST] = strToU8(deleted.map((p) => `${p}\n`).join(""));
    }
    // A fixed time on every entry (fflate stamps the current one), so the
    // same changes always make the same bytes.
    const zip = zipSync(entries, { mtime: ZIP_MTIME });
    return new Blob([zip as Uint8Array<ArrayBuffer>], { type: "application/zip" });
  }

  /** The file name downloadPending's blob should be saved as. */
  downloadName(): string {
    const only = this.downloadPath();
    return only !== null ? (only.split("/").pop() as string) : `${this.name}-changes.zip`;
  }

  /**
   * Forgets the pending changes, once they are downloaded; the app goes on
   * showing them, and they stay downloadable again until the next edit.
   */
  clearPending(): void {
    if (Object.keys(this.changes).length === 0) return;
    Object.assign(this.downloaded, this.changes);
    this.lastDownload = this.changes;
    this.changes = {};
  }

  /** Whether the project holds path, as picked or as already downloaded. */
  private held(path: string): boolean {
    const done = this.downloaded[path];
    return done === undefined ? this.files.has(path) : done !== null;
  }
}

/** summarize lists changes' changed and deleted paths, each sorted. */
function summarize(changes: Record<string, string | null>): PendingSummary {
  const entries = Object.entries(changes).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  return {
    changed: entries.filter(([, t]) => t !== null).map(([p]) => p),
    deleted: entries.filter(([, t]) => t === null).map(([p]) => p),
  };
}

/** Two gantry.yaml files sit equally near the top of what was chosen, so which is the project is unclear. */
export class AmbiguousProjectError extends Error {
  override name = "AmbiguousProjectError";
  constructor(folder: string, configs: string[]) {
    super(
      `${folder} holds more than one project at the same depth (${configs.join(", ")}). ` +
        `Choose the folder of the one you mean.`,
    );
  }
}

/**
 * locate finds the project among the paths below what the user chose: the
 * folder of the shallowest gantry.yaml (outside SKIPPED_DIRS; two at that
 * depth are refused, AmbiguousProjectError). Its files, but those under
 * SKIPPED_DIRS (a picked folder hands over everything, node_modules
 * included), are keyed by project-relative path, and the host is named
 * after that folder.
 */
function locate(chosen: string, all: Map<string, File>, scope: ScopeFn): ReadonlyHost {
  const depth = (p: string) => p.split("/").length;
  const configs = [...all.keys()]
    .filter((p) => (p === CONFIG_FILE || p.endsWith(`/${CONFIG_FILE}`)) && !skipped(p))
    .sort((a, b) => depth(a) - depth(b) || (a < b ? -1 : a > b ? 1 : 0));
  const config = configs[0];
  if (config === undefined) throw new NoProjectError(chosen);
  const tied = configs.filter((p) => depth(p) === depth(config));
  if (tied.length > 1) throw new AmbiguousProjectError(chosen, tied);
  const dir = config.slice(0, -CONFIG_FILE.length); // "" or "sub/"
  const files = new Map<string, File>();
  for (const [path, file] of all) {
    if (!path.startsWith(dir)) continue;
    const rel = path.slice(dir.length);
    if (!skipped(rel)) files.set(rel, file);
  }
  const name = dir === "" ? chosen : (dir.slice(0, -1).split("/").pop() as string);
  return new ReadonlyHost(name, files, scope);
}

/**
 * fromDirectoryInput opens the files an <input type="file" webkitdirectory>
 * gave. Each File's webkitRelativePath starts with the chosen folder's name.
 */
export function fromDirectoryInput(list: FileList | File[], opts: ReadonlyOptions): Promise<ReadonlyHost> {
  const all = new Map<string, File>();
  let chosen = "";
  for (const file of Array.from(list)) {
    const [top = "", ...rest] = file.webkitRelativePath.split("/");
    chosen ||= top;
    all.set(rest.join("/"), file);
  }
  return Promise.resolve().then(() => locate(chosen || "The folder", all, opts.scope));
}

/** A FileSystemEntry as webkitGetAsEntry gives it, as far as fromDrop uses it. */
export interface DropEntry {
  isFile: boolean;
  isDirectory: boolean;
  name: string;
  file?: (ok: (file: File) => void, fail?: (err: unknown) => void) => void;
  createReader?: () => {
    readEntries(ok: (entries: DropEntry[]) => void, fail?: (err: unknown) => void): void;
  };
}

/** NotAFolderError: what was dropped is not one folder. */
export class NotAFolderError extends Error {
  override name = "NotAFolderError";
  constructor() {
    super("Drop the project folder itself (the one that holds gantry.yaml), not files from inside it.");
  }
}

/** walk reads entry's files into out, as paths starting with prefix, skipping SKIPPED_DIRS. */
async function walk(entry: DropEntry, prefix: string, out: Map<string, File>): Promise<void> {
  const reader = entry.createReader?.();
  if (!reader) return;
  for (;;) {
    // readEntries answers in batches until it answers with none.
    const batch = await new Promise<DropEntry[]>((ok, fail) => reader.readEntries(ok, fail));
    if (batch.length === 0) return;
    for (const child of batch) {
      const path = prefix + child.name;
      if (child.isFile && child.file) {
        const get = child.file;
        out.set(path, await new Promise<File>((ok, fail) => get(ok, fail)));
      } else if (child.isDirectory && !SKIPPED_DIRS.has(child.name)) {
        await walk(child, `${path}/`, out);
      }
    }
  }
}

/** fromDrop opens a folder dropped on the page. */
export async function fromDrop(items: DataTransferItemList, opts: ReadonlyOptions): Promise<ReadonlyHost> {
  const entries: DropEntry[] = [];
  for (const item of Array.from(items)) {
    const entry = item.kind === "file" ? (item.webkitGetAsEntry() as DropEntry | null) : null;
    if (entry) entries.push(entry);
  }
  const [root] = entries;
  if (entries.length !== 1 || !root?.isDirectory) throw new NotAFolderError();
  const all = new Map<string, File>();
  await walk(root, "", all);
  return locate(root.name, all, opts.scope);
}
