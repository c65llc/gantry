// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// CodeLens over the tests that records name. A file is a test file when it
// matches a platform's test globs (the model carries them). Core finds its
// declarations (core.symbols); a lens goes over each one that a ruling's
// assertion names ("guards @ruling:<id>") or that a defect's assertion owe
// names ("closes <D-id>"). Each record is a lens of its own, so clicking
// it opens that record; nothing here reads a test file itself. A record's
// own file gets one lens over its first line: Amend ruling, or Close
// defect while the defect is open.

import * as vscode from "vscode";

import type { Model, TestSymbol } from "@c65llc/gantry-core";

import { platformsFor } from "./glob.ts";
import { OPEN_COMMAND } from "./refs.ts";
import type { Project, Projects } from "./projects.ts";

/** commands.ts's amend and close, which a record file's own lens runs. */
const AMEND_COMMAND = "gantry.amendRuling";
const CLOSE_COMMAND = "gantry.closeDefect";
/** A defect with one of these statuses is done with: it has no close lens. */
const DONE = new Set(["closed", "wontfix"]);

/**
 * recordLens is the lens a record's own file gets, over its first line:
 * "Amend ruling" on a ruling, "Close defect" on an open defect, or
 * undefined for any other file.
 */
export function recordLens(model: Model, rel: string): { title: string; command: string } | undefined {
  if (model.rulings.some((r) => r.file === rel)) return { title: "Amend ruling", command: AMEND_COMMAND };
  const d = model.defects.find((x) => x.file === rel);
  if (d && !DONE.has(d.status)) return { title: "Close defect", command: CLOSE_COMMAND };
  return undefined;
}

/** The assertion kinds that name a test declaration; a gate check names a gate's check. */
const TEST_KINDS = new Set(["ui-test", "unit-test", "geometry-fn"]);

/** One record a declaration is named by: what its lens says, and the record's file. */
export interface LensPart {
  title: string;
  /** Project-relative path of the record's file. */
  file: string;
}

/** The lens parts over one declaration, rulings first, then defects. */
export interface LensSpec {
  /** The declaration's 0-based line. */
  line: number;
  parts: LensPart[];
}

/** names reports whether an assertion ref names the declaration s: its full scoped name, or its bare name. */
export function names(ref: string, s: TestSymbol): boolean {
  return ref === s.name || ref === s.bare;
}

interface Named {
  ref: string;
  platform: string;
  part: LensPart;
}

/**
 * lensSpecs says which declarations of a file records name. platforms are
 * the platforms whose globs match the file; symbols are its declarations.
 * An assertion counts when its platform is one of those and its ref names
 * the declaration (see names). A record that names a declaration twice, a
 * ruling in its own assertions and again in an amendment's, is one part.
 */
export function lensSpecs(model: Model, platforms: readonly string[], symbols: readonly TestSymbol[]): LensSpec[] {
  const rulings: Named[] = [];
  for (const r of model.rulings) {
    const all = [...r.assertions, ...r.amendments.flatMap((a) => a.assertions)];
    for (const a of all) {
      if (TEST_KINDS.has(a.kind)) rulings.push({ ref: a.ref, platform: a.platform, part: { title: `guards @ruling:${r.id}`, file: r.file } });
    }
  }
  const defects: Named[] = [];
  for (const d of model.defects) {
    for (const o of d.owes) {
      const a = o.assertion;
      if (o.kind === "assertion" && a && TEST_KINDS.has(a.kind)) {
        defects.push({ ref: a.ref, platform: a.platform, part: { title: `closes ${d.id}`, file: d.file } });
      }
    }
  }
  const out: LensSpec[] = [];
  for (const s of symbols) {
    const parts: LensPart[] = [];
    for (const n of [...rulings, ...defects]) {
      if (!platforms.includes(n.platform) || !names(n.ref, s)) continue;
      if (!parts.some((p) => p.title === n.part.title)) parts.push(n.part);
    }
    if (parts.length > 0) out.push({ line: s.line, parts });
  }
  return out;
}

