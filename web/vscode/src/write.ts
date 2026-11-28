// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The one way the extension writes a project's files: a WorkspaceEdit,
// applied, then each document it edited saved, so nothing reaches the disk
// behind an open buffer. The commands (commands.ts) and the record panel
// (panel.ts) both write through it.

import * as vscode from "vscode";

/** A write was refused, or failed part way; the message says which file and why. */
export class WriteError extends Error {
  override name = "WriteError";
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
 * made meanwhile is never overwritten; changed says so, of that file. It
 * throws WriteError.
 */
export async function writeFiles(
  root: vscode.Uri,
  files: Readonly<Record<string, string>>,
  before: ReadonlyMap<string, string | undefined>,
  changed: (path: string) => string = (path) => `${path} changed while the preview was open, so nothing was written. Run the command again.`,
): Promise<void> {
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
