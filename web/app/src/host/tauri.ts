// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The host inside the desktop app's window (web/desktop): each read and
// write is a Rust command (tauri-messages.ts), on a root the user opened
// with the folder dialog or from the recent checkouts, named by its id.
// Core runs here in the page, in the PWA's own worker; the host keeps the
// results of the core.edit and core.capture calls it made from its own
// read of the project, and writes only what they made: every edit not yet
// confirmed, together (PendingEdits, as the VS Code panel keeps them,
// web/vscode/src/panel.ts), or one capture. Rust re-checks the deletion
// and partial-head rules and confines every path to the root.
//
// Loaded only in the desktop app (store.ts imports it dynamically), so the
// PWA does not carry @tauri-apps/api.

import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { AIRFRAME_MAX_BYTES } from "@c65llc/gantry-core";
import type { CaptureInput, CaptureOptions, CaptureResult, EditOp, EditResult, Files, GantryCore, Head } from "@c65llc/gantry-core";

import { byteLength, checkChanges, checkPath, CONFIG_FILE, DEFAULT_CONTENT, generatedDir, KnownTexts, NoProjectError, PartialWriteError, PendingEdits, replayed, selectFiles, tidyChanges, UnknownTextError } from "./host.ts";
import type { Host, Replayed, SaveAbout, Stamp, Tidy } from "./host.ts";
import { createHistoryPort, noteSaved } from "./history-port.ts";
import type { GitHeld } from "./history-port.ts";
import type { Texts } from "../undo-steps.ts";
import {
  CAPTURE_DROPPED,
  CAPTURE_READY,
  checkArgs,
  checkCaptureDropped,
  checkCaptureReady,
  checkFilesChanged,
  checkMenuCommand,
  checkMenuOpen,
  checkRefusal,
  checkResult,
  FILES_CHANGED,
  MENU_COMMAND,
  MENU_OPEN,
} from "./tauri-messages.ts";
import type { Args, CaptureDropped, CliAction, CliRan, Command, GitHead, Opened, RecentCheckout, Results, WatchFolder } from "./tauri-messages.ts";

/** The two ends of Tauri the host needs: a command call, and an event to listen to. */
export interface Bridge {
  invoke(cmd: string, args?: Record<string, unknown>): Promise<unknown>;
  listen(event: string, handler: (e: { payload: unknown }) => void): Promise<() => void>;
}

/** tauriBridge is Tauri's own invoke and listen. */
export function tauriBridge(): Bridge {
  return {
    invoke: (cmd, args) => invoke(cmd, args),
    listen: (event, handler) => listen(event, handler),
  };
}

/** The part of core the host calls itself: scope to read, edit and capture to make what it may write. */
export type HostCore = Pick<GantryCore, "scope" | "edit" | "capture" | "format" | "generate">;

/** The warning a capture carries when the desktop app could not check for uncommitted changes. */
export const DIRTY_UNCHECKED_WARNING = "uncommitted changes were not checked: the desktop app does not run git";

/** How many of core.capture's results a host keeps, the newest, for a write to match. */
export const MAX_RESULTS = 8;

/** A write that is not, exactly, a change core worked out from the host's read. */
export class WriteRefusedError extends Error {
  override name = "WriteRefusedError";
  constructor() {
    super("The write is not a change Gantry's core worked out from the project as read, so nothing was written. Reload, then try again.");
  }
}

