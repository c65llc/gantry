// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// File a defect, amend a ruling and close a defect from the editor. Each
// command asks, in quick picks and input boxes, for exactly the fields of
// its core.EditOp (new-defect, amend or close), has core.edit work out the
// change on the project as the editor holds it (unsaved buffers laid over
// the disk), shows that change as a diff with core's findings in the
// changed files, and on Apply writes it as one WorkspaceEdit, then saves
// the documents it edited. Nothing is written to disk behind a buffer.
//
// The ops are built by the web app's own pure helpers (newDefectOp,
// amendOp, oweString, stillOwed), so the editor and the app file the same
// bytes; they hold only type imports, so no Preact comes with them.

import * as vscode from "vscode";

import type { Defect, Diagnostic as Finding, EditOp, EditResult, Model, Ruling } from "@c65llc/gantry-core";

import { amendOp, emptyDraft, localDate, replacesOptions } from "../../app/src/model/amend.ts";
import { ASSERTION_KINDS, DONE, newDefectOp, oweOf, oweString, stillOwed } from "../../app/src/model/defects.ts";
import type { OweKind } from "../../app/src/model/defects.ts";
import { evidencePasses } from "../../app/src/model/evidence.ts";

import type { Project, Projects } from "./projects.ts";

export const NEW_DEFECT_COMMAND = "gantry.newDefect";
export const AMEND_COMMAND = "gantry.amendRuling";
export const CLOSE_COMMAND = "gantry.closeDefect";

/** The scheme of the preview's virtual documents: the files as the edit would leave them. */
export const PREVIEW_SCHEME = "gantry-preview";

/** The findings that refuse a close: the close does not pay what the class owes, or an owe names nothing. */
export const BLOCKING_RULES: ReadonlySet<string> = new Set(["defect-closed-owing", "owes-unresolved"]);

// ---------------------------------------------------------------------
// The questions a command asks, behind an interface the tests script.

/** One choice in a quick pick, carrying the value it stands for. */
export interface Choice<T = string> extends vscode.QuickPickItem {
  value: T;
}

export interface PickOptions {
  title: string;
  placeHolder?: string;
}

export interface InputOptions {
  title: string;
  prompt: string;
  value?: string;
  /** An error message for a value that will not do, or undefined. */
  validate?: (value: string) => string | undefined;
}

/** The editor's dialogs, as the commands use them. */
export interface Ui {
  /** pickOne is the choice picked, or undefined when the pick was dismissed. */
  pickOne<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T> | undefined>;
  /**
   * pickMany is the choices picked, in the order they were picked (items
   * marked picked come first), or undefined when the pick was dismissed.
   */
  pickMany<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T>[] | undefined>;
  input(opts: InputOptions): Promise<string | undefined>;
  /** confirm asks, modally, whether to apply; true is Apply. */
  confirm(message: string, detail: string): Promise<boolean>;
  /** chooseFile asks for one file, starting in dir. */
  chooseFile(dir: vscode.Uri, title: string): Promise<vscode.Uri | undefined>;
  info(message: string): void;
  /** error shows message with actions as buttons, and resolves with the one clicked. */
  error(message: string, ...actions: string[]): Promise<string | undefined>;
}

/** windowUi is the Ui of vscode.window. */
export function windowUi(): Ui {
  return {
    pickOne: async (items, opts) =>
      vscode.window.showQuickPick(items, { title: opts.title, ignoreFocusOut: true, ...(opts.placeHolder ? { placeHolder: opts.placeHolder } : {}) }),
    pickMany: (items, opts) => pickInOrder(items, opts),
    input: async (opts) =>
      vscode.window.showInputBox({
        title: opts.title,
        prompt: opts.prompt,
        ignoreFocusOut: true,
        ...(opts.value !== undefined ? { value: opts.value } : {}),
        ...(opts.validate ? { validateInput: opts.validate } : {}),
      }),
    confirm: async (message, detail) =>
      (await vscode.window.showInformationMessage(message, { modal: true, detail }, "Apply")) === "Apply",
    chooseFile: async (dir, title) =>
      (await vscode.window.showOpenDialog({ defaultUri: dir, canSelectMany: false, canSelectFolders: false, title }))?.[0],
    info: (message) => void vscode.window.showInformationMessage(message),
    error: async (message, ...actions) => vscode.window.showErrorMessage(message, ...actions),
  };
}

/**
 * pickInOrder is a many-pick that keeps the order the choices were
 * checked in, as the web app's form does (a defect's apps are written in
 * the order given); showQuickPick would return them in list order.
 */
