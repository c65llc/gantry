// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Gantry: Open Record (gantry.open) shows a ruling or a pass in a webview
// panel: web/app's own Ruling and Pass views, built for the webview as
// dist-embed/ (web/app/src/embed.tsx). The page runs no core: every read,
// write and core call is a message (web/app/src/host/vscode-messages.ts),
// checked here before anything acts on it, and answered from the
// project's WorkspaceHost (unsaved buffers laid over the disk), its core,
// and writeFiles, the same WorkspaceEdit path the commands write through.
// When the project changes the page is told to check it again, as the
// PWA does on focus. Any other record (a defect, a frame) opens its file.

import { randomBytes } from "node:crypto";

import type { EditOp } from "@c65llc/gantry-core";
import * as vscode from "vscode";

import type { GitHeld } from "../../app/src/host/history-port.ts";
import { KnownTexts, PendingEdits, replayed } from "../../app/src/host/host.ts";
import { checkToExtension } from "../../app/src/host/vscode-messages.ts";
import type { EmbedConfig, EmbedView, FromExtension, ReadAllResult, Reply, Request, ToExtension } from "../../app/src/host/vscode-messages.ts";

import { walk } from "./host.ts";
import type { Project, Projects } from "./projects.ts";
import { OPEN_COMMAND } from "./refs.ts";
import { confine, currentText, writeFiles } from "./write.ts";
import type { ReadScope } from "./write.ts";

export { outsideRecords, resolvesUnder } from "./write.ts";

export const PANEL_VIEW_TYPE = "gantry.record";
/** Set by the integration tests' runner only: turns on the panel's test-only messages. */
export const PANEL_TEST_ENV = "GANTRY_PANEL_TEST";
/** How long after the last change to a project its panels are told to check it again. */
const RELOAD_DELAY_MS = 300;
/** The largest evidence blob a panel is sent. */
export const MAX_BLOB_BYTES = 64 * 1024 * 1024;
/** How long testApply waits for the page's answer. */
const TEST_APPLY_TIMEOUT_MS = 30_000;

/** The page asked for a write the extension will not make. */
export class PanelRefusal extends Error {
  override name = "PanelRefusal";
}

const decoder = new TextDecoder();

/** The page's parts, as webview URIs, and what it shows. */
export interface PageParts {
  cspSource: string;
  nonce: string;
  script: string;
  style: string;
  config: EmbedConfig;
}

/** csp is the panel page's Content-Security-Policy: nothing but the bundle, its styles and fonts, and blob: images and clips. */
export function csp(cspSource: string, nonce: string): string {
  return [
    "default-src 'none'",
    `script-src 'nonce-${nonce}' ${cspSource}`,
    `style-src ${cspSource}`,
    `img-src ${cspSource} blob:`,
    `media-src ${cspSource} blob:`,
    `font-src ${cspSource}`,
  ].join("; ");
}

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

/**
 * pageHtml is the panel's page. The record it shows rides in a nonce'd
 * script as JSON with every "<" escaped, so no ID can close the script.
 */
export function pageHtml(p: PageParts): string {
  const config = JSON.stringify(p.config).replace(/</g, "\\u003c");
  return [
    "<!doctype html>",
    '<html lang="en">',
    "<head>",
    '<meta charset="utf-8" />',
    `<meta http-equiv="Content-Security-Policy" content="${escapeHtml(csp(p.cspSource, p.nonce))}" />`,
    '<meta name="viewport" content="width=device-width, initial-scale=1" />',
    `<link rel="stylesheet" href="${escapeHtml(p.style)}" />`,
    `<title>${escapeHtml(p.config.id)}</title>`,
    "</head>",
    "<body>",
    '<div id="app"></div>',
    `<script nonce="${p.nonce}">window.__GANTRY_EMBED__ = ${config};</script>`,
    `<script type="module" nonce="${p.nonce}" src="${escapeHtml(p.script)}"></script>`,
    "</body>",
    "</html>",
  ].join("\n");
}

/** What a panel reports under the integration tests. */
export interface PanelReport {
  view: EmbedView;
  id: string;
  heading: string;
  images: number;
  styled: boolean;
}

/** stampOf is the stamp of the file at uri: an unsaved buffer's version and size, else the file's mtime and size, or null. */
async function stampOf(uri: vscode.Uri): Promise<{ mtime: number; size: number } | null> {
  const doc = vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri.toString());
  if (doc?.isDirty) {
    // A buffer has no mtime; its version, negated so it is never a time,
    // moves with every keystroke, so it alone is the stamp (size 0: the
    // buffer is not encoded for every stat).
    return { mtime: -doc.version, size: 0 };
  }
  try {
    const s = await vscode.workspace.fs.stat(uri);
    return { mtime: s.mtime, size: s.size };
  } catch (err) {
    if (err instanceof vscode.FileSystemError && err.code === "FileNotFound") return null;
    throw err;
  }
}

