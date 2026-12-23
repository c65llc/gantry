// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A stand-in for the desktop app's Rust side, for the e2e tests alone (the
// e2e hook's chunk): it answers the commands the tauri host sends, as
// web/desktop/src-tauri/src/main.rs does, over files held in memory, and
// lets a test send the events Rust sends (capture-dropped, capture-ready,
// files-changed). So the PWA runs its desktop path in a plain browser: the
// real TauriHost, its guards, core.capture and the Ingest prompt, with only
// the file I/O stood in for.

import type { Bridge } from "./host/tauri.ts";

const enc = new TextEncoder();
const dec = new TextDecoder();

function toBase64(bytes: Uint8Array): string {
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

function fromBase64(data: string): Uint8Array {
  return Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
}

/** What the app wrote: each text file's text, and each blob's bytes as base64, as they stand now. */
export interface Written {
  files: Record<string, string>;
  blobs: Record<string, string>;
}

/** StubDesktop is one opened root (id 0) of files in memory, and the events sent to the page. */
export class StubDesktop {
  private captureWatchName: string | null = "captures";
  private files = new Map<string, { bytes: Uint8Array; mtime: number }>();
  private listeners = new Map<string, Set<(e: { payload: unknown }) => void>>();
  private clock = 1;
  private readonly written: Written = { files: {}, blobs: {} };
  private readonly name: string;
  private readonly commit: string;

  /** The files as git has them: none until commit. */
  private committed = new Map<string, Uint8Array>();

  constructor(files: Record<string, string>, name: string, commit: string) {
    this.name = name;
    this.commit = commit;
    for (const [path, text] of Object.entries(files)) this.put(path, enc.encode(text));
  }

  private put(path: string, bytes: Uint8Array): void {
    this.files.set(path, { bytes, mtime: this.clock++ });
  }

  /** emit sends event to the page, as Rust's emit does. */
  emit(event: string, payload: unknown): void {
    for (const h of this.listeners.get(event) ?? []) h({ payload });
  }

  /** commitAll has git hold every file as it is now. */
  commitAll(): void {
    this.committed = new Map([...this.files].map(([path, { bytes }]) => [path, bytes]));
  }

  /** writes is what the app has written so far. */
  writes(): Written {
    return { files: { ...this.written.files }, blobs: { ...this.written.blobs } };
  }

  bridge(): Bridge {
    return {
      invoke: (cmd, args = {}) => this.invoke(cmd, args),
      listen: (event, handler) => {
        const set = this.listeners.get(event) ?? new Set();
        set.add(handler);
        this.listeners.set(event, set);
        return Promise.resolve(() => void set.delete(handler));
      },
    };
  }

  private invoke(cmd: string, a: Record<string, unknown>): Promise<unknown> {
    const path = String(a["path"] ?? "");
    const entry = this.files.get(path);
    switch (cmd) {
      case "open_dialog":
        return Promise.resolve({ rootId: 0, name: this.name });
      case "initialize_project": {
        // Rust's dialog picks an empty folder: the stand-in starts with no files.
        if (this.files.size > 0) return Promise.reject({ name: "ProjectCreationError", message: "The folder is not empty. Choose an empty folder and retry New Project." });
        for (const [p, text] of Object.entries(a["files"] as Record<string, string>)) {
          this.put(p, enc.encode(text));
          this.written.files[p] = text;
        }
        return Promise.resolve({ rootId: 0, name: this.name });
      }
      case "recents":
        return Promise.resolve([]);
      case "studio_path":
        return Promise.resolve(`/Projects/${this.name}`);
      case "git_access_state":
      case "git_access_set":
        return Promise.resolve({ denied: a["denied"] === true, locked: null, problem: null });
      case "studio_branch":
        return Promise.resolve("main");
      case "list":
        return Promise.resolve([...this.files.keys()].filter((p) => !p.split("/").some((s) => s === ".git" || s === "node_modules")).sort());
      case "read_text":
        return Promise.resolve(entry ? dec.decode(entry.bytes) : null);
      case "read_head":
        return Promise.resolve(entry ? dec.decode(entry.bytes.slice(0, Number(a["n"]))) : null);
      case "read_blob":
        return entry ? Promise.resolve(entry.bytes.slice()) : Promise.reject({ name: "NotFoundError", message: `${path} does not exist.` });
      case "stat":
        return Promise.resolve(entry ? { mtime: entry.mtime, size: entry.bytes.length } : null);
      case "write": {
        const changes = a["changes"] as Record<string, string | null>;
        const blobs = a["blobs"] as Record<string, string>;
        for (const [p, text] of Object.entries(changes)) {
          if (text === null) this.files.delete(p);
          else {
            this.put(p, enc.encode(text));
            this.written.files[p] = text;
          }
        }
        for (const [p, data] of Object.entries(blobs)) {
          this.put(p, fromBase64(data));
          this.written.blobs[p] = toBase64(fromBase64(data));
        }
        this.emit("files-changed", { rootId: 0 });
        return Promise.resolve([...Object.keys(changes), ...Object.keys(blobs)].sort());
      }
      case "git_head":
        return Promise.resolve({ commit: this.commit, dirty: false, dirtyChecked: false });
      case "refresh":
        this.emit("files-changed", { rootId: 0 });
        return Promise.resolve(null);
      case "get_watch_folder":
        return Promise.resolve(this.captureWatchName === null ? null : { name: this.captureWatchName });
      case "set_watch_folder":
        this.captureWatchName = "captures";
        return Promise.resolve({ name: this.captureWatchName });
      case "clear_watch_folder":
        this.captureWatchName = null;
        return Promise.resolve(null);
      case "cli_run": {
        // Rust's confirmation, then the CLI: doctor passes, sweep fails a gate, and evidence pull is declined.
        const ran = (code: number, stdout: string, stderr = "") => ({ command: `gantry ${String(a["action"]).replace("-", " ")}`, code, stdout, stderr, truncated: false, timedOut: false });
        if (a["action"] === "evidence-pull") return Promise.resolve(null);
        if (a["action"] === "sweep") return Promise.resolve(ran(1, "gate web-build: fail\n", "1 gate failed\n"));
        return Promise.resolve(ran(0, "gantry.yaml: ok\n"));
      }
      case "git_look":
        return Promise.resolve({ repository: true, head: null, files: Object.fromEntries((a["paths"] as string[]).map((p) => [p, this.committed.get(p) === this.files.get(p)?.bytes ? "saved" : "changed"])) });
      default:
        return Promise.reject({ name: "UnknownCommand", message: `the stand-in has no command ${cmd}` });
    }
  }
}