function pickInOrder<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T>[] | undefined> {
  return new Promise((resolve) => {
    const qp = vscode.window.createQuickPick<Choice<T>>();
    qp.title = opts.title;
    qp.placeholder = opts.placeHolder;
    qp.canSelectMany = true;
    qp.ignoreFocusOut = true;
    qp.items = items;
    let order = items.filter((i) => i.picked);
    qp.selectedItems = order;
    let done = false;
    qp.onDidChangeSelection((selected) => {
      order = order.filter((i) => selected.includes(i));
      for (const i of selected) if (!order.includes(i)) order.push(i);
    });
    qp.onDidAccept(() => {
      done = true;
      resolve(order);
      qp.hide();
    });
    qp.onDidHide(() => {
      if (!done) resolve(undefined);
      qp.dispose();
    });
    qp.show();
  });
}

// ---------------------------------------------------------------------
// The preview.

/** The preview's virtual documents, by URI. */
class PreviewDocs implements vscode.TextDocumentContentProvider {
  private readonly texts = new Map<string, string>();
  private n = 0;

  /** add holds text as the preview of path and returns its URI. */
  add(path: string, text: string): vscode.Uri {
    const uri = vscode.Uri.from({ scheme: PREVIEW_SCHEME, path: `/${path}`, query: String(++this.n) });
    this.texts.set(uri.toString(), text);
    return uri;
  }

  provideTextDocumentContent(uri: vscode.Uri): string {
    return this.texts.get(uri.toString()) ?? "";
  }

  /** forget drops uris and closes any tab still showing one. */
  async forget(uris: vscode.Uri[]): Promise<void> {
    const keys = new Set(uris.map((u) => u.toString()));
    for (const k of keys) this.texts.delete(k);
    const tabs = vscode.window.tabGroups.all
      .flatMap((g) => g.tabs)
      .filter((t) => t.input instanceof vscode.TabInputTextDiff && keys.has(t.input.modified.toString()));
    if (tabs.length > 0) await vscode.window.tabGroups.close(tabs);
  }
}

/** The project as the edit read it, and what core made of the ops. */
interface Worked {
  project: Project;
  /** The text of each changed file before the edit, as core read it; undefined for a file the edit creates. */
  before: Map<string, string | undefined>;
  result: EditResult;
}

/** describe is the findings in words, one per line, for the confirmation. */
export function describe(findings: readonly Finding[]): string {
  if (findings.length === 0) return "Lint finds nothing in the changed files.";
  const lines = findings.map((f) => `${f.severity} ${f.rule}: ${f.message} (${f.file}${f.line ? `:${f.line}` : ""})`);
  return `Lint in the changed files:\n${lines.join("\n")}`;
}

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

/** The text of the document or file at uri now, or undefined when there is neither. */
async function currentText(uri: vscode.Uri): Promise<string | undefined> {
  const doc = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.toString());
  if (doc) return doc.getText();
  try {
    return new TextDecoder().decode(await vscode.workspace.fs.readFile(uri));
  } catch {
    return undefined;
  }
}

function fileUri(project: Project, path: string): vscode.Uri {
  return vscode.Uri.joinPath(project.root, ...path.split("/"));
}

/** toUri is a command's argument as a URI: a Uri (a context menu's) or a URI string (a hover link's or a lens's). */
export function toUri(arg: unknown): vscode.Uri | undefined {
  if (arg instanceof vscode.Uri) return arg;
  if (typeof arg === "string" && arg !== "") {
    try {
      return vscode.Uri.parse(arg, true);
    } catch {
      return undefined;
    }
  }
  return undefined;
}

// ---------------------------------------------------------------------
// The commands.

export class Commands implements vscode.Disposable {
  /** The dialogs; the integration tests swap in scripted ones. */
  ui: Ui;
  private readonly projects: Projects;
  private readonly previews = new PreviewDocs();
  private readonly registration: vscode.Disposable;

  constructor(projects: Projects, ui: Ui) {
    this.projects = projects;
    this.ui = ui;
    this.registration = vscode.Disposable.from(
      vscode.workspace.registerTextDocumentContentProvider(PREVIEW_SCHEME, this.previews),
      vscode.commands.registerCommand(NEW_DEFECT_COMMAND, (arg: unknown) => this.newDefect(arg)),
      vscode.commands.registerCommand(AMEND_COMMAND, (arg: unknown) => this.amendRuling(arg)),
      vscode.commands.registerCommand(CLOSE_COMMAND, (arg: unknown) => this.closeDefect(arg)),
    );
  }