async function bytesOf(uri: vscode.Uri): Promise<Uint8Array | null> {
  try {
    return await vscode.workspace.fs.readFile(uri);
  } catch (err) {
    if (err instanceof vscode.FileSystemError && err.code === "FileNotFound") return null;
    throw err;
  }
}

/** The part of VS Code's own Git extension's API (version 1) gitHeld uses. */
interface GitApi {
  getRepository(uri: vscode.Uri): { show(ref: string, path: string): Promise<string> } | null;
}

/** gitHeld says what git's index has of the file at uri, whose text is text, by VS Code's Git extension; "unknown" without it or outside a repository. */
async function gitHeld(uri: vscode.Uri, text: string): Promise<GitHeld> {
  const extension = vscode.extensions.getExtension<{ getAPI(version: 1): GitApi }>("vscode.git");
  if (!extension) return "unknown";
  let repository: ReturnType<GitApi["getRepository"]>;
  try {
    repository = (extension.isActive ? extension.exports : await extension.activate()).getAPI(1).getRepository(uri);
  } catch {
    return "unknown"; // git.enabled is off
  }
  if (!repository) return "unknown";
  try {
    // An empty ref is the index: `git show :path`.
    const held = await repository.show("", uri.fsPath);
    return held.replace(/\r\n/g, "\n") === text.replace(/\r\n/g, "\n") ? "saved" : "changed";
  } catch {
    return "untracked";
  }
}

/** lf is each file's text with CRLF line ends as LF. */
function lf(files: Readonly<Record<string, string>>): Record<string, string> {
  return Object.fromEntries(Object.entries(files).map(([p, t]) => [p, t.replace(/\r\n/g, "\n")]));
}

/** One panel: a record of one project, and the page's messages. */
class Panel {
  readonly panel: vscode.WebviewPanel;
  private readonly owner: Panels;
  readonly project: Project;
  readonly view: EmbedView;
  readonly id: string;
  private reloadTimer: ReturnType<typeof setTimeout> | undefined;
  private readonly subscriptions: vscode.Disposable[] = [];
  private applied: ((outcome: string) => void)[] = [];
  /**
   * The core.edit results given to this page to save (an edit request),
   * not yet confirmed: the page is not trusted, and may write only all of
   * them together, exactly (PendingEdits).
   */
  private readonly edits = new PendingEdits();
  /** The texts this panel was given or core worked out for it, which its undo may put back. */
  private readonly known = new KnownTexts();
  // The tail of the page's edit requests: they run one at a time (PendingEdits.add).
  private editing: Promise<unknown> = Promise.resolve();

  constructor(owner: Panels, project: Project, view: EmbedView, id: string, panel: vscode.WebviewPanel) {
    this.owner = owner;
    this.project = project;
    this.view = view;
    this.id = id;
    this.panel = panel;
    this.subscriptions.push(
      panel.webview.onDidReceiveMessage((msg: unknown) => void this.receive(msg)),
      owner.projects.onDidInvalidate((p) => {
        if (p === project) this.reloadSoon();
      }),
    );
  }

  /**
   * post sends msg to the page. A panel closed meanwhile (a reply to a
   * request still in flight, a reload timer) has no page to tell: its
   * webview throws, or its postMessage rejects, and either is dropped.
   */
  private post(msg: FromExtension): void {
    try {
      this.panel.webview.postMessage(msg).then(undefined, () => undefined);
    } catch {
      // Disposed: nobody is listening.
    }
  }

  private reloadSoon(): void {
    clearTimeout(this.reloadTimer);
    this.reloadTimer = setTimeout(() => this.post({ type: "reload" }), RELOAD_DELAY_MS);
  }

  /** testApply has the page apply ops through the app's state, and resolves with the outcome. */
  testApply(ops: Record<string, unknown>[]): Promise<string> {
    return this.testAsk({ type: "test-apply", ops });
  }

