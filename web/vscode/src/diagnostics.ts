// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Lint as you type. Each project is linted again when one of its files is
// opened, changed (debounced), saved or closed, and when a file in it is
// created, changed or deleted on disk. The findings go to one
// DiagnosticCollection, "gantry", each with its rule as the code and the
// rule's page as the code's target. A project runs one lint at a time; a
// change during a run asks for one more run after it. Lint runs with no
// base, so the history rules are skipped, as in the web app.

import * as vscode from "vscode";

import { skipped } from "@c65llc/gantry-core";
import type { Diagnostic as Finding, LintResult } from "@c65llc/gantry-core";

import type { Project, Projects } from "./projects.ts";

/** How lint severities map to the editor's. */
const SEVERITY: Record<string, vscode.DiagnosticSeverity> = {
  error: vscode.DiagnosticSeverity.Error,
  warn: vscode.DiagnosticSeverity.Warning,
  info: vscode.DiagnosticSeverity.Information,
};

/** A finding with no file is about the project, so it goes on gantry.yaml. */
const PROJECT_FILE = "gantry.yaml";

interface State {
  timer?: ReturnType<typeof setTimeout> | undefined;
  running?: Promise<void> | undefined;
  /** A change arrived during the run, so it runs once more. */
  again: boolean;
  /** The files this project's last run put findings on. */
  published: vscode.Uri[];
  /** The skipped history rules have been logged. */
  toldSkipped: boolean;
}

export interface DiagnosticsOptions {
  /** The wait after the last keystroke before linting, in ms. */
  debounceMs(): number;
  /** Where a lint that failed, and the rules skipped, are reported. */
  log(message: string): void;
}

export class Diagnostics implements vscode.Disposable {
  readonly collection = vscode.languages.createDiagnosticCollection("gantry");
  private readonly state = new Map<Project, State>();
  private readonly subscriptions: vscode.Disposable[] = [];
  private readonly projects: Projects;
  private readonly opts: DiagnosticsOptions;

  constructor(projects: Projects, opts: DiagnosticsOptions) {
    this.projects = projects;
    this.opts = opts;
    const watcher = vscode.workspace.createFileSystemWatcher("**/*");
    const onDisk = (uri: vscode.Uri) => this.schedule(uri, opts.debounceMs());
    this.subscriptions.push(
      this.collection,
      watcher,
      watcher.onDidCreate(onDisk),
      watcher.onDidChange(onDisk),
      watcher.onDidDelete(onDisk),
      vscode.workspace.onDidOpenTextDocument((doc) => this.track(doc, 0)),
      vscode.workspace.onDidChangeTextDocument((e) => this.track(e.document, opts.debounceMs())),
      vscode.workspace.onDidSaveTextDocument((doc) => this.track(doc, 0)),
      vscode.workspace.onDidCloseTextDocument((doc) => this.track(doc, 0, true)),
      projects.onDidChange(() => this.sync()),
    );
    this.sync();
  }

  /** settled resolves once no lint is waiting or running: for tests. */
  async settled(): Promise<void> {
    for (;;) {
      const busy = [...this.state.values()].filter((s) => s.timer !== undefined || s.running !== undefined);
      if (busy.length === 0) return;
      await Promise.all(busy.map((s) => s.running ?? new Promise((r) => setTimeout(r, 10))));
    }
  }

  dispose(): void {
    for (const s of this.state.values()) clearTimeout(s.timer);
    this.state.clear();
    for (const d of this.subscriptions) d.dispose();
  }

  /**
   * sync follows the project list: it drops the findings of a project that
   * is gone, and lints each new one with the open dirty buffers laid over it.
   */
  private sync(): void {
    const live = new Set(this.projects.all());
    for (const [p, s] of this.state) {
      if (live.has(p)) continue;
      clearTimeout(s.timer);
      for (const uri of s.published) this.collection.delete(uri);
      this.state.delete(p);
    }
    for (const p of live) {
      if (this.state.has(p)) continue;
      this.state.set(p, { again: false, published: [], toldSkipped: false });
      for (const doc of vscode.workspace.textDocuments) this.overlay(doc, false);
      this.lintSoon(p, 0);
    }
  }