  dispose(): void {
    this.registration.dispose();
  }

  /**
   * projectOf is the project a command acts in: the one above the file it
   * was given, or the active editor's, or the only one, or the one picked.
   */
  async projectOf(uri: vscode.Uri | undefined): Promise<Project | undefined> {
    const at = uri ?? vscode.window.activeTextEditor?.document.uri;
    const found = at ? this.projects.projectFor(at) : undefined;
    if (found) return found;
    const all = this.projects.all();
    if (all.length <= 1) return all[0];
    const picked = await this.ui.pickOne(
      all.map((p) => ({ label: vscode.workspace.asRelativePath(p.root, true) || p.root.fsPath, value: p })),
      { title: "Gantry project", placeHolder: "Which project?" },
    );
    return picked?.value;
  }

  /** relOf is the project-relative path of uri when project is the one it belongs to, else "". */
  private relOf(project: Project, uri: vscode.Uri | undefined): string {
    if (!uri || this.projects.projectFor(uri) !== project) return "";
    return this.projects.relativePath(project, uri);
  }

  // --- New defect ------------------------------------------------------

  async newDefect(arg?: unknown): Promise<void> {
    const uri = toUri(arg);
    const project = await this.projectOf(uri);
    if (!project) return this.noProject();
    const model = await this.model(project);
    if (!model) return;
    const op = await this.askNewDefect(model, this.relOf(project, uri));
    if (!op) return;
    const done = await this.run(project, [op], "File the defect");
    if (!done) return;
    const id = done.result.created[0] ?? "the defect";
    const file = Object.keys(done.result.files)[0];
    if (file) await vscode.window.showTextDocument(fileUri(project, file), { preview: false });
    this.ui.info(`Filed ${id}.`);
  }

  private async askNewDefect(model: Model, rel: string): Promise<EditOp | undefined> {
    const title = "Gantry: New defect";
    const c = model.config;
    const name = await this.ui.input({
      title,
      prompt: "What is wrong, in one line",
      validate: (v) => (v.trim() === "" ? "A defect needs a title." : undefined),
    });
    if (name === undefined) return undefined;
    const cls = await this.ui.pickOne(
      c.classes.map((k) => ({ label: k, description: owesText(model, k), value: k })),
      { title, placeHolder: "Class: what kind of miss it is" },
    );
    if (!cls) return undefined;
    const severity = await this.ui.pickOne(
      c.severities.map((s) => ({ label: s, value: s })),
      { title, placeHolder: "Severity" },
    );
    if (!severity) return undefined;
    const here = model.rulings.find((r) => r.file === rel)?.id;
    const rulings = await this.ui.pickMany(
      model.rulings.map((r) => ({ label: r.id, description: r.noun, value: r.id, picked: r.id === here })),
      { title, placeHolder: "Rulings it breaks (any number)" },
    );
    if (!rulings) return undefined;
    const platforms = await this.ui.pickMany(
      c.platforms.map((p) => ({ label: p, value: p })),
      { title, placeHolder: "Platforms it shows on (any number)" },
    );
    if (!platforms) return undefined;
    const apps = c.apps.length === 0 ? [] : await this.ui.pickMany(c.apps.map((a) => ({ label: a, value: a })), { title, placeHolder: "Apps (any number)" });
    if (!apps) return undefined;
    const frames =
      model.frames.length === 0
        ? []
        : await this.ui.pickMany(
            model.frames.map((f) => ({ label: f.id, description: [f.platform, f.appearance, f.pass].filter((x) => x !== "").join(" · "), value: f.id })),
            { title, placeHolder: "Evidence frames that show it (any number)" },
          );
    if (!frames) return undefined;
    return newDefectOp({
      title: name,
      class: cls.value,
      severity: severity.value,
      rulings: rulings.map((x) => x.value),
      platforms: platforms.map((x) => x.value),
      apps: apps.map((x) => x.value),
      frames: frames.map((x) => x.value),
    });
  }

  // --- Amend ruling ----------------------------------------------------