  /** testAsk posts a test-only message and resolves with the page's applied answer. */
  private testAsk(msg: FromExtension): Promise<string> {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.applied = this.applied.filter((r) => r !== settle);
        reject(new Error(`the panel did not answer ${msg.type} in ${TEST_APPLY_TIMEOUT_MS} ms`));
      }, TEST_APPLY_TIMEOUT_MS);
      const settle = (outcome: string) => {
        clearTimeout(timer);
        resolve(outcome);
      };
      this.applied.push(settle);
      this.post(msg);
    });
  }

  /** testRequest answers raw as if the page had sent it, and resolves with the reply: the tests' forged page. */
  testRequest(raw: unknown): Promise<Reply> {
    return new Promise((resolve) => void this.receive(raw, (m) => m.type === "reply" && resolve(m)));
  }

  private async receive(raw: unknown, reply: (msg: FromExtension) => void = (m) => this.post(m)): Promise<void> {
    const checked = checkToExtension(raw);
    if (!checked.ok) {
      this.owner.log(`Gantry's panel for ${this.id} refused a message: ${checked.error}`);
      // A request that carried an id is answered, so the page does not wait on it.
      const id = (raw as { id?: unknown } | null)?.id;
      if (typeof id === "number" && Number.isSafeInteger(id)) {
        reply({ type: "reply", id, ok: false, error: `Refused: ${checked.error}.`, name: "PanelError" });
      }
      return;
    }
    const msg: ToExtension = checked.value;
    switch (msg.type) {
      case "open":
        await this.owner.show(this.project, msg.ref.kind, msg.ref.id);
        return;
      case "rendered":
        if (this.owner.testing) this.owner.report({ view: this.view, id: this.id, heading: msg.heading, images: msg.images, styled: msg.styled });
        return;
      case "applied":
        if (this.owner.testing) this.applied.shift()?.(msg.outcome);
        return;
      case "confirm":
        this.edits.clear();
        return;
      default:
        await this.answer(msg, reply);
    }
  }

  private async answer(req: Request, reply: (msg: FromExtension) => void): Promise<void> {
    try {
      reply({ type: "reply", id: req.id, ok: true, value: await this.run(req) });
    } catch (err) {
      const e = err instanceof Error ? err : new Error(String(err));
      if (e instanceof PanelRefusal) this.owner.log(`Gantry's panel for ${this.id} refused a write: ${e.message}`);
      reply({ type: "reply", id: req.id, ok: false, error: e.message || String(err), name: e.name });
    }
  }

  private uri(path: string): vscode.Uri {
    return vscode.Uri.joinPath(this.project.root, ...path.split("/"));
  }

  private async run(req: Request): Promise<unknown> {
    switch (req.type) {
      case "readAll": {
        // A fresh read: the edits worked out from the old one are stale.
        this.edits.clear();
        const sel = await this.project.host.readAll();
        this.known.saw(sel.files);
        const out: ReadAllResult = { files: sel.files, content: sel.content, heads: [...sel.heads] };
        return out;
      }
      case "read":
        return (await currentText(this.uri(req.path))) ?? null;
      case "readHead": {
        const bytes = await bytesOf(this.uri(req.path));
        return bytes === null ? null : decoder.decode(bytes.subarray(0, req.n));
      }
      case "readBlob": {
        const stamp = await stampOf(this.uri(req.path));
        if (stamp === null) return null;
        if (stamp.size > MAX_BLOB_BYTES) throw new Error(`${req.path} is over ${MAX_BLOB_BYTES} bytes, more than the panel shows.`);
        const bytes = await bytesOf(this.uri(req.path));
        if (bytes === null) return null;
        // The file may have grown since its stat.
        if (bytes.length > MAX_BLOB_BYTES) throw new Error(`${req.path} is over ${MAX_BLOB_BYTES} bytes, more than the panel shows.`);
        // A copy of its own, so only these bytes cross to the page.
        return new Uint8Array(bytes);
      }
      case "stat":
        return stampOf(this.uri(req.path));
      case "listDir": {
        const out = new Set<string>();
        try {
          await walk(this.uri(req.dir), `${req.dir}/`, out);
        } catch (err) {
          if (err instanceof vscode.FileSystemError && err.code === "FileNotFound") return [];
          throw err;
        }
        return [...out].sort();
      }
      case "write": {
        const scope = await this.checkWrite(req.changes);
        const before = new Map(Object.entries(req.base).map(([p, t]) => [p, t ?? undefined]));
        await writeFiles(this.project.root, req.changes, before, scope, (path) => `${path} changed in the editor since the panel read it, so nothing was written.`);
        // The edits stay until the page confirms the write (it took the
        // files' stamps), so a Save again after a stat that failed may
        // write the same text again: only while each file holds what this
        // write gave it (checkWrite). Had it failed, each would be held to
        // its text before or after (begin).
        // Read straight after the save, which may have changed the text
        // (format on save, trimTrailingWhitespace, insertFinalNewline):
        // the file is held to that or to the text the write gave it.
        const now: Record<string, string> = {};
        for (const path of Object.keys(req.changes)) now[path] = (await currentText(this.uri(path))) ?? "";
        this.edits.landed(lf(req.changes), lf(now));
        return now;
      }
      case "core": {
        // The page's files are not trusted: core speaks only of the files
        // the extension reads itself, now. Of the page's arguments only
        // edit's ops and lint's options are kept, as checkToExtension
        // checked them.
        if (req.fn === "lint") {
          const { files, paths } = await this.project.host.readAll();
          const opts = req.args[1] as { strict?: boolean } | undefined;
          return this.project.core.lint(files, { ...opts, paths });
        }
        const args = [...req.args];
        if (req.fn !== "rules") args[0] = (await this.project.host.readAll()).files;
        const fn = this.project.core[req.fn] as (...args: unknown[]) => Promise<unknown>;
        return fn.apply(this.project.core, args);
      }
      case "edit": {
        // On the extension's own read, with the edits not yet confirmed
        // laid over, as the page's files hold them: a later edit never
        // drops an earlier one whose write failed. One at a time, each
        // after the one before it is added.
        const run = async () => {
          const mark = this.edits.mark();
          const files = this.edits.over((await this.project.host.readAll()).files);
          const value = await this.project.core.edit(files, req.ops as unknown as EditOp[]);
          this.edits.add(value.files, mark);
          this.known.saw(value.files);
          return value;
        };
        const next = this.editing.then(run, run);
        this.editing = next.catch(() => undefined);
        return next;
      }
      case "replay": {
        // As an edit is, on the extension's own read; and only of texts it knows.
        const run = async () => {
          const unknown = this.known.unknown(req.texts);
          if (unknown !== null) throw new PanelRefusal(`${unknown} never held the text the panel asked to put back, so nothing was written; reload the panel.`);
          const mark = this.edits.mark();
          const read = await this.project.host.readAll();
          const { files: all, unmade } = await replayed(this.project.core, this.edits.over(read.files), req.texts, req.rebuild, read.content);
          // The panel deletes no file: a generated page that is now extra is lint's to name.
          const changes = Object.fromEntries(Object.entries(all).filter((e): e is [string, string] => e[1] !== null));
          this.edits.add(changes, mark);
          this.known.saw(changes);
          return { files: changes, unmade };
        };
        const next = this.editing.then(run, run);
        this.editing = next.catch(() => undefined);
        return next;
      }
      case "gitHeld":
        return gitHeld(this.uri(req.path), req.text);
    }
  }

  /**
   * checkWrite refuses, with PanelRefusal, a write the page asks for that
   * the extension would not make itself: one confine refuses on the
   * project as the extension reads it now (writeFiles checks it again), or
   * any change but, exactly, every edit this page was given to save and
   * has not confirmed, together; or any write at all once a file a write
   * of them left has changed since (in the editor or on disk).
   */
  private async checkWrite(changes: Readonly<Record<string, string>>): Promise<ReadScope> {
    const scope = await this.project.host.readAll();
    try {
      await confine(this.project.root, changes, scope);
    } catch (err) {
      throw new PanelRefusal(err instanceof Error ? err.message : String(err));
    }
    if (!this.edits.matches(changes)) throw new PanelRefusal("the write is not a change core worked out for this panel, so nothing was written.");
    // Held to the texts as the editor would hold them: LF (a CRLF buffer keeps its own line ends).
    const read = async (path: string) => {
      const text = await currentText(this.uri(path));
      return text === undefined ? null : text.replace(/\r\n/g, "\n");
    };
    if (!(await this.edits.begin(lf(changes), read))) {
      throw new PanelRefusal("a file the panel wrote has changed since, in the editor or on disk, so nothing was written; reload the panel.");
    }
    return scope;
  }

  dispose(): void {
    clearTimeout(this.reloadTimer);
    for (const d of this.subscriptions) d.dispose();
    for (const resolve of this.applied) resolve("disposed");
    this.applied = [];
  }
}