/** A command the desktop app refused, under the name of Rust's own refusal. */
export class DesktopError extends Error {
  override name = "DesktopError";
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

/**
 * call sends one command, its arguments checked first, and gives its
 * answer, checked against what was asked. A refusal rejects with a
 * DesktopError named as Rust named it.
 */
export async function call<C extends Command>(bridge: Bridge, cmd: C, args: Args[C]): Promise<Results[C]> {
  const sent = checkArgs(cmd, args);
  if (!sent.ok) throw new DesktopError("InvalidArgument", `Gantry did not send ${cmd}: ${sent.error}`);
  let value: unknown;
  try {
    value = await bridge.invoke(cmd, sent.value as Record<string, unknown>);
  } catch (err) {
    const r = checkRefusal(err);
    throw new DesktopError(r.name, r.message);
  }
  const got = checkResult(cmd, value);
  if (!got.ok) throw new DesktopError("InvalidAnswer", `The desktop app's answer was refused: ${got.error}`);
  return got.value;
}

/** A capture core computed: its text files (null deletes) and its base64 blobs. */
interface Result {
  files: Readonly<Record<string, string | null>>;
  blobs: Readonly<Record<string, string>>;
}

function sameMap<T>(a: Readonly<Record<string, T>>, b: Readonly<Record<string, T>>): boolean {
  const keys = Object.keys(a);
  return keys.length === Object.keys(b).length && keys.every((k) => Object.hasOwn(b, k) && b[k] === a[k]);
}

/**
 * ResultLog is the newest MAX_RESULTS captures core computed for a host. A
 * write is taken only if it equals one exactly, and each once: the app
 * never writes a capture twice (one whose write fails is computed afresh).
 */
class ResultLog {
  private list: Result[] = [];

  add(r: Result): void {
    this.list.push({ files: { ...r.files }, blobs: { ...r.blobs } });
    if (this.list.length > MAX_RESULTS) this.list.shift();
  }

  clear(): void {
    this.list = [];
  }

  find(files: Readonly<Record<string, string | null>>, blobs: Readonly<Record<string, string>>): number {
    return this.list.findIndex((r) => sameMap(r.files, files) && sameMap(r.blobs, blobs));
  }

  take(at: number): void {
    this.list.splice(at, 1);
  }
}

const decoder = new TextDecoder();

/** headOf is the first HEAD_BYTES of base64 data as text, as read_head would give it. */
function headOf(data: string, n = 1024): string {
  const bin = atob(data.slice(0, Math.ceil(n / 3) * 4));
  const bytes = Uint8Array.from(bin.slice(0, n), (c) => c.charCodeAt(0));
  return decoder.decode(bytes);
}

export interface TauriHostOptions {
  core: HostCore;
}

/** TauriHost is a Host whose files the desktop app's Rust side reads and writes, under one opened root. */
export class TauriHost implements Host {
  readonly kind = "tauri";
  readonly name: string;
  readonly canWrite = true;
  readonly rootId: number;
  readonly bridge: Bridge;
  private readonly core: HostCore;
  paths: readonly string[] = [];
  content = DEFAULT_CONTENT;
  private heads = new Set<string>();
  // The project as the host last read it, with its own writes since laid
  // over: what core computes from (with the pending edits laid over),
  // whatever files the page passes.
  private view: Files = {};
  /** The texts the page has read or core has made, which undo may put back. */
  private readonly known = new KnownTexts();
  /** What the page wrote: Rust checks that it created a file before it deletes it. */
  private readonly own = new Set<string>();
  private readonly edits = new PendingEdits();
  // The tail of the edits in flight: they run one at a time (PendingEdits.add).
  private editing: Promise<unknown> = Promise.resolve();
  private readonly results = new ResultLog();

  constructor(bridge: Bridge, opened: Opened, options: TauriHostOptions) {
    this.bridge = bridge;
    this.rootId = opened.rootId;
    this.name = opened.name;
    this.core = options.core;
  }

  private call<C extends Command>(cmd: C, args: Omit<Args[C], "rootId">): Promise<Results[C]> {
    return call(this.bridge, cmd, { ...args, rootId: this.rootId } as unknown as Args[C]);
  }

