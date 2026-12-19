// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// References in any file: hover, go-to-definition and completion for
// @ruling:, @defect:, @pass: and @evidence: references and bare defect IDs,
// in a record, a test, a source file or a comment, whatever its language.
// The providers register for every file: and untitled: document, with no
// language filter, so a Swift file's comment answers with no Swift
// extension installed. Core finds the references (core.refs) and reads the
// records (core.model); nothing here parses a file. A dangling reference
// has no diagnostic in a code file: lint owns the records, and code is not
// linted.

import * as vscode from "vscode";

import { figmaNodeURL } from "@c65llc/gantry-core";
import type { Frame, Model, Ref } from "@c65llc/gantry-core";

import { DONE, oweOf } from "../../app/src/model/defects.ts";

import { platformsFor } from "./glob.ts";
import type { TestGlobs } from "./glob.ts";
import { CONFIG_GLOB } from "./projects.ts";
import type { Project, Projects } from "./projects.ts";

/** The kinds of record a reference can open here. */
type Kind = "ruling" | "defect" | "pass" | "evidence";

/** Opens a record in Gantry's webview (panel.ts registers it): a ruling or a pass in a panel, any other record's file. */
export const OPEN_COMMAND = "gantry.open";
/** Opens a record's file. */
export const OPEN_FILE_COMMAND = "gantry.openFile";
/** commands.ts's amend and close, which a ruling's and an open defect's cards link. */
const AMEND_COMMAND = "gantry.amendRuling";
const CLOSE_COMMAND = "gantry.closeDefect";


/** The most open defects a ruling's card lists. */
const MAX_LISTED = 5;

/** The file every evidence frame is declared in, under the content directory. */
const MANIFEST = "evidence/manifest.yaml";

// ---------------------------------------------------------------------
// Pure parts.

export interface CompletionContext {
  kind: Kind;
  /** Where the text being replaced starts in the text before the cursor. */
  from: number;
}

/**
 * completionContext says what to complete from the text before the cursor,
 * or undefined where nothing is offered: after "@kind:" (the IDs of that
 * kind), or after the defect prefix (defect IDs).
 */