  async amendRuling(arg?: unknown): Promise<void> {
    const uri = toUri(arg);
    const project = await this.projectOf(uri);
    if (!project) return this.noProject();
    const model = await this.model(project);
    if (!model) return;
    const rel = this.relOf(project, uri ?? vscode.window.activeTextEditor?.document.uri);
    let ruling = model.rulings.find((r) => r.file === rel);
    if (!ruling) {
      const picked = await this.ui.pickOne(
        model.rulings.map((r) => ({ label: r.id, description: r.noun, value: r })),
        { title: "Gantry: Amend ruling", placeHolder: "Which ruling?" },
      );
      if (!picked) return;
      ruling = picked.value;
    }
    const op = await this.askAmend(model, ruling);
    if (!op) return;
    const done = await this.run(project, [op], `Amend ${ruling.id}`);
    if (done) this.ui.info(`Amended ${ruling.id}.`);
  }

  private async askAmend(model: Model, r: Ruling): Promise<EditOp | undefined> {
    const title = `Gantry: Amend ${r.id}`;
    const draft = emptyDraft();
    const summary = await this.ui.input({
      title,
      prompt: "What changed, in one line",
      validate: (v) => (v.trim() === "" ? "An amendment needs a summary." : undefined),
    });
    if (summary === undefined) return undefined;
    draft.summary = summary;
    const replaces = await this.ui.pickOne(
      replacesOptions(r, evidencePasses(model, r).map((p) => p.id)).map((o) => ({ label: o.label, description: o.value, value: o.value })),
      { title, placeHolder: "What it replaces" },
    );
    if (!replaces) return undefined;
    draft.replaces = replaces.value;
    const change = await this.ui.pickOne(
      [
        { label: "Not said", value: "" },
        { label: "answer", description: "the rule itself changed", value: "answer" },
        { label: "scope", description: "where it applies changed", value: "scope" },
        { label: "none", description: "wording only", value: "none" },
      ],
      { title, placeHolder: "Change" },
    );
    if (!change) return undefined;
    draft.change = change.value;
    const by = await this.ui.input({ title, prompt: "By: who ruled (optional)" });
    if (by === undefined) return undefined;
    draft.by = by;
    const pass = await this.ui.pickOne(
      [{ label: "No pass", value: "" }, ...model.passes.map((p) => ({ label: p.id, description: p.title, value: p.id }))],
      { title, placeHolder: "Pass" },
    );
    if (!pass) return undefined;
    draft.pass = pass.value;
    const assertions = await this.ui.input({
      title,
      prompt: "Assertions that now hold it (optional): kind:platform:symbol, separated by spaces or commas, such as ui-test:ios:TabBarTests.testOrder",
    });
    if (assertions === undefined) return undefined;
    draft.assertions = assertions.split(/[\s,]+/).join("\n");
    if (model.frames.length > 0) {
      const evidence = await this.ui.pickMany(
        model.frames.map((f) => ({ label: f.id, description: [f.platform, f.appearance, f.pass].filter((x) => x !== "").join(" · "), value: f.id })),
        { title, placeHolder: "Evidence frames that show it (any number)" },
      );
      if (!evidence) return undefined;
      draft.evidence = evidence.map((e) => e.value);
    }
    return amendOp(r.id, draft, localDate(new Date()));
  }

  // --- Close defect ----------------------------------------------------

  async closeDefect(arg?: unknown): Promise<void> {
    const uri = toUri(arg);
    const project = await this.projectOf(uri);
    if (!project) return this.noProject();
    const model = await this.model(project);
    if (!model) return;
    const rel = this.relOf(project, uri ?? vscode.window.activeTextEditor?.document.uri);
    let d = model.defects.find((x) => x.file === rel);
    if (d && DONE.has(d.status)) {
      this.ui.info(`${d.id} is already ${d.status}.`);
      return;
    }
    if (!d) {
      const open = model.defects.filter((x) => !DONE.has(x.status));
      if (open.length === 0) {
        this.ui.info("No open defect to close.");
        return;
      }
      const picked = await this.ui.pickOne(
        open.map((x) => ({ label: x.id, description: x.title, value: x })),
        { title: "Gantry: Close defect", placeHolder: "Which defect?" },
      );
      if (!picked) return;
      d = picked.value;
    }
    const owes = await this.askOwes(model, d);
    if (!owes) return;
    const op: EditOp = { op: "close", defect: d.id, owes };
    const defect = d;
    const done = await this.run(project, [op], `Close ${d.id}`, (res) => {
      const blocking = res.diagnostics.filter((x) => x.file === defect.file && BLOCKING_RULES.has(x.rule));
      if (blocking.length === 0) return undefined;
      let owed = stillOwed(model.config.classOwes[defect.class], owes);
      if (owed.length === 0) owed = blocking.map((x) => x.message);
      return `${defect.id} cannot close yet. It still owes ${owed.join("; and ")}.`;
    });
    if (done) this.ui.info(`Closed ${d.id}.`);
  }