/** The record panels, and the command that opens them. */
export class Panels implements vscode.Disposable {
  readonly projects: Projects;
  private readonly embed: vscode.Uri;
  readonly log: (message: string) => void;
  /** Whether the page's test-only messages are on: under the integration tests alone. */
  readonly testing: boolean;
  private readonly open = new Map<string, Panel>();
  private readonly reported = new vscode.EventEmitter<PanelReport>();
  /** Fires, under the integration tests, each time a panel's view reports what it rendered. */
  readonly onDidReport = this.reported.event;
  private readonly registration: vscode.Disposable;

  constructor(projects: Projects, extensionUri: vscode.Uri, log: (message: string) => void, testing = process.env[PANEL_TEST_ENV] === "1") {
    this.projects = projects;
    this.embed = vscode.Uri.joinPath(extensionUri, "dist-embed");
    this.log = log;
    this.testing = testing;
    this.registration = vscode.Disposable.from(
      this.reported,
      vscode.commands.registerCommand(OPEN_COMMAND, (arg: unknown) => this.openRecord(arg)),
      projects.onDidChange(() => {
        // A project that is gone takes its panels with it.
        const live = new Set(projects.all());
        for (const p of [...this.open.values()]) if (!live.has(p.project)) p.panel.dispose();
      }),
    );
  }