  async readAll(): Promise<Files> {
    const missing = (path: string) =>
      path === CONFIG_FILE ? new NoProjectError(this.name) : new DesktopError("NotFoundError", `${path} disappeared while Gantry read the project; reload it.`);
    const sel = await selectFiles(
      {
        list: () => this.listPaths(),
        read: async (path) => {
          const text = await this.call("read_text", { path });
          if (text === null) throw missing(path);
          return text;
        },
        readHead: async (path, n) => (await this.call("read_head", { path, n })) ?? "",
        // An Airframe file is read whole, not as a head (Rust keeps heads
        // to MAX_HEAD_BYTES and never writes one). One over the cap comes
        // back as n bytes of nothing, which core reports as too large,
        // without Rust reading it.
        readCapped: async (path, n) => {
          const s = await this.call("stat", { path });
          if (s === null) throw missing(path);
          if (s.size > AIRFRAME_MAX_BYTES) return " ".repeat(n);
          const text = await this.call("read_text", { path });
          if (text === null) throw missing(path);
          return byteLength(text) > AIRFRAME_MAX_BYTES ? " ".repeat(n) : text;
        },
      },
      (files) => this.core.scope(files),
    );
    this.content = sel.content;
    this.paths = sel.paths;
    this.heads = new Set(sel.heads);
    this.view = { ...sel.files };
    this.known.saw(sel.files);
    // A fresh read: what core worked out from the old one is stale.
    this.edits.clear();
    this.results.clear();
    return sel.files;
  }

  async read(path: string): Promise<string | null> {
    checkPath(path);
    return this.call("read_text", { path });
  }

  async readHead(path: string, n: number): Promise<string | null> {
    checkPath(path);
    return this.call("read_head", { path, n });
  }

  async readBlob(path: string): Promise<Blob | null> {
    checkPath(path);
    try {
      const bytes = await this.call("read_blob", { path });
      return new Blob([bytes as Uint8Array<ArrayBuffer>]);
    } catch (err) {
      if (err instanceof DesktopError && err.name === "NotFoundError") return null;
      throw err;
    }
  }

  async stat(path: string): Promise<Stamp | null> {
    checkPath(path);
    return this.call("stat", { path });
  }

  async listPaths(): Promise<string[]> {
    return this.call("list", {});
  }

  async listDir(dir: string): Promise<string[]> {
    checkPath(dir);
    const prefix = `${dir}/`;
    return (await this.listPaths()).filter((p) => p.startsWith(prefix));
  }

  partial(): ReadonlySet<string> {
    return this.heads;
  }

  /**
   * edit is core.edit of ops on the host's own read with every pending
   * edit laid over (files is ignored: the app's own files are that, when
   * it is honest), kept with them so they may be written together. Edits
   * run one at a time, each after the one before it is added.
   */
  edit(_files: Files, ops: EditOp[]): Promise<EditResult> {
    const run = async () => {
      const mark = this.edits.mark();
      const res = await this.core.edit(this.edits.over(this.view), ops);
      this.edits.add(res.files, mark);
      this.known.saw(res.files);
      return res;
    };
    const next = this.editing.then(run, run);
    this.editing = next.catch(() => undefined);
    return next;
  }

  /**
   * tidy is `gantry fmt` or `gantry generate` on the host's own read with
   * every pending edit laid over, kept with them as an edit is, so that a
   * write takes only what core made. Only changes under the content
   * directory are kept: Rust refuses any write outside it (fmt can format
   * gantry.yaml, at the root), and one refused file would fail the whole
   * write and every later save. `gantry fmt` formats the rest.
   */
  tidy(_files: Files, kind: Tidy): Promise<Record<string, string | null>> {
    const run = async () => {
      const mark = this.edits.mark();
      const all = await tidyChanges(this.core, this.edits.over(this.view), kind);
      const prefix = this.content === "." ? "" : `${this.content}/`;
      const changes = Object.fromEntries(Object.entries(all).filter(([path]) => path.startsWith(prefix)));
      this.edits.add(changes, mark);
      this.known.saw(changes);
      return changes;
    };
    const next = this.editing.then(run, run);
    this.editing = next.catch(() => undefined);
    return next;
  }

  /** replay is replayed of texts on the host's own read with every pending edit laid over, kept with them as an edit is. */
  replay(texts: Texts, rebuild: boolean): Promise<Replayed> {
    const run = async () => {
      const unknown = this.known.unknown(texts);
      if (unknown !== null) throw new UnknownTextError(unknown);
      const mark = this.edits.mark();
      const result = await replayed(this.core, this.edits.over(this.view), texts, rebuild, this.content);
      this.edits.add(result.files, mark);
      this.known.saw(result.files);
      return result;
    };
    const next = this.editing.then(run, run);
    this.editing = next.catch(() => undefined);
    return next;
  }

