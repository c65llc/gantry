// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A WorkspaceHost reads one Gantry project through vscode.workspace.fs,
// with the editor's unsaved buffers laid over the files on disk, so lint
// sees what the user sees. It reads as the web app's hosts do: core's
// selectFiles, the two-step scope of docs/reference/core.md, skipping .git
// and node_modules.

import * as vscode from "vscode";

import { selectFiles, SKIPPED_DIRS } from "@c65llc/gantry-core";
import type { ScopeFn, Selection, Tree } from "@c65llc/gantry-core";

const decoder = new TextDecoder();

export class WorkspaceHost {
  /** The unsaved text of each open, dirty buffer, by project-relative path. */
  private readonly buffers = new Map<string, string>();

  /** The folder holding gantry.yaml. */
  readonly root: vscode.Uri;
  private readonly scope: ScopeFn;

  /** root is the folder holding gantry.yaml; scope is its core's scope. */
  constructor(root: vscode.Uri, scope: ScopeFn) {
    this.root = root;
    this.scope = scope;
  }

  /**
   * overlay sets the unsaved text of the buffer at path, project-relative,
   * which readAll then reads instead of the file; null clears it, so the
   * file on disk is read again.
   */
  overlay(path: string, text: string | null): void {
    if (text === null) this.buffers.delete(path);
    else this.buffers.set(path, text);
  }

  /** The paths with an unsaved buffer laid over them. */
  overlaid(): string[] {
    return [...this.buffers.keys()].sort();
  }

  /**
   * readAll reads the project: each file core.scope's read names, in full
   * (a buffer's text where one is laid over it), and the first HEAD_BYTES
   * of each evidence blob its heads names.
   */
  readAll(): Promise<Selection> {
    return selectFiles(this.tree(), this.scope);
  }

  private tree(): Tree {
    const uri = (path: string) => vscode.Uri.joinPath(this.root, ...path.split("/"));
    const bytes = (path: string) => vscode.workspace.fs.readFile(uri(path));
    return {
      list: async () => {
        const out = new Set<string>();
        const ignoreLinks = new Set<string>();
        await walk(this.root, "", out, ignoreLinks);
        // A buffer whose file is not on disk (deleted under it) is still the project's.
        for (const path of this.buffers.keys()) if (!ignoreLinks.has(path)) out.add(path);
        return [...out].sort();
      },
      read: async (path) => this.buffers.get(path) ?? decoder.decode(await bytes(path)),
      readHead: async (path, n) => decoder.decode((await bytes(path)).subarray(0, n)),
      // An unsaved buffer first, as read does: the disk may hold an older text, or none.
      readCapped: async (path, n) => this.buffers.get(path)?.slice(0, n) ?? decoder.decode((await bytes(path)).subarray(0, n)),
    };
  }
}

/**
 * walk adds every file under dir to out as a slash path after prefix. It
 * does not descend into SKIPPED_DIRS or follow a symbolic link to a
 * folder, which could loop. A symlinked .gitignore is never a rule source,
 * even when its buffer is open.
 */
export async function walk(dir: vscode.Uri, prefix: string, out: Set<string>, ignoreLinks?: Set<string>): Promise<void> {
  const entries = await vscode.workspace.fs.readDirectory(dir);
  await Promise.all(
    entries.map(async ([name, type]) => {
      const path = prefix + name;
      if (type & vscode.FileType.SymbolicLink) {
        if (name === ".gitignore") {
          ignoreLinks?.add(path);
          return;
        }
        if (type & vscode.FileType.Directory) return;
      }
      if (type & vscode.FileType.Directory) {
        if (!SKIPPED_DIRS.has(name)) await walk(vscode.Uri.joinPath(dir, name), `${path}/`, out, ignoreLinks);
      } else if (type & vscode.FileType.File) {
        out.add(path);
      }
    }),
  );
}
