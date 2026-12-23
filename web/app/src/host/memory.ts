// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// An in-memory host: the tests' project, and "Try the example", which
// opens examples/reference-slice as bundled at build time. Files are held
// as bytes, so an evidence image is a blob like any other file. Each write
// advances a counter that stands in for the modified time, so the app's
// changed-on-disk check works here as on a real folder; put and remove are
// how a test plays an editor changing a file underneath the app, and
// failWrites how it plays a folder refusing a write.

import { checkChanges, checkPath, CONFIG_FILE, DEFAULT_CONTENT, NoProjectError, selectFiles, skipped } from "./host.ts";
import type { Files, Host, ScopeFn, Stamp } from "./host.ts";
import { OwnFiles } from "../undo-steps.ts";

export interface MemoryOptions {
  name: string;
  /** false makes write collect nothing and change nothing, as a view-only host's would (default true). */
  canWrite?: boolean;
  /** Binary files (evidence images) besides the text files, by project-relative path. */
  blobs?: ReadonlyMap<string, Uint8Array>;
  /**
   * When given, readAll reads the project as the folder hosts do, through
   * core.scope (selectFiles), and takes the content directory from it;
   * without it, readAll gives every text file.
   */
  scope?: ScopeFn;
}

interface Entry {
  bytes: Uint8Array;
  mtime: number;
  /** Put as bytes (a blob), not text. */
  binary: boolean;
}

const decoder = new TextDecoder();

export class MemoryHost implements Host {
  readonly kind = "memory";
  readonly name: string;
  readonly canWrite: boolean;
  paths: readonly string[] = [];
  private content = DEFAULT_CONTENT;
  private heads: ReadonlySet<string> = new Set();
  private readonly scope: ScopeFn | undefined;
  private readonly files = new Map<string, Entry>();
  private readonly own = new OwnFiles();
  private clock = 0;
  private refusals: string[] = [];

  constructor(files: Files, opts: MemoryOptions) {
    this.name = opts.name;
    this.canWrite = opts.canWrite ?? true;
    this.scope = opts.scope;
    for (const [path, text] of Object.entries(files)) this.put(path, text);
    for (const [path, bytes] of opts.blobs ?? []) this.put(path, bytes);
  }

  /** readAll is the project; like the folder hosts, it refuses one without gantry.yaml (NoProjectError). */
  async readAll(): Promise<Files> {
    if (!this.files.has(CONFIG_FILE)) throw new NoProjectError(this.name);
    if (!this.scope) {
      this.paths = [...this.files.keys()];
      // Every text file; blobs are left out rather than decoded as text,
      // so core sees what the CLI would without their heads.
      const out: Files = {};
      for (const [path, entry] of this.files) if (!entry.binary) out[path] = decoder.decode(entry.bytes);
      return out;
    }
    const text = (path: string) => decoder.decode(this.entry(path).bytes);
    const selected = await selectFiles(
      {
        list: () => Promise.resolve([...this.files.keys()]),
        read: (path) => Promise.resolve(text(path)),
        readHead: (path, n) => Promise.resolve(decoder.decode(this.entry(path).bytes.slice(0, n))),
      },
      this.scope,
    );
    this.content = selected.content;
    this.paths = selected.paths;
    this.heads = selected.heads;
    return selected.files;
  }

  private entry(path: string): Entry {
    const entry = this.files.get(path);
    if (!entry) throw new Error(`${path} is not in ${this.name}`);
    return entry;
  }

  async read(path: string): Promise<string | null> {
    checkPath(path);
    const entry = this.files.get(path);
    return Promise.resolve(entry ? decoder.decode(entry.bytes) : null);
  }

  async readHead(path: string, n: number): Promise<string | null> {
    checkPath(path);
    const entry = this.files.get(path);
    return Promise.resolve(entry ? decoder.decode(entry.bytes.slice(0, n)) : null);
  }

  async readBlob(path: string): Promise<Blob | null> {
    checkPath(path);
    const entry = this.files.get(path);
    return Promise.resolve(entry ? new Blob([entry.bytes as Uint8Array<ArrayBuffer>]) : null);
  }

  async stat(path: string): Promise<Stamp | null> {
    checkPath(path);
    const entry = this.files.get(path);
    return Promise.resolve(entry ? { mtime: entry.mtime, size: entry.bytes.length } : null);
  }

  partial(): ReadonlySet<string> {
    return this.heads;
  }

  async listDir(dir: string): Promise<string[]> {
    checkPath(dir);
    return Promise.resolve([...this.files.keys()].filter((p) => p.startsWith(`${dir}/`) && !skipped(p)));
  }

  async write(changes: Record<string, string | null>): Promise<void> {
    const refusal = this.refusals.shift();
    if (refusal !== undefined) throw new Error(refusal);
    const was: Record<string, string | null> = {};
    for (const path of Object.keys(changes)) {
      const entry = this.files.get(path);
      was[path] = entry ? decoder.decode(entry.bytes) : null;
    }
    checkChanges(changes, this.content, this.heads, (path) => this.own.made(path, was[path] ?? null));
    if (!this.canWrite) return;
    this.own.wrote(was, changes);
    for (const [path, text] of Object.entries(changes)) {
      if (text === null) this.remove(path);
      else this.put(path, text);
    }
  }

  /** put sets a file, as a write or an outside editor would. */
  put(path: string, data: string | Uint8Array): void {
    checkPath(path);
    const binary = typeof data !== "string";
    const bytes = binary ? new Uint8Array(data) : new TextEncoder().encode(data);
    this.files.set(path, { bytes, mtime: ++this.clock, binary });
  }

  /** failWrites makes each of the next writes throw, with each of reasons in turn, writing nothing. */
  failWrites(...reasons: string[]): void {
    this.refusals.push(...reasons);
  }

  /** remove deletes a file, as an outside editor would. */
  remove(path: string): void {
    this.files.delete(path);
  }
}

/** createMemoryHost holds files in memory. */
export function createMemoryHost(files: Files, opts: MemoryOptions): MemoryHost {
  return new MemoryHost(files, opts);
}
