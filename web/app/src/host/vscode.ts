// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The host inside VS Code's webview (embed.tsx): each read and write is a
// message to the extension (vscode-messages.ts), which reads the project
// with the editor's unsaved buffers laid over the disk and writes through
// a WorkspaceEdit, so nothing is written behind a dirty buffer. Core is
// the extension's too: vscodeCore forwards the calls the app makes, so the
// panel and the editor share one model and the webview loads no wasm.

import type { EditOp, EditResult, Files, GantryCore, LintOptions, LintResult, Model, RuleInfo } from "@c65llc/gantry-core";

import { checkChanges, checkPath, DEFAULT_CONTENT, generatedDir } from "./host.ts";
import type { Host, Stamp, Replayed } from "./host.ts";
import type { GitHeld } from "./history-port.ts";
import type { Texts } from "../undo-steps.ts";
import { checkFromExtension, checkValue } from "./vscode-messages.ts";
import type { CoreFn, FromExtension, ReadAllResult, Request, RequestType, ToExtension, WriteResult } from "./vscode-messages.ts";

/**
 * The notice when the panel reads the project again: in VS Code the
 * change is as often a buffer typed in as a file on disk.
 */
export const EDITOR_RELOADED_NOTICE = "Reloaded: changed in the editor or on disk";

/** Distributes Omit over a union, so each request keeps its own fields. */
type WithoutId<T> = T extends unknown ? Omit<T, "id"> : never;

/** The two ends a Channel needs: VS Code's webview API and the window's message events. */
export interface ChannelEnds {
  post(msg: ToExtension): void;
  listen(handle: (data: unknown) => void): void;
  /** Where a refused message is reported. */
  warn(message: string): void;
}

/** The extension refused a request, or answered it with something other than it asked for. */
export class PanelError extends Error {
  override name = "PanelError";
}

/**
 * Channel is the webview's end of the message protocol: request sends a
 * Request and settles with the reply of its id, checked against what was
 * asked; on adds a handler for the extension's other messages. Messages
 * that fail their guard are dropped and reported through warn.
 */
export class Channel {
  private readonly ends: ChannelEnds;
  private next = 1;
  private readonly pending = new Map<number, { type: RequestType; resolve(v: unknown): void; reject(e: Error): void }>();
  private readonly handlers: ((msg: Exclude<FromExtension, { type: "reply" }>) => void)[] = [];

  constructor(ends: ChannelEnds) {
    this.ends = ends;
    ends.listen((data) => this.receive(data));
  }

  request<T>(msg: WithoutId<Request>): Promise<T> {
    const id = this.next++;
    return new Promise<T>((resolve, reject) => {
      this.pending.set(id, { type: msg.type, resolve: resolve as (v: unknown) => void, reject });
      this.ends.post({ ...msg, id } as Request);
    });
  }

  /** send posts a message that has no reply. */
  send(msg: Exclude<ToExtension, Request>): void {
    this.ends.post(msg);
  }

  on(handle: (msg: Exclude<FromExtension, { type: "reply" }>) => void): void {
    this.handlers.push(handle);
  }

  private receive(data: unknown): void {
    const checked = checkFromExtension(data);
    if (!checked.ok) {
      this.ends.warn(`Gantry ignored a message from the extension: ${checked.error}`);
      return;
    }
    const msg = checked.value;
    if (msg.type !== "reply") {
      for (const h of this.handlers) h(msg);
      return;
    }
    const call = this.pending.get(msg.id);
    if (!call) return;
    this.pending.delete(msg.id);
    if (!msg.ok) {
      const err = new PanelError(msg.error);
      // The host's own refusals keep their names, as the state reads them.
      err.name = msg.name;
      call.reject(err);
      return;
    }
    const value = checkValue(call.type, msg.value);
    if (value.ok) call.resolve(value.value);
    else call.reject(new PanelError(value.error));
  }
}

/** VscodeHost is a Host whose files the extension reads and writes. */
export class VscodeHost implements Host {
  readonly kind = "vscode";
  readonly name: string;
  readonly canWrite = true;
  private readonly channel: Channel;
  content = DEFAULT_CONTENT;
  private heads: ReadonlySet<string> = new Set();
  // Each file's text as last read or written here: a write's base, which
  // the extension compares with the editor's text before it writes.
  private seen = new Map<string, string>();

  constructor(channel: Channel, name: string) {
    this.channel = channel;
    this.name = name;
  }

  async readAll(): Promise<Files> {
    const got = await this.channel.request<ReadAllResult>({ type: "readAll" });
    this.content = got.content;
    this.heads = new Set(got.heads);
    this.seen = new Map(Object.entries(got.files).filter(([p]) => !this.heads.has(p)));
    return got.files;
  }

