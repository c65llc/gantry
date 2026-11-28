// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What the integration suites share: the running extension's API,
// waiting on what the editor shows, and a scripted Ui for the commands.

import * as vscode from "vscode";

import type { Choice, InputOptions, PickOptions, Ui } from "../../../src/commands.ts";
import type { GantryApi } from "../../../src/extension.ts";

/** api activates the extension, if it is not yet, and waits for its first lint of every project. */
export async function api(): Promise<GantryApi> {
  const ext = vscode.extensions.getExtension<GantryApi>("c65llc.gantry-vscode");
  if (!ext) throw new Error("the extension is not installed in the test host");
  const gantry = await ext.activate();
  await gantry.diagnostics.settled();
  return gantry;
}

/** fileIn is the file at the slash path rel under the folder root. */
export function fileIn(root: string, rel: string): vscode.Uri {
  return vscode.Uri.joinPath(vscode.Uri.file(root), ...rel.split("/"));
}

/** gantry is the gantry findings on uri, as the Problems panel shows them. */
export function gantry(uri: vscode.Uri): vscode.Diagnostic[] {
  return vscode.languages.getDiagnostics(uri).filter((d) => d.source === "gantry");
}

/** rule is d's rule ID: the value of its code. */
export function rule(d: vscode.Diagnostic): string {
  return typeof d.code === "object" ? String(d.code.value) : String(d.code);
}

/**
 * waitFor polls ok every 25 ms until it holds and resolves with how long
 * that took, or rejects after timeoutMs with what.
 */
export async function waitFor(what: string, ok: () => boolean, timeoutMs: number): Promise<number> {
  const start = Date.now();
  for (;;) {
    if (ok()) return Date.now() - start;
    if (Date.now() - start > timeoutMs) throw new Error(`timed out after ${timeoutMs} ms waiting for ${what}`);
    await new Promise((r) => setTimeout(r, 25));
  }
}

/** sleep waits ms, for a test that checks nothing arrives. */
export function sleep(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms));
}

/** open opens the file at uri in an editor and returns its document. */
export async function open(uri: vscode.Uri): Promise<vscode.TextDocument> {
  const doc = await vscode.workspace.openTextDocument(uri);
  await vscode.window.showTextDocument(doc);
  return doc;
}

/** inside is the position `delta` characters after the first `token` in doc. */
export function inside(doc: vscode.TextDocument, token: string, delta = 1): vscode.Position {
  const at = doc.getText().indexOf(token);
  if (at < 0) throw new Error(`${token} is not in ${doc.uri.toString()}`);
  return doc.positionAt(at + delta);
}

/** hoverMarkdown is the Markdown strings every hover provider returns at pos. */
export async function hoverMarkdown(uri: vscode.Uri, pos: vscode.Position): Promise<vscode.MarkdownString[]> {
  const hovers = await vscode.commands.executeCommand<vscode.Hover[]>("vscode.executeHoverProvider", uri, pos);
  return hovers
    .flatMap((h) => h.contents)
    .filter((c): c is vscode.MarkdownString => typeof c !== "string" && "value" in c);
}

/** gantryHover is the text of the Gantry card at pos, or undefined when there is none. */
export async function gantryHover(uri: vscode.Uri, pos: vscode.Position): Promise<vscode.MarkdownString | undefined> {
  return (await hoverMarkdown(uri, pos)).find((m) => m.value.includes("command:gantry.open"));
}

/** plain is a card's words as its reader sees them: Markdown escapes, bold marks and non-breaking spaces undone. */
export function plain(md: string): string {
  return md.replaceAll("&nbsp;", " ").replace(/\\(.)/g, "$1").replaceAll("**", "");
}

/** completions is the labels of the completion items at pos that are record references. */
export async function completions(uri: vscode.Uri, pos: vscode.Position, trigger?: string): Promise<vscode.CompletionItem[]> {
  const list = await vscode.commands.executeCommand<vscode.CompletionList>(
    "vscode.executeCompletionItemProvider",
    uri,
    pos,
    trigger,
  );
  return list.items.filter((i) => i.kind === vscode.CompletionItemKind.Reference);
}

/** label is an item's label as a string. */
export function label(i: vscode.CompletionItem): string {
  return typeof i.label === "string" ? i.label : i.label.label;
}

/**
 * An answer a Script gives: the value or label of the choice to pick, the
 * values of the choices to pick in that order, the text to type, or for a
 * confirmation, whether to apply (or a function deciding, which can look
 * at the editor and the disk while the preview is open).
 */
export type Answer = string | string[] | boolean | ((detail: string) => boolean | Promise<boolean>);

/** One question a Script was asked. */
export interface Asked {
  kind: "pickOne" | "pickMany" | "input" | "confirm" | "chooseFile";
  /** The pick's placeholder, the input's prompt or the confirmation's message. */
  text: string;
}

/**
 * Script is a Ui that answers from a list, in order, and records what it
 * was asked and told. A question with no answer left, or an answer that is
 * not among the choices, fails the command.
 */
export class Script implements Ui {
  readonly asked: Asked[] = [];
  readonly infos: string[] = [];
  readonly errors: { message: string; actions: string[] }[] = [];
  readonly confirms: { message: string; detail: string }[] = [];
  private readonly answers: Answer[];
  private readonly file: vscode.Uri | undefined;

  constructor(answers: Answer[], file?: vscode.Uri) {
    this.answers = [...answers];
    this.file = file;
  }

  /** left is the answers not yet given. */
  get left(): number {
    return this.answers.length;
  }

  private next(kind: Asked["kind"], text: string): Answer {
    this.asked.push({ kind, text });
    const a = this.answers.shift();
    if (a === undefined) throw new Error(`no answer left for ${kind} "${text}"`);
    return a;
  }

  async pickOne<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T> | undefined> {
    const a = this.next("pickOne", opts.placeHolder ?? opts.title);
    const hit = items.find((i) => i.value === a || i.label === a);
    if (!hit) throw new Error(`no choice ${String(a)} for "${opts.placeHolder}": ${items.map((i) => i.label).join(" | ")}`);
    return hit;
  }

  async pickMany<T>(items: Choice<T>[], opts: PickOptions): Promise<Choice<T>[] | undefined> {
    const a = this.next("pickMany", opts.placeHolder ?? opts.title);
    if (!Array.isArray(a)) throw new Error(`a many-pick needs a list, not ${String(a)}`);
    return a.map((v) => {
      const hit = items.find((i) => i.value === v);
      if (!hit) throw new Error(`no choice ${v} for "${opts.placeHolder}": ${items.map((i) => i.label).join(" | ")}`);
      return hit;
    });
  }

  async input(opts: InputOptions): Promise<string | undefined> {
    const a = this.next("input", opts.prompt);
    if (typeof a !== "string") throw new Error(`an input needs text, not ${String(a)}`);
    const bad = opts.validate?.(a);
    if (bad) throw new Error(`"${a}" refused: ${bad}`);
    return a;
  }

  async confirm(message: string, detail: string): Promise<boolean> {
    this.confirms.push({ message, detail });
    const a = this.next("confirm", message);
    if (typeof a === "function") return a(detail);
    if (typeof a !== "boolean") throw new Error(`a confirmation needs true or false, not ${String(a)}`);
    return a;
  }

  async chooseFile(): Promise<vscode.Uri | undefined> {
    this.asked.push({ kind: "chooseFile", text: "" });
    return this.file;
  }

  info(message: string): void {
    this.infos.push(message);
  }

  async error(message: string, ...actions: string[]): Promise<string | undefined> {
    this.errors.push({ message, actions });
    return undefined;
  }
}
