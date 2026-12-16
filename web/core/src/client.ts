// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The request/response/restart logic, independent of how the worker is
// hosted: the browser's module Worker (index.ts) and the tests'
// worker_threads shim are both a TransportFactory.

import type { FnName, FromWorker, ToWorker } from "./protocol.ts";
import type {
  AgentCatalog,
  AgentResult,
  CaptureInput,
  CaptureOptions,
  CaptureResult,
  EditOp,
  EditResult,
  FidelityOptions,
  FidelityResult,
  Files,
  GenerateResult,
  Head,
  LintOptions,
  LintResult,
  Model,
  QueryRecord,
  Ref,
  RuleInfo,
  ScopeResult,
  TestSymbol,
} from "./types.ts";

/** Gantry's core, each call answered by gantry.wasm in a worker. */
export interface GantryCore {
  /**
   * Which of a folder's files the project uses, so a host reads only those.
   * files is the folder as listed: gantry.yaml (and starboard.yaml, airframe.yaml) read,
   * the rest present with or without contents. Call it twice: when
   * `${content}/evidence/manifest.yaml` is listed, read it into the listing
   * and call scope again, so heads names the frames' blobs. Read each of
   * read in full and each of heads to its first 1024 bytes.
   */
  scope(files: Files): Promise<ScopeResult>;
  /**
   * Lint as `gantry lint` does: strict also fails on warnings, and base
   * (with ancestor, the merge-base) runs the history rules as `--base` does.
   */
  lint(files: Files, opts?: LintOptions): Promise<LintResult>;
  /** The files `gantry fmt` would rewrite, in canonical form. */
  format(files: Files): Promise<Record<string, string>>;
  /**
   * The files `gantry init --profile` writes into an empty folder, for New
   * Project: gantry.yaml, a .gitkeep per kind of record, .gitattributes and
   * the generated pages. No profile is "minimal"; an unknown one rejects.
   */
  init(profile?: string): Promise<Files>;
  /** What `gantry generate` would write and remove. */
  generate(files: Files): Promise<GenerateResult>;
  /** The rulings, defects, passes, primers and frames, as far as they loaded. */
  model(files: Files): Promise<Model>;
  /** The records expr selects, as `gantry query --json` prints them. */
  query(files: Files, expr: string): Promise<QueryRecord[]>;
  /** Applies ops in order, all or none; returns the changed files and their lint. */
  edit(files: Files, ops: EditOp[]): Promise<EditResult>;
  /** Every lint rule, as `gantry rules --json` lists them. */
  rules(): Promise<RuleInfo[]>;
  /**
   * The references in text, in order, as lint finds them in a record:
   * @kind:id references and bare defect IDs (defectPrefix and digits; an
   * empty prefix finds none). markdown skips code spans and fenced blocks,
   * as lint does in a record file; pass false for a source file, whose
   * comments count whatever their backticks. Offsets are UTF-16 units.
   */
  refs(text: string, defectPrefix: string, markdown: boolean): Promise<Ref[]>;
  /**
   * The tests declared in text, the test file at path, found as lint's
   * symbol index finds them, each with its 0-based line. platform is the
   * platform whose test globs matched path; "" (no platform's) gives [].
   */
  symbols(path: string, text: string, platform: string): Promise<TestSymbol[]>;
  /**
   * `gantry evidence add` as a pure call: records each input as a frame in
   * files, as the CLI does, with the same bytes. Returns the manifest's new
   * text (files) and the new blobs (blobs, base64) for the host to write.
   * A refusal (an unknown platform, a label taken, ...) rejects with
   * GantryError, whose message is the CLI's finding text.
   */
  capture(files: Files, inputs: CaptureInput[], options: CaptureOptions, head: Head): Promise<CaptureResult>;
  /**
   * `gantry fidelity` as a pure call, writing nothing. Call it with images
   * null for the result's needs (the comps and capture blobs to read),
   * then with each of those the host could read, base64, by path: a file
   * left out is one that does not exist.
   */
  fidelity(files: Files, images: Record<string, string> | null, options?: FidelityOptions): Promise<FidelityResult>;
  /** Stops the worker and rejects what is in flight; a later call starts a new one. */
  /** The agent chat panel's tools: the MCP server's, less gantry_evidence_add (no blobs or git in the page). */
  agentTools(): Promise<AgentCatalog>;
  /**
   * Runs one of agentTools' tools on files, as the MCP server would on a
   * folder, and returns its result, the files it would change and the
   * edits it made. Nothing is written.
   */
  agentCall(files: Files, name: string, args: unknown): Promise<AgentResult>;
  close(): void;
}

/** Core refused the call, such as for an invalid path; the worker is fine. */
export class GantryError extends Error {
  override name = "GantryError";
}

/** The worker died, failed to load the module, or the module exited; the call never finished. */
export class GantryCrashError extends Error {
  override name = "GantryCrashError";
}

/** What a transport reports back to the client. */
export interface TransportEvents {
  message(msg: FromWorker): void;
  /** The worker is unusable: it errored, exited, or could not start. */
  crash(error: Error): void;
}

/** A started worker; the factory has already sent it its InitMessage. */
export interface Transport {
  post(msg: ToWorker): void;
  terminate(): void;
}

export type TransportFactory = (events: TransportEvents) => Transport;

interface Pending {
  resolve(value: unknown): void;
  reject(error: Error): void;
}