  async read(path: string): Promise<string | null> {
    checkPath(path);
    return this.channel.request<string | null>({ type: "read", path });
  }

  async readHead(path: string, n: number): Promise<string | null> {
    checkPath(path);
    return this.channel.request<string | null>({ type: "readHead", path, n });
  }

  async readBlob(path: string): Promise<Blob | null> {
    checkPath(path);
    const bytes = await this.channel.request<Uint8Array | null>({ type: "readBlob", path });
    return bytes === null ? null : new Blob([bytes as Uint8Array<ArrayBuffer>]);
  }

  async stat(path: string): Promise<Stamp | null> {
    checkPath(path);
    return this.channel.request<Stamp | null>({ type: "stat", path });
  }

  async listDir(dir: string): Promise<string[]> {
    checkPath(dir);
    return this.channel.request<string[]>({ type: "listDir", dir });
  }

  partial(): ReadonlySet<string> {
    return this.heads;
  }

  /**
   * edit is core.edit of ops in the extension, on its own read with this
   * panel's edits not yet confirmed laid over (files is ignored), which
   * the extension keeps so the result may be written.
   */
  edit(_files: Files, ops: EditOp[]): Promise<EditResult> {
    return this.channel.request<EditResult>({ type: "edit", ops: ops as unknown as Record<string, unknown>[] });
  }

  /** replay is replayed of texts in the extension, on its own read, for a text it has seen. The panel deletes no file: a generated page that was not there before stays, made again when rebuild, and any other deletion is refused. */
  async replay(texts: Texts, rebuild: boolean): Promise<Replayed> {
    const put: Record<string, string> = {};
    for (const [path, text] of Object.entries(texts)) {
      if (text === null && rebuild && path.startsWith(generatedDir(this.content))) continue;
      if (text === null) throw new PanelError(`Gantry's panel deletes no file; ${path} was not deleted. Delete it yourself if you meant to.`);
      put[path] = text;
    }
    return this.channel.request<Replayed>({ type: "replay", texts: put, rebuild });
  }

  /** gitHeld asks VS Code's own Git extension. */
  gitHeld(path: string, text: string): Promise<GitHeld> {
    return this.channel.request<GitHeld>({ type: "gitHeld", path, text });
  }

  /** confirm tells the extension the app took the stamps of the last write: it is final. */
  confirm(): void {
    this.channel.send({ type: "confirm" });
  }

  async write(changes: Record<string, string | null>): Promise<void> {
    checkChanges(changes, this.content, this.heads);
    const text: Record<string, string> = {};
    const base: Record<string, string | null> = {};
    for (const [path, value] of Object.entries(changes)) {
      // checkChanges lets a generated page be deleted; the panel never
      // deletes, and none of its views asks to.
      if (value === null) throw new PanelError(`Gantry's panel deletes no file; ${path} was not deleted. Delete it yourself if you meant to.`);
      text[path] = value;
      base[path] = this.seen.get(path) ?? null;
    }
    if (Object.keys(text).length === 0) return;
    const now = await this.channel.request<WriteResult>({ type: "write", changes: text, base });
    for (const [path, t] of Object.entries(now)) this.seen.set(path, t);
  }
}

/** The calls core answers in the extension, by name. */
function call<T>(channel: Channel, fn: CoreFn, args: unknown[]): Promise<T> {
  return channel.request<T>({ type: "core", fn, args });
}

function unavailable(fn: string): Promise<never> {
  return Promise.reject(new PanelError(`core.${fn} is not available in the editor's panel`));
}

/**
 * vscodeCore is a GantryCore whose model, lint, edit and rules the
 * extension's core for the project answers; the panel's views make no
 * other call, and the rest refuse.
 */
export function vscodeCore(channel: Channel): GantryCore {
  return {
    model: (files: Files) => call<Model>(channel, "model", [files]),
    lint: (files: Files, opts?: LintOptions) => call<LintResult>(channel, "lint", opts === undefined ? [files] : [files, opts]),
    edit: (files: Files, ops: EditOp[]) => call<EditResult>(channel, "edit", [files, ops]),
    rules: () => call<RuleInfo[]>(channel, "rules", []),
    scope: () => unavailable("scope"),
    format: () => unavailable("format"),
    generate: () => unavailable("generate"),
    init: () => unavailable("init"),
    query: () => unavailable("query"),
    refs: () => unavailable("refs"),
    symbols: () => unavailable("symbols"),
    capture: () => unavailable("capture"),
    fidelity: () => unavailable("fidelity"),
    agentTools: () => unavailable("agentTools"),
    agentCall: () => unavailable("agentCall"),
    close: () => undefined,
  };
}