  /** askOwes is the owes to close d with, in `gantry close --owes` grammar, starting from those it has. */
  private async askOwes(model: Model, d: Defect): Promise<string[] | undefined> {
    const title = `Gantry: Close ${d.id}`;
    const owes = d.owes.map(oweOf).filter((o): o is string => o !== null);
    const classLine = `Class ${d.class || "(none)"} owes ${stillOwed(model.config.classOwes[d.class], []).join(" and ")}.`;
    for (;;) {
      const items: Choice[] = [
        ...(owes.length > 0 ? [{ label: "$(check) Close with these owes", description: owes.join(", "), value: "done" }] : []),
        { label: "$(add) Add an owe", value: "add" },
        ...owes.map((o) => ({ label: `$(remove) Remove ${o}`, value: `remove:${o}` })),
      ];
      const next = await this.ui.pickOne(items, { title, placeHolder: classLine });
      if (!next) return undefined;
      if (next.value === "done") return owes;
      if (next.value.startsWith("remove:")) {
        const o = next.value.slice("remove:".length);
        owes.splice(owes.indexOf(o), 1);
        continue;
      }
      const owe = await this.askOwe(model, d, title);
      if (owe === null) return undefined;
      if (owe !== undefined && !owes.includes(owe)) owes.push(owe);
    }
  }