export function completionContext(before: string, defectPrefix: string): CompletionContext | undefined {
  const tag = /@(ruling|defect|pass|evidence):([^\s#@]*)$/.exec(before);
  if (tag?.[1] !== undefined && tag[2] !== undefined) {
    return { kind: tag[1] as Kind, from: before.length - tag[2].length };
  }
  if (defectPrefix === "") return undefined;
  const bare = new RegExp(`(?<![\\p{L}\\p{N}_])${escapeRegExp(defectPrefix)}[\\p{L}\\p{N}_]*$`, "u").exec(before);
  if (bare) return { kind: "defect", from: bare.index };
  return undefined;
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/**
 * platformFor is the platform a file's hover card is about: the first, in
 * the config's order, whose test globs match its project-relative path, or
 * undefined (every cell shows) when none does. core has no cell, so a file
 * only core's globs claim has none either.
 */
export function platformFor(config: TestGlobs, relPath: string): string | undefined {
  return platformsFor(config, relPath).find((p) => config.platforms.includes(p));
}

/** slug is a heading's anchor, as a reference's #fragment names it. */
export function slug(heading: string): string {
  return heading
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replace(/\s+/g, "-");
}

/**
 * headingLine is the 0-based line of the Markdown heading whose anchor is
 * fragment, or -1. Front matter and fenced code (a fence ends only at its
 * own kind, ``` or ~~~) hold no headings, and a repeated heading's anchor
 * takes GitHub's -1, -2 suffix.
 */
export function headingLine(text: string, fragment: string): number {
  const want = fragment.toLowerCase();
  const lines = text.split("\n");
  let i = 0;
  if (lines[0]?.trimEnd() === "---") {
    const end = lines.findIndex((l, n) => n > 0 && l.trimEnd() === "---");
    if (end > 0) i = end + 1;
  }
  let fence = "";
  const seen = new Map<string, number>();
  for (; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const f = /^\s*(```|~~~)/.exec(line)?.[1];
    if (f !== undefined) {
      if (fence === "") fence = f;
      else if (fence === f) fence = "";
      continue;
    }
    if (fence !== "") continue;
    const m = /^#{1,6}\s+(.*?)\s*#*\s*$/.exec(line);
    if (m?.[1] === undefined) continue;
    const base = slug(m[1]);
    const n = seen.get(base) ?? 0;
    seen.set(base, n + 1);
    if ((n === 0 ? base : `${base}-${n}`) === want) return i;
  }
  return -1;
}

/** A record a reference names: where it is, and the card that describes it. */
export interface Resolved {
  /** Project-relative path of the file that holds it. */
  file: string;
  card(platform: string | undefined, root: vscode.Uri): vscode.MarkdownString;
}

/** resolve finds the record kind:id names in model, or undefined when it is not there. */
export function resolve(model: Model, kind: string, id: string): Resolved | undefined {
  switch (kind) {
    case "ruling": {
      const r = model.rulings.find((x) => x.id === id);
      if (!r) return undefined;
      return {
        file: r.file,
        card: (platform, root) => {
          const md = newCard();
          bold(md, r.noun || r.id);
          line(md, "ruling ", r.id, ` · ${r.status}${r.owner ? ` · ${r.owner}` : ""}`);
          const cells = platform ? [platform] : model.config.platforms;
          for (const p of cells) {
            const c = r.cells[p];
            if (!c) continue;
            md.appendMarkdown("\n\n");
            bold(md, p);
            md.appendMarkdown(": ");
            md.appendText(c.default);
            for (const [app, text] of Object.entries(c.apps)) {
              md.appendMarkdown("\n\n");
              md.appendText(`${app}: ${text}`);
            }
          }
          const open = model.defects.filter((d) => d.rulings.includes(r.id) && !DONE.has(d.status));
          if (open.length > 0) {
            md.appendMarkdown("\n\nOpen defects:");
            for (const d of open.slice(0, MAX_LISTED)) {
              md.appendMarkdown("\n\n");
              md.appendText(`${d.id}: ${d.title}`);
            }
            if (open.length > MAX_LISTED) {
              md.appendMarkdown("\n\n");
              md.appendText(`and ${open.length - MAX_LISTED} more`);
            }
          }
          return finish(md, root, r.file, { label: "Amend", command: AMEND_COMMAND });
        },
      };
    }
    case "defect": {
      const d = model.defects.find((x) => x.id === id);
      if (!d) return undefined;
      return {
        file: d.file,
        card: (_platform, root) => {
          const md = newCard();
          bold(md, d.title || d.id);
          line(md, "defect ", d.id, ` · ${d.status}`);
          md.appendMarkdown("\n\n");
          md.appendText(`severity ${d.severity} · class ${d.class}`);
          if (d.rulings.length > 0) {
            md.appendMarkdown("\n\n");
            md.appendText(`rulings: ${d.rulings.join(", ")}`);
          }
          // What it owes, in `gantry close --owes` grammar, as Close Defect starts from.
          const owes = d.owes.map(oweOf).filter((o): o is string => o !== null);
          if (owes.length > 0) {
            md.appendMarkdown("\n\n");
            md.appendText(`owes: ${owes.join("; ")}`);
          }
          return finish(md, root, d.file, DONE.has(d.status) ? undefined : { label: "Close", command: CLOSE_COMMAND });
        },
      };
    }
    case "pass": {
      const p = model.passes.find((x) => x.id === id);
      if (!p) return undefined;
      return {
        file: p.file,
        card: (_platform, root) => {
          const md = newCard();
          bold(md, p.title || p.id);
          line(md, "pass ", p.id, ` · ${p.date}`);
          return finish(md, root, p.file);
        },
      };
    }
    case "evidence": {
      const f = model.frames.find((x) => x.id === id);
      if (!f) return undefined;
      const file = `${model.config.content}/${MANIFEST}`;
      return {
        file,
        card: (_platform, root) => {
          const md = newCard();
          bold(md, frameName(f));
          line(md, "frame ", f.id, ` · ${f.state}`);
          return finish(md, root, file);
        },
      };
    }
    default:
      return undefined;
  }
}

function frameName(f: Frame): string {
  return [f.platform, f.appearance].filter((x) => x !== "").join("/") || f.id;
}

/** newCard is an empty card: never trusted beyond the commands finish links, never HTML. */
function newCard(): vscode.MarkdownString {
  const md = new vscode.MarkdownString();
  md.isTrusted = { enabledCommands: [OPEN_COMMAND, OPEN_FILE_COMMAND] };
  md.supportHtml = false;
  return md;
}

/** bold appends s, a model string, as bold text. */
function bold(md: vscode.MarkdownString, s: string): void {
  md.appendMarkdown("**");
  md.appendText(s);
  md.appendMarkdown("**");
}

/** line starts a new paragraph of label, id (model strings) and rest. */
function line(md: vscode.MarkdownString, label: string, id: string, rest: string): void {
  md.appendMarkdown("\n\n");
  md.appendText(label + id + rest);
}

/** A card's action on its record beyond opening it: amend a ruling, close an open defect. */
interface Action {
  label: string;
  command: string;
}

/**
 * finish ends md with its links: open, open the file, and the record's
 * action, if it has one; md trusts only those commands. A link's target is
 * a command URI the extension builds from the record's file, JSON in a
 * percent-encoded argument, so no model text can add a link of its own:
 * every other model string went in through appendText.
 */
function finish(md: vscode.MarkdownString, root: vscode.Uri, file: string, action?: Action): vscode.MarkdownString {
  const arg = encodeURIComponent(JSON.stringify([vscode.Uri.joinPath(root, ...file.split("/")).toString()]));
  md.appendMarkdown(`\n\n---\n\n[Open in Gantry](command:${OPEN_COMMAND}?${arg}) · [Open file](command:${OPEN_FILE_COMMAND}?${arg})`);
  if (action) md.appendMarkdown(` · [${action.label}](command:${action.command}?${arg})`);
  md.isTrusted = { enabledCommands: [OPEN_COMMAND, OPEN_FILE_COMMAND, ...(action ? [action.command] : [])] };
  return md;
}

// ---------------------------------------------------------------------
// The providers.

/** The references of one document version, by document. */
export class RefsCache {
  private readonly entries = new Map<string, { version: number; key: string; refs: Promise<Ref[]> }>();

  get(doc: vscode.TextDocument, key: string, find: () => Promise<Ref[]>): Promise<Ref[]> {
    const id = doc.uri.toString();
    const hit = this.entries.get(id);
    if (hit && hit.version === doc.version && hit.key === key) return hit.refs;
    const refs = find();
    this.entries.set(id, { version: doc.version, key, refs });
    // A failed call is not kept.
    refs.catch(() => {
      if (this.entries.get(id)?.refs === refs) this.entries.delete(id);
    });
    return refs;
  }

  drop(doc: vscode.TextDocument): void {
    this.entries.delete(doc.uri.toString());
  }
}

/** What a provider knows of a document: its project, model and references. */
interface Context {
  project: Project;
  model: Model;
  rel: string;
  refs: Ref[];
}

class RefProviders implements vscode.HoverProvider, vscode.DefinitionProvider, vscode.CompletionItemProvider, vscode.DocumentLinkProvider {
  private readonly cache = new RefsCache();
  private readonly projects: Projects;

  constructor(projects: Projects) {
    this.projects = projects;
  }

  drop(doc: vscode.TextDocument): void {
    this.cache.drop(doc);
  }

  /**
   * projectOf is the project that answers for doc: the nearest above a
   * file, or for an untitled buffer, which has no place, the workspace's
   * only project.
   */
  private projectOf(doc: vscode.TextDocument): Project | undefined {
    if (doc.uri.scheme !== "untitled") return this.projects.projectFor(doc.uri);
    const all = this.projects.all();
    return all.length === 1 ? all[0] : undefined;
  }

  private async context(doc: vscode.TextDocument): Promise<Context | undefined> {
    const project = this.projectOf(doc);
    if (!project) return undefined;
    const model = await this.projects.model(project);
    const rel = doc.uri.scheme === "untitled" ? "" : this.projects.relativePath(project, doc.uri);
    // Only a record's own file is Markdown with front matter.
    const markdown = isRecordFile(model, rel);
    const prefix = model.config.defectPrefix;
    const refs = await this.cache.get(doc, `${project.root.toString()}|${prefix}|${markdown}`, () =>
      project.core.refs(doc.getText(), prefix, markdown),
    );
    return { project, model, rel, refs };
  }

  private async at(
    doc: vscode.TextDocument,
    pos: vscode.Position,
  ): Promise<{ ctx: Context; ref: Ref; range: vscode.Range; target: Resolved } | undefined> {
    const ctx = await this.context(doc).catch(() => undefined);
    if (!ctx) return undefined;
    const offset = doc.offsetAt(pos);
    for (const ref of ctx.refs) {
      if (offset < ref.offset || offset > ref.offset + ref.length) continue;
      const target = resolve(ctx.model, ref.kind, ref.id);
      if (!target) continue;
      return { ctx, ref, target, range: new vscode.Range(doc.positionAt(ref.offset), doc.positionAt(ref.offset + ref.length)) };
    }
    return undefined;
  }

  async provideDocumentLinks(doc: vscode.TextDocument, token: vscode.CancellationToken): Promise<vscode.DocumentLink[]> {
    const version = doc.version;
    const ctx = await this.context(doc).catch(() => undefined);
    if (!ctx || token.isCancellationRequested || doc.version !== version) return [];
    const links: vscode.DocumentLink[] = [];
    for (const ref of ctx.refs) {
      if (ref.kind !== "figma") continue;
      const url = figmaNodeURL(ref.id);
      if (url === null) continue;
      const range = new vscode.Range(doc.positionAt(ref.offset), doc.positionAt(ref.offset + ref.length));
      links.push(new vscode.DocumentLink(range, vscode.Uri.parse(url, true)));
    }
    return links;
  }

  async provideHover(doc: vscode.TextDocument, pos: vscode.Position): Promise<vscode.Hover | undefined> {
    const hit = await this.at(doc, pos);
    if (!hit) return undefined;
    const platform = platformFor(hit.ctx.model.config, hit.ctx.rel);
    return new vscode.Hover(hit.target.card(platform, hit.ctx.project.root), hit.range);
  }

  async provideDefinition(doc: vscode.TextDocument, pos: vscode.Position): Promise<vscode.Location | undefined> {
    const hit = await this.at(doc, pos);
    if (!hit) return undefined;
    const uri = vscode.Uri.joinPath(hit.ctx.project.root, ...hit.target.file.split("/"));
    let line = 0;
    if (hit.ref.fragment !== "" && hit.ref.kind !== "evidence") {
      try {
        const text = new TextDecoder().decode(await vscode.workspace.fs.readFile(uri));
        line = Math.max(0, headingLine(text, hit.ref.fragment));
      } catch {
        // The file is unreadable: its first line stands.
      }
    }
    return new vscode.Location(uri, new vscode.Position(line, 0));
  }

  async provideCompletionItems(doc: vscode.TextDocument, pos: vscode.Position): Promise<vscode.CompletionItem[] | undefined> {
    const project = this.projectOf(doc);
    if (!project) return undefined;
    const model = await this.projects.model(project).catch(() => undefined);
    if (!model) return undefined;
    const before = doc.lineAt(pos.line).text.slice(0, pos.character);
    const ctx = completionContext(before, model.config.defectPrefix);
    if (!ctx) return undefined;
    const range = new vscode.Range(pos.line, ctx.from, pos.line, pos.character);
    return candidates(model, ctx.kind).map(({ id, detail }) => {
      const item = new vscode.CompletionItem(id, vscode.CompletionItemKind.Reference);
      item.detail = detail;
      item.range = range;
      item.filterText = id;
      return item;
    });
  }
}

/** candidates are the IDs of one kind of record, each with the noun or title that says what it is. */
export function candidates(model: Model, kind: Kind): { id: string; detail: string }[] {
  switch (kind) {
    case "ruling":
      return model.rulings.map((r) => ({ id: r.id, detail: r.noun }));
    case "defect":
      return model.defects.map((d) => ({ id: d.id, detail: d.title }));
    case "pass":
      return model.passes.map((p) => ({ id: p.id, detail: p.title }));
    case "evidence":
      return model.frames.map((f) => ({ id: f.id, detail: frameName(f) }));
  }
}

/** isRecordFile reports whether rel is the file of a ruling, defect, pass or primer: Markdown that core reads as a record. */
function isRecordFile(model: Model, rel: string): boolean {
  if (!rel.endsWith(".md")) return false;
  return [model.rulings, model.defects, model.passes, model.primers].some((list) => list.some((r) => r.file === rel));
}

/** The documents the providers answer for: every file and untitled one, in any language. */
const SELECTOR: vscode.DocumentSelector = [{ scheme: "file" }, { scheme: "untitled" }];

/** triggers are the characters that open completion: ":" and the last character of each project's defect prefix. */
function triggers(projects: Projects, models: Map<Project, Model>): string[] {
  const out = new Set([":"]);
  for (const p of projects.all()) {
    const prefix = models.get(p)?.config.defectPrefix;
    const last = prefix ? prefix.slice(-1) : "";
    if (last !== "") out.add(last);
  }
  return [...out];
}

/**
 * registerRefs registers hover, definition, document links and completion, and registers completion
 * again whenever a project's defect prefix gives it a new trigger
 * character. It also registers gantry.openFile, one of the two commands
 * the hover card links; panel.ts registers the other, gantry.open.
 */
export function registerRefs(projects: Projects): vscode.Disposable {
  const providers = new RefProviders(projects);
  const subscriptions: vscode.Disposable[] = [
    vscode.languages.registerHoverProvider(SELECTOR, providers),
    vscode.languages.registerDefinitionProvider(SELECTOR, providers),
    vscode.languages.registerDocumentLinkProvider(SELECTOR, providers),
    vscode.workspace.onDidCloseTextDocument((doc) => providers.drop(doc)),
    vscode.commands.registerCommand(OPEN_FILE_COMMAND, (arg: unknown) => openRecord(projects, arg)),
  ];

  let completion: vscode.Disposable | undefined;
  let registeredFor = "";
  let version = 0;
  const register = async (): Promise<void> => {
    const mine = ++version;
    const models = new Map<Project, Model>();
    for (const p of projects.all()) {
      const m = await projects.model(p).catch(() => undefined);
      if (m) models.set(p, m);
    }
    if (mine !== version) return;
    const chars = triggers(projects, models);
    const key = chars.join("");
    if (key === registeredFor) return;
    registeredFor = key;
    completion?.dispose();
    completion = vscode.languages.registerCompletionItemProvider(SELECTOR, providers, ...chars);
  };
  void register();
  // A project added or removed, or a gantry.yaml edited (its defect ID
  // prefix can change), can change the trigger characters. The edit
  // drops the model first, so the prefix read is the new one.
  const reconfigure = () => {
    for (const p of projects.all()) projects.invalidate(p);
    void register();
  };
  const configs = vscode.workspace.createFileSystemWatcher(CONFIG_GLOB);
  subscriptions.push(
    projects.onDidChange(() => void register()),
    configs,
    configs.onDidChange(reconfigure),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (e.document.uri.path.endsWith("/gantry.yaml")) reconfigure();
    }),
  );

  return {
    dispose: () => {
      version++;
      completion?.dispose();
      for (const d of subscriptions) d.dispose();
    },
  };
}

/**
 * openRecord opens the file a command link names. The link is one the
 * extension built (its JSON argument list arrives as the arguments), but
 * the argument is still checked: a string that is a file in a project, or
 * nothing happens.
 */
export async function openRecord(projects: Projects, arg: unknown): Promise<void> {
  if (typeof arg !== "string") return;
  const uri = vscode.Uri.parse(arg);
  if (!projects.projectFor(uri)) return;
  await vscode.window.showTextDocument(uri);
}
