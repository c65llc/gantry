// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The part of the vscode API that host.ts and projects.ts use, over an
// in-memory file system, so their unit tests run under Vitest. Only file:
// URIs on POSIX paths; disk holds each file's bytes by absolute path.

import { posix } from "node:path";

export const disk = new Map<string, Uint8Array>();

/** The arguments of each workspace.findFiles call. */
export const findFilesCalls: [string, string | undefined][] = [];

/** How long each next findFiles call takes to answer, in ms; it lists the disk when called. */
export const findFilesDelays: number[] = [];

export class Uri {
  readonly authority = "";
  readonly scheme: string;
  readonly path: string;
  private constructor(scheme: string, path: string) {
    this.scheme = scheme;
    this.path = path;
  }
  static file(path: string): Uri {
    return new Uri("file", posix.normalize(path));
  }
  static joinPath(base: Uri, ...parts: string[]): Uri {
    return new Uri(base.scheme, posix.join(base.path, ...parts));
  }
  get fsPath(): string {
    return this.path;
  }
  /** parse keeps any URI whole, as a path: enough for the docs links diagnostics.ts makes. */
  static parse(value: string): Uri {
    return new Uri("parsed", value);
  }
  toString(): string {
    return this.scheme === "parsed" ? this.path : `${this.scheme}://${this.path}`;
  }
}

export const FileType = { Unknown: 0, File: 1, Directory: 2, SymbolicLink: 64 } as const;
type FileType = (typeof FileType)[keyof typeof FileType];

export class EventEmitter<T> {
  private listeners = new Set<(e: T) => void>();
  readonly event = (listener: (e: T) => void) => {
    this.listeners.add(listener);
    return { dispose: () => this.listeners.delete(listener) };
  };
  fire(e: T): void {
    for (const l of this.listeners) l(e);
  }
  dispose(): void {
    this.listeners.clear();
  }
}

/** The entries directly in dir, as readDirectory gives them. */
function entries(dir: string): [string, FileType][] {
  const prefix = dir.endsWith("/") ? dir : `${dir}/`;
  const out = new Map<string, FileType>();
  for (const path of disk.keys()) {
    if (!path.startsWith(prefix)) continue;
    const [name, ...rest] = path.slice(prefix.length).split("/");
    if (name) out.set(name, rest.length > 0 ? FileType.Directory : FileType.File);
  }
  if (out.size === 0) throw new Error(`ENOENT: ${dir}`);
  return [...out];
}

export const workspace = {
  fs: {
    readDirectory: async (uri: Uri) => entries(uri.path),
    readFile: async (uri: Uri) => {
      const data = disk.get(uri.path);
      if (!data) throw new Error(`ENOENT: ${uri.path}`);
      return data;
    },
  },
  /** Only the include glob projects.ts passes, **\/gantry.yaml, and its exclude. */
  findFiles: async (include: string, exclude?: string) => {
    findFilesCalls.push([include, exclude]);
    if (include !== "**/gantry.yaml") throw new Error(`the stub cannot glob ${include}`);
    const found = [...disk.keys()]
      .filter((p) => p.endsWith("/gantry.yaml"))
      .filter((p) => exclude !== "**/node_modules/**" || !p.split("/").includes("node_modules"))
      .map((p) => Uri.file(p));
    await new Promise((r) => setTimeout(r, findFilesDelays.shift() ?? 0));
    return found;
  },
};

// What diagnostics.ts uses: the document and watcher events (fired by the
// tests), the open documents, and a DiagnosticCollection that records
// every set and delete.

export const DiagnosticSeverity = { Error: 0, Warning: 1, Information: 2, Hint: 3 } as const;

export class Range {
  readonly start: { line: number; character: number };
  readonly end: { line: number; character: number };
  constructor(sl: number, sc: number, el: number, ec: number) {
    this.start = { line: sl, character: sc };
    this.end = { line: el, character: ec };
  }
}