  /** askOwe is one owe, undefined when a step was left empty (back to the list), or null when a pick was dismissed. */
  private async askOwe(model: Model, d: Defect, title: string): Promise<string | undefined | null> {
    const kinds: Choice<OweKind>[] = [
      { label: "assertion", description: "a test that holds it", value: "assertion" },
      { label: "primer", description: "a primer line", value: "primer" },
      { label: "gate", description: "a gate's check", value: "gate" },
      { label: "amendment", description: "a ruling amendment", value: "amendment" },
    ];
    const kind = await this.ui.pickOne(kinds, { title, placeHolder: "Kind of owe" });
    if (!kind) return null;
    switch (kind.value) {
      case "assertion": {
        const owed = model.config.classOwes[d.class]?.assertionKinds ?? [];
        const order = [...ASSERTION_KINDS].sort((a, b) => Number(owed.includes(b)) - Number(owed.includes(a)));
        const ak = await this.ui.pickOne(order.map((k) => ({ label: k, value: k })), { title, placeHolder: "Assertion kind" });
        if (!ak) return null;
        const platforms = [...new Set([...d.platforms, ...model.config.platforms])];
        const platform = await this.ui.pickOne(platforms.map((p) => ({ label: p, value: p })), { title, placeHolder: "Platform" });
        if (!platform) return null;
        const symbol = await this.ui.input({ title, prompt: "The test's symbol, such as TabBarTests.testOrder" });
        if (symbol === undefined) return null;
        return oweString({ kind: "assertion", assertionKind: ak.value, platform: platform.value, symbol }) ?? undefined;
      }
      case "primer": {
        const primers = [...model.primers].sort((a, b) => Number(d.platforms.includes(b.platform)) - Number(d.platforms.includes(a.platform)));
        const lines = primers.flatMap((p) =>
          p.lines.map((l) => ({ label: `${p.platform}: ${l.id}`, description: l.right, value: oweString({ kind: "primer", platform: p.platform, line: l.id }) ?? "" })),
        );
        if (lines.length === 0) {
          this.ui.info("This project's primers have no lines.");
          return undefined;
        }
        const line = await this.ui.pickOne(lines, { title, placeHolder: "Primer line" });
        return line ? line.value || undefined : null;
      }
      case "gate": {
        const gate = await this.ui.input({
          title,
          prompt: "The gate and its check, as gate#check",
          validate: (v) => (/^[^#\s]+#[^#\s]+$/.test(v.trim()) ? undefined : "Write it as gate#check."),
        });
        if (gate === undefined) return null;
        const [g = "", check = ""] = gate.trim().split("#");
        return oweString({ kind: "gate", gate: g, check }) ?? undefined;
      }
      case "amendment": {
        const rulings = [...model.rulings].sort((a, b) => Number(d.rulings.includes(b.id)) - Number(d.rulings.includes(a.id)));
        const amendments = rulings.flatMap((r) =>
          [...r.amendments].reverse().map((a) => ({
            label: `${r.id} @ ${a.date}`,
            description: a.summary,
            value: oweString({ kind: "amendment", ruling: r.id, date: a.date }) ?? "",
          })),
        );
        if (amendments.length === 0) {
          this.ui.info("No ruling has an amendment yet.");
          return undefined;
        }
        const a = await this.ui.pickOne(amendments, { title, placeHolder: "Amendment" });
        return a ? a.value || undefined : null;
      }
    }
  }

  // --- Shared steps ----------------------------------------------------

  private noProject(): void {
    this.ui.info("No Gantry project here: open a folder that holds a gantry.yaml.");
  }

  private async model(project: Project): Promise<Model | undefined> {
    try {
      return await this.projects.model(project);
    } catch (err) {
      void this.ui.error(`Gantry could not read the project: ${message(err)}`);
      return undefined;
    }
  }

  /**
   * run works out ops on project, refuses it when refuse says why, shows
   * the preview and, on Apply, writes it. It resolves with what was
   * written, or undefined when nothing was.
   */
  async run(project: Project, ops: EditOp[], what: string, refuse?: (res: EditResult) => string | undefined): Promise<Worked | undefined> {
    let worked: Worked;
    try {
      const { files } = await project.host.readAll();
      const result = await project.core.edit(files, ops);
      const before = new Map<string, string | undefined>();
      for (const path of Object.keys(result.files)) before.set(path, files[path] ?? (await currentText(fileUri(project, path))));
      worked = { project, before, result };
    } catch (err) {
      void this.ui.error(`Gantry could not ${what.toLowerCase()}: ${message(err)}`);
      return undefined;
    }
    const refusal = refuse?.(worked.result);
    if (refusal !== undefined) {
      void this.ui.error(refusal);
      return undefined;
    }
    const shown = await this.preview(worked);
    try {
      const paths = Object.keys(worked.result.files).sort();
      const ok = await this.ui.confirm(`${what}: write ${paths.join(", ")}?`, describe(worked.result.diagnostics));
      if (!ok) return undefined;
    } finally {
      await this.previews.forget(shown);
    }
    return (await this.write(worked)) ? worked : undefined;
  }

  /** preview opens a diff of each changed file against the edit's result, and returns the virtual documents. */
  private async preview(w: Worked): Promise<vscode.Uri[]> {
    const shown: vscode.Uri[] = [];
    for (const [path, text] of Object.entries(w.result.files).sort(([a], [b]) => a.localeCompare(b))) {
      const after = this.previews.add(path, text);
      shown.push(after);
      const exists = w.before.get(path) !== undefined;
      const left = exists ? fileUri(w.project, path) : this.previews.add(path, "");
      if (!exists) shown.push(left);
      await vscode.commands.executeCommand("vscode.diff", left, after, `${path} (Gantry preview)`, { preview: true });
    }
    return shown;
  }

  /**
   * write applies the edit as one WorkspaceEdit, the full text of each
   * changed file replaced and each new file created then filled, and saves
   * exactly those documents. A file that changed since the edit read it
   * stops the write, so a change made while the preview was open is never
   * overwritten.
   */
  private async write(w: Worked): Promise<boolean> {
    const edit = new vscode.WorkspaceEdit();
    const uris: vscode.Uri[] = [];
    for (const [path, text] of Object.entries(w.result.files)) {
      const uri = fileUri(w.project, path);
      const now = await currentText(uri);
      const was = w.before.get(path);
      if (now !== was) {
        void this.ui.error(`${path} changed while the preview was open, so nothing was written. Run the command again.`);
        return false;
      }
      if (was === undefined) {
        edit.createFile(uri, { ignoreIfExists: false });
        edit.insert(uri, new vscode.Position(0, 0), text);
      } else {
        const doc = await vscode.workspace.openTextDocument(uri);
        edit.replace(uri, new vscode.Range(new vscode.Position(0, 0), doc.lineAt(doc.lineCount - 1).range.end), text);
      }
      uris.push(uri);
    }
    if (!(await vscode.workspace.applyEdit(edit))) {
      void this.ui.error("The editor refused the change, so nothing was written.");
      return false;
    }
    for (const uri of uris) {
      const doc = await vscode.workspace.openTextDocument(uri);
      if (!(await doc.save())) {
        void this.ui.error(`${vscode.workspace.asRelativePath(uri)} was changed but not saved.`);
        return false;
      }
    }
    return true;
  }
}

/** owesText is what closing a defect of class k owes, in words. */
function owesText(model: Model, k: string): string {
  return `closes with ${stillOwed(model.config.classOwes[k], []).join(" and ")}`;
}