  /** learnedFrom notes the texts Rust answered of the project's History (history_texts) or git (git_version_text), which a restore may put back. */
  learnedFrom(command: string, args: Record<string, unknown> | undefined, answer: unknown): void {
    if (args?.["rootId"] !== this.rootId) return;
    const path = args["path"];
    if (command === "git_version_text" && typeof path === "string" && typeof answer === "string") this.known.saw({ [path]: answer });
    if (command !== "history_texts" || typeof answer !== "object" || answer === null) return;
    for (const side of Object.values(answer)) {
      if (typeof side !== "object" || side === null) continue;
      this.known.saw(Object.fromEntries(Object.entries(side).filter((e): e is [string, string] => typeof e[1] === "string")));
    }
  }

  /**
   * gitHeld asks Rust, which compares git's index with the file on disk:
   * "unknown" with Git access off, and "changed" when the disk does not hold
   * text, as after a write that failed.
   */
  async gitHeld(path: string, text: string): Promise<GitHeld> {
    if ((await this.read(path)) !== text) return "changed";
    const look = await createHistoryPort((cmd, args) => this.bridge.invoke(cmd, args), this.rootId).look([path]);
    return look?.files[path] ?? "unknown";
  }

  /** confirm forgets the pending edits once the app has taken the stamps of their write. */
  confirm(): void {
    this.edits.clear();
  }

  /** gitHead is the root's commit, read from its repository's files, or null outside one. */
  gitHead(): Promise<GitHead | null> {
    return this.call("git_head", {});
  }

  /**
   * capture is core.capture of inputs on the host's own read, stamped with
   * HEAD's commit (none outside a repository: core then warns), kept so its
   * files and blobs may be written. As the app cannot tell whether tracked
   * files differ from HEAD, it adds DIRTY_UNCHECKED_WARNING when it stamps
   * a commit.
   */
  async capture(inputs: CaptureInput[], options: CaptureOptions): Promise<CaptureResult> {
    const got = await this.gitHead();
    const head: Head = got ? { commit: got.commit, dirty: got.dirty } : { commit: "", dirty: false };
    const res = await this.core.capture({ ...this.view }, inputs, options, head);
    this.results.add({ files: res.files, blobs: res.blobs });
    return got && !got.dirtyChecked ? { ...res, warnings: [...res.warnings, DIRTY_UNCHECKED_WARNING] } : res;
  }

  /**
   * gone is the files changes deletes that this host never wrote and that
   * are not there: one whose creation failed before its write, which undo
   * takes back. There is nothing to refuse, and Rust checks again.
   */
  private async gone(changes: Record<string, string | null>): Promise<ReadonlySet<string>> {
    const paths = Object.keys(changes).filter((path) => changes[path] === null && !path.startsWith(generatedDir(this.content)) && !this.own.has(path));
    const stamps = await Promise.all(paths.map((path) => this.stat(path)));
    return new Set(paths.filter((_, i) => stamps[i] === null));
  }

  /**
   * write writes changes (null deletes) and blobs (base64), which must
   * equal, exactly, every edit since the last readAll or confirm together
   * (no blobs), or, with none pending, one capture since the last readAll.
   * Edits stay pending after their write, until confirm: a Save again
   * after a stat that failed writes them again, but only while each file
   * that write left still holds its text (nothing newer is written over
   * until a fresh read). A capture is forgotten
   * once written. A write that fails keeps either, for Save again.
   * checkChanges runs first; Rust checks again.
   */
  async write(changes: Record<string, string | null>, blobs: Record<string, string> = {}, about: SaveAbout = { label: "Edit", kept: [] }): Promise<void> {
    if (Object.keys(changes).length + Object.keys(blobs).length === 0) return;
    const gone = await this.gone(changes);
    checkChanges(changes, this.content, this.heads, (path) => this.own.has(path) || gone.has(path));
    for (const path of Object.keys(blobs)) {
      checkPath(path);
      if (this.heads.has(path)) throw new PartialWriteError(path);
    }
    const whole = Object.keys(blobs).length === 0 && this.edits.matches(changes);
    const at = whole || !this.edits.empty ? -1 : this.results.find(changes, blobs);
    if (!whole && at < 0) throw new WriteRefusedError();
    // Edits and captures alike are held as possibly landed before the
    // write (Rust writes file by file), by their text files: a capture's
    // blobs are new files named by their hash, not read back as text.
    if (!(await this.edits.begin(changes, (path) => this.call("read_text", { path })))) throw new WriteRefusedError();
    // Counted before the write, so one that lands part way is the app's too.
    for (const path of Object.keys(changes)) this.own.add(path);
    await this.call("write", { changes, blobs, about });
    noteSaved();
    this.edits.landed(changes);
    if (at >= 0) this.results.take(at);
    const view = { ...this.view, ...changes };
    for (const [path, data] of Object.entries(blobs)) {
      view[path] = headOf(data);
      this.heads.add(path);
    }
    this.view = Object.fromEntries(Object.entries(view).filter((e): e is [string, string] => e[1] !== null));
  }