export class Diagnostic {
  source?: string;
  code?: string | { value: string; target: Uri };
  readonly range: Range;
  readonly message: string;
  readonly severity: number;
  constructor(range: Range, message: string, severity: number) {
    this.range = range;
    this.message = message;
    this.severity = severity;
  }
}

/** A stand-in TextDocument: what diagnostics.ts reads of one. */
export interface StubDocument {
  uri: Uri;
  isDirty: boolean;
  getText(): string;
}

export const events = {
  open: new EventEmitter<StubDocument>(),
  change: new EventEmitter<{ document: StubDocument }>(),
  save: new EventEmitter<StubDocument>(),
  close: new EventEmitter<StubDocument>(),
  create: new EventEmitter<Uri>(),
  changeOnDisk: new EventEmitter<Uri>(),
  delete: new EventEmitter<Uri>(),
};

/** workspace.textDocuments: the tests put their open documents here. */
export const textDocuments: StubDocument[] = [];

/** Every collection created, and its contents by URI string. */
export const collections: { name: string; items: Map<string, Diagnostic[]>; history: [string, string[]][] }[] = [];

export const languages = {
  createDiagnosticCollection(name: string) {
    const record = { name, items: new Map<string, Diagnostic[]>(), history: [] as [string, string[]][] };
    collections.push(record);
    return {
      set(uri: Uri, list: Diagnostic[]) {
        record.items.set(uri.toString(), list);
        record.history.push([uri.toString(), list.map((d) => d.message)]);
      },
      delete(uri: Uri) {
        record.items.delete(uri.toString());
        record.history.push([uri.toString(), []]);
      },
      dispose() {
        record.items.clear();
      },
    };
  },
};

Object.assign(workspace, {
  textDocuments,
  onDidOpenTextDocument: events.open.event,
  onDidChangeTextDocument: events.change.event,
  onDidSaveTextDocument: events.save.event,
  onDidCloseTextDocument: events.close.event,
  createFileSystemWatcher: () => ({
    onDidCreate: events.create.event,
    onDidChange: events.changeOnDisk.event,
    onDidDelete: events.delete.event,
    dispose: () => undefined,
  }),
});

/**
 * MarkdownString as VS Code's: appendText escapes Markdown's specials the
 * way vscode's own appendText does, and the flags default to untrusted.
 */
export class MarkdownString {
  value = "";
  isTrusted?: boolean | { enabledCommands: string[] } | undefined;
  supportHtml?: boolean | undefined;
  appendText(text: string): this {
    this.value += text
      .replace(/[\\`*_{}[\]()#+\-!~]/g, "\\$&")
      .replace(/([ \t]+)/g, (_m, spaces: string) => "&nbsp;".repeat(spaces.length))
      .replace(/>/g, "\\>")
      .replace(/\n/g, "\n\n");
    return this;
  }
  appendMarkdown(text: string): this {
    this.value += text;
    return this;
  }
}

/** The URIs window.showTextDocument was asked to open. */
export const shown: string[] = [];

/** Each notification window showed: its kind, its text and its buttons. */
export const notifications: { kind: "info" | "error"; message: string; items: string[] }[] = [];

/** The button the next notifications are answered with; undefined dismisses them. */
export const answer: { item: string | undefined } = { item: undefined };

export const window = {
  showTextDocument: async (uri: Uri) => {
    shown.push(uri.toString());
  },
  showInformationMessage: async (message: string, ...items: string[]) => {
    notifications.push({ kind: "info", message, items });
    return answer.item;
  },
  showErrorMessage: async (message: string, ...items: string[]) => {
    notifications.push({ kind: "error", message, items });
    return answer.item;
  },
};

/** The commands registered, by ID. */
export const registered = new Map<string, (...args: unknown[]) => unknown>();

export const commands = {
  registerCommand: (id: string, fn: (...args: unknown[]) => unknown) => {
    registered.set(id, fn);
    return { dispose: () => registered.delete(id) };
  },
};

// Whether the workspace is trusted: the tests set it.
Object.assign(workspace, { isTrusted: true });