  /**
   * track lays doc's text over its file while it is dirty (closed: never),
   * and lints its project after delay ms.
   */
  private track(doc: vscode.TextDocument, delay: number, closed = false): void {
    const p = this.overlay(doc, closed);
    if (p) this.lintSoon(p, delay);
  }

  /** overlay sets or clears doc's buffer on its project's host, and returns the project. */
  private overlay(doc: vscode.TextDocument, closed: boolean): Project | undefined {
    if (doc.uri.scheme !== "file") return undefined;
    const p = this.projects.projectFor(doc.uri);
    if (!p) return undefined;
    p.host.overlay(this.projects.relativePath(p, doc.uri), !closed && doc.isDirty ? doc.getText() : null);
    return p;
  }

  /** schedule lints the project of a file that changed on disk, unless it is under .git or node_modules. */
  private schedule(uri: vscode.Uri, delay: number): void {
    const p = this.projects.projectFor(uri);
    if (p && !skipped(this.projects.relativePath(p, uri))) this.lintSoon(p, delay);
  }

  private lintSoon(p: Project, delay: number): void {
    const s = this.state.get(p);
    if (!s) return;
    clearTimeout(s.timer);
    s.timer = setTimeout(() => {
      s.timer = undefined;
      this.run(p, s);
    }, delay);
  }

  private run(p: Project, s: State): void {
    if (s.running) {
      s.again = true;
      return;
    }
    s.running = (async () => {
      do {
        s.again = false;
        await this.lint(p, s);
      } while (s.again && this.state.get(p) === s);
    })().finally(() => {
      s.running = undefined;
    });
  }

  private async lint(p: Project, s: State): Promise<void> {
    let result: LintResult;
    try {
      const { files } = await p.host.readAll();
      result = await p.core.lint(files);
    } catch (err) {
      this.opts.log(`Linting ${p.root.fsPath} failed: ${err instanceof Error ? err.message : String(err)}`);
      return;
    }
    if (this.state.get(p) !== s) return; // the project went away mid-run
    this.publish(p, s, result.diagnostics);
    if (!s.toldSkipped) {
      s.toldSkipped = true;
      const skipped = result.tally.filter((r) => r.rung === "history" && r.skipped !== "").map((r) => r.rule);
      if (skipped.length > 0) {
        this.opts.log(
          `${p.root.fsPath}: skipped (needs git): ${skipped.join(", ")}. These rules compare the project ` +
            "with an earlier version of it; run `gantry lint --base <ref>` in a terminal to run them.",
        );
      }
    }
  }

  private publish(p: Project, s: State, findings: Finding[]): void {
    const byFile = new Map<string, { uri: vscode.Uri; list: vscode.Diagnostic[] }>();
    for (const f of findings) {
      const uri = vscode.Uri.joinPath(p.root, ...(f.file || PROJECT_FILE).split("/"));
      const entry = byFile.get(uri.toString()) ?? { uri, list: [] };
      entry.list.push(toDiagnostic(f, uri));
      byFile.set(uri.toString(), entry);
    }
    for (const uri of s.published) if (!byFile.has(uri.toString())) this.collection.delete(uri);
    for (const { uri, list } of byFile.values()) this.collection.set(uri, list);
    s.published = [...byFile.values()].map((e) => e.uri);
  }
}

/** toDiagnostic is f as the editor shows it on the file at uri. */
export function toDiagnostic(f: Finding, uri: vscode.Uri): vscode.Diagnostic {
  const d = new vscode.Diagnostic(rangeOf(f, uri), f.message, SEVERITY[f.severity] ?? vscode.DiagnosticSeverity.Error);
  d.source = "gantry";
  d.code = f.docs ? { value: f.rule, target: vscode.Uri.parse(f.docs) } : f.rule;
  return d;
}

/**
 * rangeOf is the line f names, from its first non-blank character to its
 * end when the file is open, or the file's first character when f names
 * no line.
 */
function rangeOf(f: Finding, uri: vscode.Uri): vscode.Range {
  if (f.line === undefined || f.line < 1) return new vscode.Range(0, 0, 0, 0);
  const line = f.line - 1;
  const doc = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.toString());
  if (doc && line < doc.lineCount) {
    const l = doc.lineAt(line);
    return new vscode.Range(line, l.firstNonWhitespaceCharacterIndex, line, l.text.length);
  }
  return new vscode.Range(line, 0, line, Number.MAX_SAFE_INTEGER);
}