  /** refresh asks Rust for files-changed, which runs the app's check of the files on disk. */
  async refresh(): Promise<void> {
    await this.call("refresh", {});
  }

  /**
   * runCli runs one of the CLI commands the app carries (sweep, doctor,
   * evidence pull, evidence verify) in this project; Rust asks the user
   * first, and null is their no. Files it changes arrive as files-changed.
   */
  runCli(action: CliAction): Promise<CliRan | null> {
    return this.call("cli_run", { action });
  }

  /** Returns the active capture watcher's folder name, or null if intake is off. */
  getWatchFolder(): Promise<WatchFolder | null> {
    return this.call("get_watch_folder", {});
  }

  /** Opens the operating system picker and starts intake from the selected folder. */
  setWatchFolder(): Promise<WatchFolder | null> {
    return this.call("set_watch_folder", {});
  }

  /** Stops background intake. Project captures are left on disk. */
  clearWatchFolder(): Promise<null> {
    return this.call("clear_watch_folder", {});
  }

  /**
   * onCaptures calls handle with each set of files brought in for a
   * capture: a drop onto the window (with what Rust refused of it), or a
   * file settled in this root's watch folder (or why it was not taken).
   * It gives the way to stop.
   */
  async onCaptures(handle: (incoming: CaptureDropped) => void, warn: (message: string) => void = console.warn): Promise<() => void> {
    const ignored = (error: string) => warn(`Gantry ignored an event from the desktop app: ${error}`);
    const stopDropped = await this.bridge.listen(CAPTURE_DROPPED, (e) => {
      const got = checkCaptureDropped(e.payload);
      if (got.ok) handle(got.value);
      else ignored(got.error);
    });
    let stopReady: () => void;
    try {
      stopReady = await this.bridge.listen(CAPTURE_READY, (e) => {
        const got = checkCaptureReady(e.payload);
        if (!got.ok) ignored(got.error);
        else if (got.value.rootId === this.rootId) handle({ files: got.value.files, refused: got.value.refused });
      });
    } catch (err) {
      stopDropped();
      throw err;
    }
    return () => {
      stopDropped();
      stopReady();
    };
  }

