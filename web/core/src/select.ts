// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The two-step read docs/reference/core.md gives, for every host: list the
// folder, scope, read the evidence manifest in and scope again, then read
// only what scope names. The web app's hosts and the VS Code extension's
// WorkspaceHost both read a project through selectFiles.

import type { Files, ScopeResult } from "./types.ts";

/** Asks core which of a folder's files the project uses (GantryCore.scope). */
export type ScopeFn = (files: Files) => Promise<ScopeResult>;

export const CONFIG_FILE = "gantry.yaml";

/** Read in full in the first listing, beside CONFIG_FILE, when present: core.scope reads its screens registry from it. */
export const STARBOARD_FILE = "starboard.yaml";

/** Read in full in the first listing, beside CONFIG_FILE, when present: core.scope reads its content directory from it. */
export const AIRFRAME_FILE = "airframe.yaml";
/** AIRFRAME_LOCK is the lock Airframe's build writes at the project root, listing a base design system's token names. */
export const AIRFRAME_LOCK = "airframe.lock.json";

/** The largest Airframe token or component file read; core.Load leaves a larger one out as unreadable. */
export const AIRFRAME_MAX_BYTES = 8 * 1024 * 1024;

/** airframeShaped reports whether path looks like a file the Airframe reader reads: a *.tokens.json, a components/*.yaml, or the root airframe.lock.json. */
export function airframeShaped(path: string): boolean {
  return path === AIRFRAME_LOCK || path.endsWith(".tokens.json") || /(^|\/)components\/[^/]+\.yaml$/.test(path);
}

/** How much of each evidence blob is read: enough to tell a Git LFS pointer from the image. */
export const HEAD_BYTES = 1024;

/** manifestPath is the evidence manifest of the content directory content. */
export function manifestPath(content: string): string {
  return content === "." ? "evidence/manifest.yaml" : `${content}/evidence/manifest.yaml`;
}

/** A project folder as selectFiles reads it. */
export interface Tree {
  /** Every file in the folder as a project-relative slash path, skipping SKIPPED_DIRS. */
  list(): Promise<string[]>;
  /** The text of a file list found. */
  read(path: string): Promise<string>;
  /** The first n bytes of a file list found, as text. */
  readHead(path: string, n: number): Promise<string>;
  /**
   * The first n bytes of a file as a host reads it in full, for a host that
   * lays unsaved text over the disk: that text first, the disk only when
   * there is none. Without it, selectFiles caps Airframe's files with readHead.
   */
  readCapped?(path: string, n: number): Promise<string>;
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
  paths: readonly string[];
}

/**
 * selectFiles reads the project out of a folder in the steps
 * docs/reference/core.md gives. It lists the folder, every file as "" but
 * gantry.yaml, starboard.yaml and airframe.yaml, which it reads, and asks core.scope. When
 * the listing holds an evidence manifest or scope requests ignore files,
 * it reads them and scopes again. Then it reads each of read in full and
 * the first HEAD_BYTES of each of heads, and only those.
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
  for (const name of [STARBOARD_FILE, AIRFRAME_FILE]) if (Object.hasOwn(listing, name)) await readIn(name);

  let scoped = await scope(listing);
  const manifest = manifestPath(scoped.content);
  const scopeInputs = [...(scoped.ignore ?? [])];
  if (Object.hasOwn(listing, manifest)) scopeInputs.push(manifest);
  if (scopeInputs.length > 0) {
    await Promise.all(scopeInputs.map(readIn));
    scoped = await scope(listing);
  }

  const files: Files = {};
  const [full, heads] = await Promise.all([
    Promise.all(scoped.read.map((p) => known.get(p) ?? (airframeShaped(p) ? readCapped(tree, p) : tree.read(p)))),
    Promise.all(scoped.heads.map((p) => tree.readHead(p, HEAD_BYTES))),
  ]);
  scoped.read.forEach((p, i) => {
    files[p] = full[i] ?? "";
  });
  scoped.heads.forEach((p, i) => {
    files[p] = heads[i] ?? "";
  });
  return { files, content: scoped.content, heads: new Set(scoped.heads), paths: Object.keys(listing) };
}

/**
 * readCapped reads an Airframe file, but never more than AIRFRAME_MAX_BYTES + 1
 * bytes: a larger file comes back as that many bytes, which core reports as
 * unreadable (larger than 8 MiB) without the host loading it whole.
 */
async function readCapped(tree: Tree, path: string): Promise<string> {
  return (tree.readCapped ?? tree.readHead).call(tree, path, AIRFRAME_MAX_BYTES + 1);
}