class LensProvider implements vscode.CodeLensProvider, vscode.Disposable {
  private readonly changed = new vscode.EventEmitter<void>();
  readonly onDidChangeCodeLenses = this.changed.event;
  private readonly projects: Projects;
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** The declarations of each document version: core is asked once per version, not once per request. */
  private readonly symbolsOf = new Map<string, { version: number; platform: string; symbols: Promise<TestSymbol[]> }>();
  private readonly debounceMs: () => number;

  constructor(projects: Projects, debounceMs: () => number) {
    this.projects = projects;
    this.debounceMs = debounceMs;
  }

  /** refresh tells the editor, debounced, that its lenses may have changed. */
  refresh(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = undefined;
      this.changed.fire();
    }, this.debounceMs());
  }

  dispose(): void {
    clearTimeout(this.timer);
    this.changed.dispose();
  }

  async provideCodeLenses(doc: vscode.TextDocument): Promise<vscode.CodeLens[]> {
    if (doc.uri.scheme !== "file") return [];
    try {
      for (const project of this.projects.projectsFor(doc.uri)) {
        const lenses = await this.lensesIn(project, doc);
        if (lenses) return lenses;
      }
    } catch {
      // A model or symbols call that failed gives no lenses; the next change asks again.
    }
    return [];
  }

  private symbols(project: Project, doc: vscode.TextDocument, platform: string): Promise<TestSymbol[]> {
    const id = doc.uri.toString();
    const hit = this.symbolsOf.get(id);
    if (hit && hit.version === doc.version && hit.platform === platform) return hit.symbols;
    const symbols = project.core.symbols(this.projects.relativePath(project, doc.uri), doc.getText(), platform);
    this.symbolsOf.set(id, { version: doc.version, platform, symbols });
    // A failed call is not kept.
    symbols.catch(() => {
      if (this.symbolsOf.get(id)?.symbols === symbols) this.symbolsOf.delete(id);
    });
    return symbols;
  }

  forget(doc: vscode.TextDocument): void {
    this.symbolsOf.delete(doc.uri.toString());
  }

  /** lensesIn is doc's lenses as project reads it, or undefined when no platform of the project's claims the file. */
  private async lensesIn(project: Project, doc: vscode.TextDocument): Promise<vscode.CodeLens[] | undefined> {
    const model = await this.projects.model(project);
    const rel = this.projects.relativePath(project, doc.uri);
    const record = recordLens(model, rel);
    if (record) {
      return [new vscode.CodeLens(new vscode.Range(0, 0, 0, 0), { ...record, arguments: [doc.uri.toString()] })];
    }
    const platforms = platformsFor(model.config, rel);
    const first = platforms[0];
    if (first === undefined) return undefined;
    const symbols = await this.symbols(project, doc, first);
    const out: vscode.CodeLens[] = [];
    for (const spec of lensSpecs(model, platforms, symbols)) {
      const range = new vscode.Range(spec.line, 0, spec.line, 0);
      for (const part of spec.parts) {
        const target = vscode.Uri.joinPath(project.root, ...part.file.split("/"));
        out.push(new vscode.CodeLens(range, { title: part.title, command: OPEN_COMMAND, arguments: [target.toString()] }));
      }
    }
    return out;
  }
}

/** The documents that get lenses: files of any language; the globs say which. */
const SELECTOR: vscode.DocumentSelector = [{ scheme: "file" }];

/**
 * registerLens registers the lens provider and refreshes it, debounced,
 * when a project's model changes and when a document does. The commands
 * its lenses run are registerRefs's.
 */
export function registerLens(projects: Projects, debounceMs: () => number): vscode.Disposable {
  const provider = new LensProvider(projects, debounceMs);
  const refresh = () => provider.refresh();
  return vscode.Disposable.from(
    provider,
    vscode.languages.registerCodeLensProvider(SELECTOR, provider),
    projects.onDidInvalidate(refresh),
    projects.onDidChange(refresh),
    // Only documents the editor shows as files or buffers: not the output panel's or the settings'.
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.document.uri.scheme === "file" || e.document.uri.scheme === "untitled") refresh();
    }),
    vscode.workspace.onDidCloseTextDocument((doc) => provider.forget(doc)),
  );
}