  /** onFilesChanged calls handle on each files-changed event for this root; it gives the way to stop. */
  onFilesChanged(handle: () => void, warn: (message: string) => void = console.warn): Promise<() => void> {
    return this.bridge.listen(FILES_CHANGED, (e) => {
      const got = checkFilesChanged(e.payload);
      if (!got.ok) {
        warn(`Gantry ignored an event from the desktop app: ${got.error}`);
        return;
      }
      if (got.value.rootId === this.rootId) handle();
    });
  }
}

/** The part of the app's state the external-change path drives. */
export interface Followed {
  host: { readonly value: Host | null };
  notices: { value: string | null };
  checkDisk(): Promise<boolean>;
}

/**
 * followChanges runs state's check of the files on disk (checkDisk: the
 * stamp check, and "Reloaded: changed on disk" when one moved) on each
 * files-changed event for host, while host is the project open. It gives
 * the way to stop.
 */
export function followChanges(host: TauriHost, state: Followed, warn?: (message: string) => void): Promise<() => void> {
  return host.onFilesChanged(() => {
    if (state.host.value !== host) return;
    // checkDisk turns its own failures into a notice; it never rejects.
    void state.checkDisk();
  }, warn);
}

/** openDialog asks the user for a folder (the native dialog) and gives its host, or null when they cancel. */
export async function openDialog(bridge: Bridge, options: TauriHostOptions): Promise<TauriHost | null> {
  const opened = await call(bridge, "open_dialog", {});
  return opened === null ? null : new TauriHost(bridge, opened, options);
}

/**
 * createProject has Rust ask for an empty folder (its own dialog), write
 * files (core.init's) into it and open it; null when the user cancels.
 * Rust refuses a folder that holds anything and any file outside a new
 * project's layout.
 */
export async function createProject(bridge: Bridge, files: Record<string, string>, options: TauriHostOptions): Promise<TauriHost | null> {
  const opened = await call(bridge, "initialize_project", { files });
  return opened === null ? null : new TauriHost(bridge, opened, options);
}

/** openRecentCheckout reopens a recent checkout by the path recentCheckouts gave. */
export async function openRecentCheckout(bridge: Bridge, path: string, options: TauriHostOptions): Promise<TauriHost> {
  return new TauriHost(bridge, await call(bridge, "open_recent", { path }), options);
}

/** recentCheckouts is the recent checkouts, newest first. */
export function recentCheckouts(bridge: Bridge): Promise<RecentCheckout[]> {
  return call(bridge, "recents", {});
}

/** setBadge sets the dock or taskbar badge (and, on Windows and Linux, the window title): the count of blocking defects (0 clears it) and a plain-text tooltip. */
export async function setBadge(bridge: Bridge, count: number, tooltip: string): Promise<void> {
  await call(bridge, "set_badge", { count, tooltip });
}

/** What the page does for each menu-open: the start screen's own open actions. */
export interface MenuActions {
  folder(): unknown;
  recent(path: string): unknown;
}

/**
 * onMenuOpen runs the open action each menu-open names: File → Open
 * Folder… opens the folder dialog, and a checkout chosen in Open Recent
 * opens with openRecentCheckout (Rust opens nothing a recent list does not
 * name). It gives the way to stop.
 */
export function onMenuOpen(bridge: Bridge, actions: MenuActions, warn: (message: string) => void = console.warn): Promise<() => void> {
  return bridge.listen(MENU_OPEN, (e) => {
    const got = checkMenuOpen(e.payload);
    if (!got.ok) warn(`Gantry ignored an event from the desktop app: ${got.error}`);
    else if (got.value.kind === "folder") actions.folder();
    else actions.recent(got.value.path);
  });
}

/** onMenuCommand calls handle with the id of each of the page's commands chosen from the menu bar. It gives the way to stop. */
export function onMenuCommand(bridge: Bridge, handle: (id: string) => void, warn: (message: string) => void = console.warn): Promise<() => void> {
  return bridge.listen(MENU_COMMAND, (e) => {
    const got = checkMenuCommand(e.payload);
    if (got.ok) handle(got.value.id);
    else warn(`Gantry ignored an event from the desktop app: ${got.error}`);
  });
}

/**
 * onDropped calls handle with each drop onto the window, whatever project
 * is open or none: the Open screen's way to answer a drop made before one
 * is. It gives the way to stop.
 */
export function onDropped(bridge: Bridge, handle: (dropped: CaptureDropped) => void, warn: (message: string) => void = console.warn): Promise<() => void> {
  return bridge.listen(CAPTURE_DROPPED, (e) => {
    const got = checkCaptureDropped(e.payload);
    if (got.ok) handle(got.value);
    else warn(`Gantry ignored an event from the desktop app: ${got.error}`);
  });
}

/** The event File → Close Project (⇧⌘W) sends (menu.rs): back to the start screen. */
export const MENU_CLOSE = "menu-close";

/** onMenuClose runs close for each menu-close (shell.ts closeProject); it gives the way to stop. */
export function onMenuClose(bridge: Bridge, close: () => unknown): Promise<() => void> {
  return bridge.listen(MENU_CLOSE, () => {
    close();
  });
}
