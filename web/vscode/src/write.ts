// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The one way the extension writes a project's files: a WorkspaceEdit,
// applied, then each document it edited saved, so nothing reaches the disk
// behind an open buffer. The commands (commands.ts) and the record panel
// (panel.ts) both write through it, and it confines every write to the
// project's records (confine), whoever asked for it.

import { realpath } from "node:fs/promises";
import { dirname, isAbsolute, relative, sep } from "node:path";

import * as vscode from "vscode";

import { checkChanges, CONFIG_FILE, SKIPPED_DIRS } from "../../app/src/host/host.ts";

/** A write was refused, or failed part way; the message says which file and why. */
export class WriteError extends Error {
  override name = "WriteError";
}

/** What a project read holds that confine needs: its content directory and the files read only in part. */
export interface ReadScope {
  content: string;
  heads: ReadonlySet<string>;
}

/**
 * outsideRecords says why path is not a file core.edit writes, or
 * undefined when it is: under the content directory (or gantry.yaml),
 * with no segment that is hidden (.git, .vscode) or skipped.
 */
export function outsideRecords(path: string, content: string): string | undefined {
  const under = content === "." || path === CONFIG_FILE || path.startsWith(`${content}/`);
  if (!under) return `${path} is not under the content directory ${content}`;
  if (path.split("/").some((seg) => seg.startsWith(".") || SKIPPED_DIRS.has(seg))) return `${path} is in a hidden or skipped folder`;
  return undefined;
}

/** within reports whether real is root or under it, compared segment by segment. */
function within(root: string, real: string): boolean {
  const rel = relative(root, real);
  return rel === "" || (!isAbsolute(rel) && rel.split(sep).every((s) => s !== ".."));
}

/**
 * resolvesUnder reports whether file, once every symbolic link on its
 * path is resolved, lies under root's real path; for a file not yet made,
 * its nearest existing folder does. Anything that cannot be resolved is not.
 */
export async function resolvesUnder(root: string, file: string): Promise<boolean> {
  let realRoot: string;
  try {
    realRoot = await realpath(root);
  } catch {
    return false;
  }
  for (let at = file; ; ) {
    try {
      return within(realRoot, await realpath(at));
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== "ENOENT") return false;
      const up = dirname(at);
      if (up === at) return false;
      at = up;
    }
  }
}

/**
 * confine throws WriteError unless every file of files is one Gantry may
 * write in the project at root, as scope (a read of it now) has it:
 * checkChanges lets it through (a clean path, not an evidence file read
 * only in part); it is under the content directory or gantry.yaml and in
 * no hidden or skipped folder; and, on disk, its real path with every
 * symbolic link resolved (its nearest existing folder's, for a new file)
 * is inside root's. So a project whose defects/ is a link elsewhere, say,
 * cannot have a command or the panel write through it.
 */
export async function confine(root: vscode.Uri, files: Readonly<Record<string, string>>, scope: ReadScope): Promise<void> {
  try {
    checkChanges(files, scope.content, scope.heads);
  } catch (err) {
    throw new WriteError(err instanceof Error ? err.message : String(err));
  }
  for (const path of Object.keys(files)) {
    const why = outsideRecords(path, scope.content);
    if (why !== undefined) throw new WriteError(`${why}, so Gantry does not write it.`);
  }
  if (root.scheme !== "file") return;
  for (const path of Object.keys(files)) {
    if (!(await resolvesUnder(root.fsPath, vscode.Uri.joinPath(root, ...path.split("/")).fsPath))) {
      throw new WriteError(`${path} leads outside the project through a symbolic link, so Gantry does not write it.`);
    }
  }
}

/** The text of the document or file at uri now, or undefined when there is neither. */
export async function currentText(uri: vscode.Uri): Promise<string | undefined> {
  const doc = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.toString());
  if (doc) return doc.getText();
  try {
    return new TextDecoder().decode(await vscode.workspace.fs.readFile(uri));
  } catch {
    return undefined;
  }
}

/**
 * writeFiles applies files (project-relative paths under root, to their
 * new text) as one WorkspaceEdit, the full text of each changed file
 * replaced and each new file created then filled (with LF line ends, as
 * the CLI writes it), and saves exactly those documents. before is each
 * file's text as the edit read it (undefined: no such file); a file that
 * holds anything else now stops the write before any of it, so a change
 * made meanwhile is never overwritten; changed says so, of that file.
 * Nothing is written unless confine lets every file through on scope, a
 * read of the project. It throws WriteError.
 */
export async function writeFiles(
  root: vscode.Uri,
  files: Readonly<Record<string, string>>,
  before: ReadonlyMap<string, string | undefined>,
  scope: ReadScope,
  changed: (path: string) => string = (path) => `${path} changed while the preview was open, so nothing was written. Run the command again.`,
): Promise<void> {
  await confine(root, files, scope);
  const edit = new vscode.WorkspaceEdit();
  const uris: vscode.Uri[] = [];
  for (const [path, text] of Object.entries(files)) {
    const uri = vscode.Uri.joinPath(root, ...path.split("/"));
    const now = await currentText(uri);
    const was = before.get(path);
    if (now !== was) throw new WriteError(changed(path));
    if (was === undefined) {
      // A new file is LF whatever files.eol says, as the CLI writes it.
      edit.createFile(uri, { ignoreIfExists: false });
      edit.set(uri, [vscode.TextEdit.setEndOfLine(vscode.EndOfLine.LF), vscode.TextEdit.insert(new vscode.Position(0, 0), text)]);
    } else {
      const doc = await vscode.workspace.openTextDocument(uri);
      edit.replace(uri, new vscode.Range(new vscode.Position(0, 0), doc.lineAt(doc.lineCount - 1).range.end), text);
    }
    uris.push(uri);
  }
  if (!(await vscode.workspace.applyEdit(edit))) throw new WriteError("The editor refused the change, so nothing was written.");
  for (const uri of uris) {
    const doc = await vscode.workspace.openTextDocument(uri);
    if (!(await doc.save())) throw new WriteError(`${vscode.workspace.asRelativePath(uri)} was changed but not saved.`);
  }
}