export interface ClientOptions {
  /**
   * How long, in ms, a worker with calls in flight may go without sending
   * anything before it is taken for hung and treated as crashed. 0 turns
   * the watchdog off.
   *
   * The module runs each call synchronously, so it cannot report progress
   * mid-call; silence is the only sign of a hang, and the wait has to
   * outlast the slowest real call. So: the watchdog is not armed until a
   * worker has answered once (fetching and compiling the module, however
   * slow the link, never trips it); the wait restarts on every reply (a
   * queue of slow calls is not cut short); and the default is ten minutes,
   * far past any lint or edit of a real project, so only a module that has
   * stopped is caught.
   */
  timeoutMs?: number;
}

/** The default ClientOptions.timeoutMs: ten minutes. */
export const DEFAULT_TIMEOUT_MS = 600_000;

/**
 * createClient returns a GantryCore over workers from spawn. It starts
 * one on the first call, gives every call the next id and settles it with
 * the reply of that id. When the worker crashes, or, once its module is
 * up, goes silent for timeoutMs with calls in flight, it is terminated, every call in flight
 * is rejected with GantryCrashError, and the next call starts a fresh
 * worker. Events from a replaced worker are ignored.
 */
export function createClient(spawn: TransportFactory, opts: ClientOptions = {}): GantryCore {
  const timeoutMs = opts.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  // The live worker's slot; a replaced worker's events find it changed.
  // loaded: the worker has answered once, so its module is up and the watchdog may run.
  let current: { transport?: Transport; loaded?: boolean } | undefined;
  const pending = new Map<number, Pending>();
  let nextId = 1;
  let watchdog: ReturnType<typeof setTimeout> | undefined;

  /** watch (re)starts the wait for the worker while calls are in flight, and stops it otherwise. */
  function watch(): void {
    clearTimeout(watchdog);
    watchdog = undefined;
    const slot = current;
    if (timeoutMs <= 0 || pending.size === 0 || !slot?.loaded) return;
    watchdog = setTimeout(() => {
      if (current !== slot) return;
      const error = new Error(`no reply in ${timeoutMs} ms`);
      stop(new GantryCrashError(`gantry core crashed: ${error.message}`, { cause: error }));
    }, timeoutMs);
  }

  function stop(error: Error): void {
    current?.transport?.terminate();
    current = undefined;
    const calls = [...pending.values()];
    pending.clear();
    watch();
    for (const call of calls) call.reject(error);
  }

  function worker(): Transport {
    if (current?.transport) return current.transport;
    const slot: { transport?: Transport; loaded?: boolean } = {};
    const live = () => current === slot;
    const crash = (error: Error) => {
      if (live()) stop(new GantryCrashError(`gantry core crashed: ${error.message}`, { cause: error }));
    };
    current = slot; // before spawn, so an event it sends synchronously counts
    try {
      slot.transport = spawn({
        message(msg) {
          if (!live()) return;
          slot.loaded = true;
          if (msg.type === "crash") {
            crash(new Error(msg.error));
            return;
          }
          const call = pending.get(msg.id);
          if (!call) return;
          pending.delete(msg.id);
          watch();
          if (msg.ok) call.resolve(msg.value);
          else call.reject(new GantryError(msg.error));
        },
        crash,
      });
    } catch (err) {
      if (live()) current = undefined;
      throw err;
    }
    if (!live()) {
      slot.transport.terminate(); // it crashed while starting; stop could not reach it
      throw new GantryCrashError("gantry core crashed while starting");
    }
    return slot.transport;
  }

  function call<T>(fn: FnName, args: Record<string, unknown>): Promise<T> {
    let arg: string;
    try {
      arg = JSON.stringify(args);
    } catch (err) {
      return Promise.reject(new GantryError(`${fn}: the arguments cannot be encoded as JSON`, { cause: err }));
    }
    return new Promise<T>((resolve, reject) => {
      const id = nextId++;
      pending.set(id, { resolve: resolve as (value: unknown) => void, reject });
      try {
        worker().post({ type: "call", id, fn, arg });
        if (pending.size === 1) watch(); // the first in flight; later ones wait on the replies before them
      } catch (err) {
        pending.delete(id);
        reject(err instanceof Error ? err : new Error(String(err)));
      }
    });
  }

  return {
    scope: (files) => call("scope", { files }),
    lint: (files, opts = {}) => {
      const args: Record<string, unknown> = { files, strict: opts.strict ?? false };
      // An absent base skips the history rules; an empty one is base-empty.
      if (opts.base !== undefined) args["base"] = opts.base;
      if (opts.ancestor !== undefined) args["ancestor"] = opts.ancestor;
      if (opts.paths !== undefined) args["paths"] = opts.paths;
      return call("lint", args);
    },
    format: (files) => call("format", { files }),
    generate: (files) => call("generate", { files }),
    init: (profile = "") => call("init", { profile }),
    model: (files) => call("model", { files }),
    query: (files, expr) => call("query", { files, expr }),
    edit: (files, ops) => call("edit", { files, ops }),
    rules: () => call("rules", {}),
    refs: (text, defectPrefix, markdown) => call("refs", { text, defectPrefix, markdown }),
    symbols: (path, text, platform) => call("symbols", { path, text, platform }),
    capture: (files, inputs, options, head) => call("capture", { files, inputs, options, head }),
    fidelity: (files, images, options = {}) => call("fidelity", { files, images, options }),
    agentTools: () => call("agentTools", {}),
    agentCall: (files, name, args) => call("agentCall", { files, name, args: args ?? {} }),
    close: () => stop(new Error("gantry core closed")),
  };
}