  report(r: PanelReport): void {
    this.reported.fire(r);
  }

  /**
   * openRecord opens the record whose file a command link names: a ruling
   * or a pass in a panel, any other record's file in an editor. The
   * argument is checked: a string that is a file in a project, or nothing
   * happens.
   */
  async openRecord(arg: unknown): Promise<void> {
    if (typeof arg !== "string") return;
    const uri = vscode.Uri.parse(arg);
    const project = this.projects.projectFor(uri);
    if (!project) return;
    const rel = this.projects.relativePath(project, uri);
    const model = await this.projects.model(project).catch(() => undefined);
    const ruling = model?.rulings.find((r) => r.file === rel);
    if (ruling) return void (await this.show(project, "ruling", ruling.id));
    const pass = model?.passes.find((p) => p.file === rel);
    if (pass) return void (await this.show(project, "pass", pass.id));
    await vscode.window.showTextDocument(uri);
  }

  /** find is the open panel of a record, if any. */
  find(view: EmbedView, id: string, project?: Project): vscode.WebviewPanel | undefined {
    for (const p of this.open.values()) {
      if (p.view === view && p.id === id && (!project || p.project === project)) return p.panel;
    }
    return undefined;
  }

  /** testApply has the open panel of a record apply ops, under the integration tests alone. */
  testApply(view: EmbedView, id: string, ops: Record<string, unknown>[]): Promise<string> {
    const p = [...this.open.values()].find((x) => x.view === view && x.id === id);
    if (!this.testing || !p) return Promise.reject(new Error(`no panel of ${view} ${id} to apply to`));
    return p.testApply(ops);
  }

  /** testRequest has the open panel of a record answer raw as if its page sent it, under the integration tests alone. */
  testRequest(view: EmbedView, id: string, raw: unknown): Promise<Reply> {
    const p = [...this.open.values()].find((x) => x.view === view && x.id === id);
    if (!this.testing || !p) return Promise.reject(new Error(`no panel of ${view} ${id} to ask`));
    return p.testRequest(raw);
  }

  /** show reveals the panel of view id in project, opening one if there is none; an ID the model lacks is refused. */
  async show(project: Project, view: EmbedView, id: string): Promise<void> {
    const key = `${project.root.toString()}|${view}|${id}`;
    const have = this.open.get(key);
    if (have) {
      have.panel.reveal();
      return;
    }
    const model = await this.projects.model(project).catch(() => undefined);
    const known = view === "ruling" ? model?.rulings.some((r) => r.id === id) : model?.passes.some((p) => p.id === id);
    if (!known) {
      this.log(`Gantry's panel asked to open ${view} ${id}, which the project does not have.`);
      return;
    }
    const panel = vscode.window.createWebviewPanel(PANEL_VIEW_TYPE, id, vscode.ViewColumn.Active, {
      enableScripts: true,
      // The page reads no file by URI: blobs come as messages.
      localResourceRoots: [this.embed],
    });
    const entry = new Panel(this, project, view, id, panel);
    this.open.set(key, entry);
    panel.onDidDispose(() => {
      entry.dispose();
      if (this.open.get(key) === entry) this.open.delete(key);
    });
    const name = project.root.path.split("/").filter((s) => s !== "").pop() ?? "";
    panel.webview.html = pageHtml({
      cspSource: panel.webview.cspSource,
      nonce: randomBytes(16).toString("base64"),
      script: panel.webview.asWebviewUri(vscode.Uri.joinPath(this.embed, "embed.js")).toString(),
      style: panel.webview.asWebviewUri(vscode.Uri.joinPath(this.embed, "embed.css")).toString(),
      config: { view, id, name, ...(this.testing ? { test: true } : {}) },
    });
  }

  dispose(): void {
    for (const p of [...this.open.values()]) p.panel.dispose();
    this.open.clear();
    this.registration.dispose();
  }
}
