// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The preview of an edit: each changed file as the edit would leave it, a
// virtual document under the gantry-preview: scheme, shown as a diff
// against the file as the editor holds it now (its buffer, if open), or
// against an empty document for a file the edit creates.

import * as vscode from "vscode";

/** The scheme of the preview's virtual documents. */
export const PREVIEW_SCHEME = "gantry-preview";

/** One file of an edit: where it is, its text before (undefined: it is new), and after. */
export interface PreviewFile {
  path: string;
  uri: vscode.Uri;
  before: string | undefined;
  after: string;
}

/** The preview's virtual documents, by URI. */
export class Previews implements vscode.TextDocumentContentProvider, vscode.Disposable {
  private readonly texts = new Map<string, string>();
  private n = 0;
  private readonly registration = vscode.workspace.registerTextDocumentContentProvider(PREVIEW_SCHEME, this);

  dispose(): void {
    this.registration.dispose();
    this.texts.clear();
  }

  provideTextDocumentContent(uri: vscode.Uri): string {
    return this.texts.get(uri.toString()) ?? "";
  }

  private add(path: string, text: string): vscode.Uri {
    const uri = vscode.Uri.from({ scheme: PREVIEW_SCHEME, path: `/${path}`, query: String(++this.n) });
    this.texts.set(uri.toString(), text);
    return uri;
  }

  /**
   * show opens a diff of each file, in a tab of its own (none replaces
   * another), and returns the virtual documents it made. shown has each
   * one as soon as it is made, so a caller's finally can forget them even
   * when show fails part way.
   */
  async show(files: readonly PreviewFile[], shown: vscode.Uri[]): Promise<void> {
    for (const f of [...files].sort((a, b) => a.path.localeCompare(b.path))) {
      const after = this.add(f.path, f.after);
      shown.push(after);
      let left = f.uri;
      if (f.before === undefined) {
        left = this.add(f.path, "");
        shown.push(left);
      }
      await vscode.commands.executeCommand("vscode.diff", left, after, `${f.path} (Gantry preview)`, { preview: false });
    }
  }

  /** forget drops uris and closes every tab still showing one. */
  async forget(uris: readonly vscode.Uri[]): Promise<void> {
    const keys = new Set(uris.map((u) => u.toString()));
    for (const k of keys) this.texts.delete(k);
    const tabs = vscode.window.tabGroups.all
      .flatMap((g) => g.tabs)
      .filter((t) => t.input instanceof vscode.TabInputTextDiff && keys.has(t.input.modified.toString()));
    if (tabs.length > 0) await vscode.window.tabGroups.close(tabs);
  }
}
