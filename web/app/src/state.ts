// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's state, as signals: the open host, its files, the model and
// lint core derives from them, and what is not yet saved or downloaded.
// Every change goes edit (in core) → files → host.write, and each write is
// preceded by a stat of the files it touches: if one changed on disk since
// it was read (an agent or an editor wrote it), the app reloads instead of
// overwriting it and says "Reloaded: changed on disk".
//
// Saves, reloads and the focus check run one at a time, in order, through
// one queue: otherwise a focus check could stat a file between a save's
// write and its re-stamp and mistake the app's own write for an outside
// one, or two edits could start from the same files and the later one
// drop the earlier. Opening a project is not queued; it bumps generation,
// and queued work checks generation after every await and stops touching
// state once it has moved on.

import { AIRFRAME_FILE, CONFIG_FILE, STARBOARD_FILE } from "@c65llc/gantry-core";
import { batch, computed, signal } from "@preact/signals";
import type { CaptureInput, CaptureOptions, CaptureResult, EditOp, Files, GantryCore, LintResult, Model, RuleInfo } from "@c65llc/gantry-core";

import { DEFAULT_CONTENT, generatedDir, HEAD_BYTES, manifestPath, replayed, skipped, tidyChanges } from "./host/host.ts";
import type { Host, Replayed, SaveAbout, Stamp, Tidy } from "./host/host.ts";
import { blockedBy, checkShown, blockedNotice, createUndoSteps, saveLabel, sides, textIn } from "./undo-steps.ts";
import type { Direction, Texts, UndoStep } from "./undo-steps.ts";

/** The part of core the state calls. */
export type StateCore = Pick<GantryCore, "edit" | "format" | "generate" | "lint" | "model" | "rules" | "scope">;

export const RELOADED_NOTICE = "Reloaded: changed on disk";

/**
 * saved: written. pending: kept for download (view-only host). reloaded: a
 * file had changed on disk, nothing written. failed: the host refused the
 * write, or a stat before or after it threw (the notice says whether the
 * write landed); the change stays in files, dirty and unsaved for retrySave.
 * discarded: another project was opened before the edit finished. An edit
 * queued while this project was read again (a check that found a change)
 * is reloaded, not discarded: the same project, nothing written.
 */
export type EditOutcome = "saved" | "pending" | "reloaded" | "failed" | "discarded";

function reason(err: unknown): string {
  return err instanceof Error && err.message ? err.message : String(err);
}

/** The notice when a write fails, with the host's reason. */
export function notSavedNotice(err: unknown): string {
  return `Not saved: ${reason(err)} Your change is kept; fix the cause, then save again.`;
}

/**
 * The notice when a write landed but the stat after it failed, so the app
 * could not take the files' new stamps. Save again reads them back.
 */
export function notConfirmedNotice(err: unknown): string {
  return (
    `Saved, not confirmed: ${reason(err)} The change reached the folder, but Gantry could not check it; ` +
    `save again to confirm.`
  );
}

/** needsRetry reports whether notice is one Save again (retrySave) answers. */
export function needsRetry(notice: string | null): boolean {
  return notice !== null && (notice.startsWith("Not saved:") || notice.startsWith("Saved, not confirmed:"));
}

/** The notice when checking the files on disk (on focus) fails, with the host's reason. */
export function checkFailedNotice(err: unknown): string {
  return (
    `Could not check the files on disk: ${reason(err)} Gantry checks again before each save; ` +
    `if this goes on, reconnect the folder.`
  );
}

/** The notice when core could not lint a project it has just read, with its reason. */
export function lintFailedNotice(err: unknown): string {
  return `Could not lint the project: ${reason(err)} Reopen it to try again.`;
}

/**
 * The ops whose record's ID core allocates from a listing: the directory,
 * under the content directory, and which of the paths under it (relative
 * to it) hold a record core counts.
 */
const ALLOCATES: Readonly<Record<string, { dir: string; counts: (rest: string) => boolean }>> = {
  "new-defect": { dir: "defects", counts: (rest) => !rest.includes("/") && rest.endsWith(".md") },
  "new-pass": { dir: "passes", counts: (rest) => /^[^/]+\/pass\.md$/.test(rest) },
};

// A stamp is mtime and size, so an outside write of the same size within
// the same mtime tick (a millisecond, or coarser on some file systems) is
// not seen: an inherent limit of stat-based change detection.
function same(a: Stamp | null, b: Stamp | null): boolean {
  return a === b || (a !== null && b !== null && a.mtime === b.mtime && a.size === b.size);
}

const headDecoder = new TextDecoder();

/** headText is the first HEAD_BYTES of base64 data as text, as a read gives an evidence blob's head. */
function headText(data: string): string {
  const bin = atob(data.slice(0, Math.ceil(HEAD_BYTES / 3) * 4));
  return headDecoder.decode(Uint8Array.from(bin.slice(0, HEAD_BYTES), (c) => c.charCodeAt(0)));
}

/**
 * leaves reports whether writing out over files changes exactly what want
 * says (path to text, null for absent) and nothing else.
 */
function leaves(files: Files, out: Record<string, string | null>, want: Record<string, string | null>): boolean {
  const now = (p: string) => (Object.hasOwn(files, p) ? (files[p] as string) : null);
  const after = (p: string) => (Object.hasOwn(out, p) ? (out[p] ?? null) : now(p));
  return (
    Object.entries(want).every(([p, text]) => after(p) === text) &&
    Object.keys(out).every((p) => Object.hasOwn(want, p) || after(p) === now(p))
  );
}

/** StaleEditError is an edit refused because its files moved on from what it expected. */
export class StaleEditError extends Error {
  constructor() {
    super("The files changed since the agent read them.");
    this.name = "StaleEditError";
  }
}

/** Where an edit was made, for undo to go back to: what the app said it was showing (StateOptions.showing). */
export interface Place {
  showing: unknown;
}

/** What the state asks the rest of the app for. */
export interface StateOptions {
  /** What is showing as an edit is asked for. */
  showing?(): unknown;
  /** Whether there is a History to send the user to. */
  hasHistory?(): boolean;
}

/** What an edit is called in Undo and History, by its op, for one that is asked for without a name of its own. */
const LABELS: Readonly<Record<string, string>> = {
  "new-ruling": "New Ruling",
  "new-defect": "New Defect",
  "new-pass": "New Pass",
  "new-primer-line": "New Primer Line",
  "rename-primer-line": "Rename Primer Line",
  answer: "Answer Ruling",
  amend: "Amend Ruling",
  "edit-defect": "Edit Defect",
  "edit-pass": "Edit Pass",
  close: "Close Defect",
};

/** labelOf names what ops do: the first of them, as the ones after it follow from it. */
function labelOf(ops: readonly EditOp[]): string {
  return LABELS[ops[0]?.op ?? ""] ?? "Edit";
}

/** heldNotice says why an edit git has the result of is not undone. */
function heldNotice(label: string, path: string): string {
  return `Can't undo ${label}: git already has ${path} as it is now. Change it with a new edit instead, so the record keeps both. Nothing was written.`;
}

/** What hears a step once it has happened, and why what is generated could not be made again; null when it was. */
export type OnStep = (step: UndoStep<Place>, unmade: string | null) => void;

/** unmadeNotice says that an undo, a redo or a restore could not make the generated pages again, why, and what to do. */
export function unmadeNotice(cause: string): string {
  return `The generated pages were left as they were: ${cause.replace(/\.$/, "")}. Fix that, then choose Generate Pages.`;
}

export function createState(core: StateCore, options: StateOptions = {}) {
  const host = signal<Host | null>(null);
  const files = signal<Files>({});
  const model = signal<Model | null>(null);
  const modelHost = signal<Host | null>(null);
  // The previous model can remain on screen during a load, but belongs to its original checkout.
  const currentModel = computed(() => modelHost.value === host.value ? model.value : null);
  const lint = signal<LintResult | null>(null);
  /** Every lint rule (core.rules), read once; the lint panel names the history rules from it. */
  const rules = signal<RuleInfo[] | null>(null);
  /** Paths changed but not yet on disk: being written, or pending download. */
  const dirty = signal<ReadonlySet<string>>(new Set());
  /** The notice the toasts show now ("Reloaded: changed on disk", a failed save), or null. */
  const notices = signal<string | null>(null);
  /**
   * A view-only host's changes not yet downloaded (Host.pending): text to
   * write, or null to delete; empty on a host that writes.
   */
  const pending = signal<Readonly<Record<string, string | null>>>({});
  /**
   * Counts each fresh read of the host (open, reload), not saves: a view
   * holding its own draft drops it when this moves, since the draft is of
   * files that are gone.
   */
  const reads = signal(0);
  // Object URLs of evidence blobs (blobURL), by path, for the project as
  // last read; revoked when the host is read afresh or closed.
  let blobs = new Map<string, Promise<string | null>>();
  /**
   * Bumped, by path, when a blob's file changes on disk under the same
   * name (refreshHeads) and its URL is forgotten: a view showing the blob
   * asks for it again, without the fresh read that would drop drafts.
   */
  const blobRevs = signal<Readonly<Record<string, number>>>({});

  /** The saved edits Undo can take back and those Redo can make again (undo-steps.ts), for the open project. */
  const steps = createUndoSteps<Place>();
  /** The last undo refused because git has the record: its notice, and the record's file, which the notice offers to open. */
  const gitHas = signal<{ notice: string; path: string } | null>(null);

  /** isGenerated reports whether path is a page core makes from the records, by the host's content directory: the model is of the files before, until they are modelled. */
  const isGenerated = (path: string) => path.startsWith(generatedDir(host.peek()?.content ?? DEFAULT_CONTENT));

  // The stamp of each file as last read or written. Files listed only for
  // checking links need no stamp. An empty file read
  // in full is stamped like any other. loaded is every path read, so an
  // unstamped one is not mistaken for a new file.
  let stamps = new Map<string, Stamp | null>();
  let loaded = new Set<string>();
  // The stamp of each evidence head (a file read only in part) as last
  // read. The app never writes one, but Git LFS can replace a pointer with
  // its image under the same name; checkDisk then reads that head again.
  let headStamps = new Map<string, Stamp | null>();
  let pathInventory: Set<string> | undefined;
  // What the app wrote, or tried to, whose stamp it could not take: a write
  // that failed part way, or a stat after a write that threw. Their stamps
  // stay as before the write; when a stat then differs, the file is read
  // back, and only text other than the app's own counts as changed on disk.
  let unverified = new Map<string, string | null>();
  // Bumped by every open, reload and close, so a late answer for an older
  // project or an older read never overwrites a newer one.
  let generation = 0;
  // The generation of an open still reading its host, if any: a queued
  // focus check or reload then has nothing to do (the open reads afresh),
  // and must not compare the old host's files or reload it over the open.
  let opening: number | null = null;
  // Changes whose write failed, kept until a later write lands.
  let unsaved: Record<string, string | null> = {};
  // The tail of the queue saves, reloads and focus checks run on.
  let tail: Promise<unknown> = Promise.resolve();

  /** serial runs task after everything queued before it, whatever they did. */
  function serial<T>(task: () => Promise<T>): Promise<T> {
    const run = tail.then(task, task);
    tail = run.catch(() => undefined);
    return run;
  }

  /** stampAll stamps the files of f read in full (files) and, apart, its evidence heads (heads). */
  async function stampAll(h: Host, f: Files): Promise<{ files: Map<string, Stamp | null>; heads: Map<string, Stamp | null> }> {
    const listed = h.partial?.() ?? new Set<string>();
    const paths = Object.keys(f);
    const got = await Promise.all(paths.map((p) => h.stat(p)));
    const full = new Map<string, Stamp | null>();
    const heads = new Map<string, Stamp | null>();
    paths.forEach((p, i) => (listed.has(p) ? heads : full).set(p, got[i] ?? null));
    return { files: full, heads };
  }

  let warming: Promise<void> | undefined;

  /**
   * warm starts core and reads its rules, once. The app calls it as it
   * starts, so that the first project opened does not wait for core's
   * worker to compile and start gantry.wasm (most of the first call's time,
   * and some hundreds of ms on a slow machine). It never rejects; after a
   * failure the next call tries again.
   */
  function warm(): Promise<void> {
    warming ??= core.rules().then(
      (r) => {
        rules.value ??= r;
      },
      () => {
        warming = undefined;
      },
    );
    return warming;
  }

  // Each derive's number: an answer is shown only if no later derive's
  // answer of the same kind has been, whatever order they come in.
  let derives = 0;
  let shownModel = 0;
  let lintRequests = 0;
  let shownLint = 0;

  async function lintFiles(f: Files, gen: number, paths = pathInventory): Promise<void> {
    const n = ++lintRequests;
    const result = await (paths === undefined ? core.lint(f) : core.lint(f, { paths: [...paths] }));
    if (gen === generation && n > shownLint) {
      shownLint = n;
      lint.value = result;
    }
  }

  /**
   * derive models and lints f, unless something newer has started
   * meanwhile. Each answer is shown as it comes: the model first, as the
   * views need only it (modelled), then lint, which takes core several
   * times as long, as it formats every file to see that it is canonical
   * (done, once both are in). The header says "Linting…" meanwhile after a
   * fresh read; after a save it shows the last lint until the new one.
   */
  function derive(f: Files, gen: number): { modelled: Promise<void>; linted: Promise<void>; done: Promise<void> } {
    const n = ++derives;
    const current = () => gen === generation;
    const modelled = core.model(f).then((m) => {
      if (current() && n > shownModel) {
        shownModel = n;
        batch(() => {
          modelHost.value = host.peek();
          model.value = m;
        });
      }
    });
    const linted = lintFiles(f, gen);
    const ruled = warm();
    return { modelled, linted, done: Promise.all([modelled, linted, ruled]).then(() => undefined) };
  }

  /** revokeBlobs forgets every blob URL handed out, once their project is gone or read afresh. */
  function revokeBlobs(): void {
    const old = blobs;
    blobs = new Map();
    blobRevs.value = {};
    for (const url of old.values()) void url.then((u) => u && URL.revokeObjectURL(u));
  }

  /**
   * blobURL is an object URL for the file at path in the open project (an
   * evidence image), or null when there is none. Each path is read once;
   * the URL stays valid until the project is read afresh or closed.
   */
  function blobURL(path: string): Promise<string | null> {
    const h = host.value;
    if (!h) return Promise.resolve(null);
    let url = blobs.get(path);
    if (!url) {
      const mine = blobs;
      url = h.readBlob(path).then(
        (blob) => {
          if (!blob) return null;
          const made = URL.createObjectURL(blob);
          // Read afresh or closed meanwhile: no one will revoke it but us.
          if (mine !== blobs) {
            URL.revokeObjectURL(made);
            return null;
          }
          return made;
        },
        () => null,
      );
      blobs.set(path, url);
    }
    return url;
  }

  /** load reads h afresh, as generation gen. */
  async function load(h: Host, gen: number): Promise<boolean> {
    const f = await h.readAll();
    const paths = h.paths;
    const s = await stampAll(h, f);
    if (gen !== generation) return false;
    // Another project's steps are not this one's; a reload keeps them, each checked against the files when its turn comes.
    if (h !== host.value) steps.clear();
    stamps = s.files;
    headStamps = s.heads;
    loaded = new Set(Object.keys(f));
    pathInventory = paths === undefined ? undefined : new Set(paths);
    unverified = new Map();
    unsaved = {};
    revokeBlobs();
    batch(() => {
      host.value = h;
      files.value = f;
      // A fresh read is linted afresh; the old lint was of other files.
      lint.value = null;
      dirty.value = new Set();
      pending.value = { ...(h.pending?.() ?? {}) };
      reads.value++;
    });
    // The project is open once it is modelled; lint follows. A lint that
    // fails then says so, as the open it no longer holds up cannot.
    const { modelled, linted, done } = derive(f, gen);
    done.catch(() => undefined);
    linted.catch((err: unknown) => {
      if (gen === generation) notices.value = lintFailedNotice(err);
    });
    await modelled;
    return true;
  }

  /** open makes h the project, replacing any open one. */
  async function open(h: Host): Promise<void> {
    const gen = ++generation;
    opening = gen;
    notices.value = null;
    try {
      await load(h, gen);
    } finally {
      if (opening === gen) opening = null;
    }
  }

  /** reloadNow reads the open host again and shows the changed-on-disk notice; callers hold the queue. */
  async function reloadNow(): Promise<void> {
    const h = host.value;
    if (!h || opening !== null) return;
    const gen = ++generation;
    if (await load(h, gen)) notices.value = RELOADED_NOTICE;
  }

  /**
   * reload reads the open host again, after any save in progress, unless
   * another project was opened (or the host read afresh) meanwhile.
   */
  function reload(): Promise<void> {
    const gen = generation;
    return serial(() => (gen === generation ? reloadNow() : Promise.resolve()));
  }

  /**
   * changedOnDisk reports whether any of paths differs from its stamp.
   * Unstamped files have no stamp to differ from. A differing file the app
   * itself wrote unverified is read back (alone, when the host can read one
   * file): holding the app's text, it takes the new stamp; holding anything
   * else, it has changed. Once generation moves past gen it stops, touching
   * nothing, and reports false; its callers check generation themselves.
   */
  async function changedOnDisk(h: Host, paths: string[], gen: number): Promise<boolean> {
    let disk: Files | undefined;
    for (const path of paths) {
      if (!stamps.has(path) && loaded.has(path) && !unverified.has(path)) continue;
      const now = await h.stat(path);
      if (gen !== generation) return false;
      if (same(now, stamps.get(path) ?? null)) continue;
      if (!unverified.has(path)) return true;
      let text: string | null;
      if (h.read) {
        text = await h.read(path);
      } else {
        disk ??= await h.readAll();
        text = Object.hasOwn(disk, path) ? (disk[path] as string) : null;
      }
      if (gen !== generation) return false;
      if (text !== unverified.get(path)) return true;
      stamps.set(path, now);
      unverified.delete(path);
    }
    return false;
  }

  /**
   * save writes changes plus any earlier unsaved ones, as generation gen
   * on host h, after checking none changed on disk. label is what a History
   * calls it. Callers hold the queue.
   */
  async function save(h: Host, gen: number, changes: Record<string, string | null>, label: string): Promise<EditOutcome> {
    const all = { ...unsaved, ...changes };
    const paths = Object.keys(all);
    // Anything that goes wrong keeps the change for retrySave and says so,
    // whether the write itself failed or a stat around it threw (access
    // revoked mid-session, say).
    const fail = (err: unknown, say = notSavedNotice): EditOutcome => {
      if (gen !== generation) return "discarded";
      unsaved = all;
      notices.value = say(err);
      return "failed";
    };
    let changed: boolean;
    try {
      changed = await changedOnDisk(h, paths, gen);
    } catch (err) {
      return fail(err);
    }
    if (gen !== generation) return "discarded";
    if (changed) {
      await reloadNow();
      return "reloaded";
    }
    // If the write fails part way (a host writes file by file) or the stat
    // after it throws, every path keeps its stamp from before the write and
    // is marked unverified: the next check reads back any whose stat moved,
    // so the app's own write is not taken for an outside one, and an
    // outside edit made meanwhile still reloads instead of being overwritten.
    const markUnverified = () => {
      if (gen === generation) for (const p of paths) unverified.set(p, all[p] ?? null);
    };
    try {
      const about: SaveAbout = { label, kept: paths.filter((p) => !isGenerated(p)) };
      await h.write(all, {}, about);
    } catch (err) {
      markUnverified();
      return fail(err);
    }
    let now: (Stamp | null)[];
    try {
      now = await Promise.all(paths.map((p) => h.stat(p)));
    } catch (err) {
      markUnverified();
      return fail(err, notConfirmedNotice);
    }
    if (gen !== generation) return "discarded";
    paths.forEach((p, i) => {
      stamps.set(p, now[i] ?? null);
      unverified.delete(p);
    });
    unsaved = {};
    // Only now is the write final: a host that keeps core's results for
    // Save again (Host.confirm) may forget them.
    h.confirm?.();
    if (needsRetry(notices.value)) notices.value = null;
    if (h.canWrite) {
      const left = new Set(dirty.value);
      for (const p of paths) {
        left.delete(p);
        if (all[p] !== null && !skipped(p)) pathInventory?.add(p);
      }
      dirty.value = left;
    } else {
      pending.value = { ...(h.pending?.() ?? {}) };
    }
    await derive(files.value, gen).done;
    return h.canWrite ? "saved" : "pending";
  }

  /**
   * listedAnew reports whether h's listing of a directory a create op among
   * ops allocates its ID from holds a record the app has not read: one an
   * agent or the CLI filed after the project was read. Core numbers a new
   * defect or pass one past the largest it is given, so from files without
   * that record it would take the record's number again (under another
   * name, which no stamp check sees). Removals do not matter: they never
   * make core reuse a number that is taken.
   */
  async function listedAnew(h: Host, ops: EditOp[]): Promise<boolean> {
    const content = model.value?.config.content;
    if (!h.listDir || content === undefined) return false;
    for (const kind of new Set(ops.map((o) => o.op))) {
      const from = ALLOCATES[kind];
      if (!from) continue;
      const dir = content === "." ? from.dir : `${content}/${from.dir}`;
      for (const path of await h.listDir(dir)) {
        if (from.counts(path.slice(dir.length + 1)) && !Object.hasOwn(files.value, path)) return true;
      }
    }
    return false;
  }

  /**
   * movedOn is the outcome of an edit whose read was replaced before it
   * wrote anything: reloaded when h is still the open project (read again,
   * which says so in the reload notice), discarded when another was opened.
   */
  function movedOn(h: Host): EditOutcome {
    return host.value === h && opening === null ? "reloaded" : "discarded";
  }

  /**
   * change queues a save of the changes make computes from the files as
   * they stand once everything before it has run. A null change deletes
   * the file. When ops allocate an ID (a new defect or pass) and their
   * directory now lists a record the app has not read, the project is read
   * afresh first ("Reloaded: changed on disk") and make computes from that.
   * A make that gives null writes nothing (discarded). landed hears the
   * change once its write has landed or been kept for Save again, before
   * anything queued after it runs.
   */
  function change(
    make: (f: Files) => Promise<Record<string, string | null> | null>,
    label: string,
    landed: (h: Host, before: Files, changes: Record<string, string | null>, outcome: EditOutcome) => void,
    ops: EditOp[] = [],
  ): Promise<EditOutcome> {
    const h = host.value;
    if (!h) return Promise.reject(new Error("No project is open; open one, then edit it."));
    let gen = generation;
    return serial(async () => {
      if (gen !== generation) return movedOn(h);
      if (await listedAnew(h, ops)) {
        if (gen !== generation) return "discarded";
        await reloadNow();
        // The read is this edit's own; anything newer still discards it.
        if (host.value !== h || opening !== null) return "discarded";
        gen = generation;
      }
      if (gen !== generation) return movedOn(h);
      const before = files.value;
      const changes = await make(before);
      if (gen !== generation) return movedOn(h);
      if (changes === null) return "discarded";
      for (const [path, text] of Object.entries(changes)) {
        if (text === null) pathInventory?.delete(path);
      }
      batch(() => {
        const merged = { ...files.value, ...changes };
        files.value = Object.fromEntries(
          Object.entries(merged).filter((e): e is [string, string] => e[1] !== null),
        );
        dirty.value = new Set([...dirty.value, ...Object.keys(changes)]);
      });
      const outcome = await save(h, gen, changes, label);
      // A write that failed is in the files too, for Save again, so it counts.
      if (host.value === h && (outcome === "saved" || outcome === "pending" || outcome === "failed")) landed(h, before, changes, outcome);
      return outcome;
    });
  }

  /** remembering gives the change's landing that records it as an undo step called label, made where the app is now. */
  function remembering(label: string): (h: Host, before: Files, changes: Record<string, string | null>) => void {
    const place: Place = { showing: options.showing?.() };
    return (_h, before, changes) => {
      steps.record({ label, before: Object.fromEntries(Object.keys(changes).map((p) => [p, textIn(before, p)])), after: { ...changes }, place });
    };
  }

  /** replay is what putting texts back in f writes (replayed), worked out by h where it writes only what it made itself. */
  function replay(h: Host | null, f: Files, texts: Texts, rebuild: boolean): Promise<Replayed> {
    return h?.replay ? h.replay(texts, rebuild) : replayed(core, f, texts, rebuild, host.peek()?.content ?? DEFAULT_CONTENT);
  }

  /** heldByGit is the first record of texts git has as it is there, staged or committed, or null. What cannot be told holds nothing up: git has lost nothing. */
  async function heldByGit(h: Host | null, texts: Texts): Promise<string | null> {
    if (!h?.gitHeld) return null;
    for (const [path, text] of Object.entries(texts)) {
      if (text === null || isGenerated(path)) continue;
      if ((await h.gitHeld(path, text).catch(() => "unknown")) === "saved") return path;
    }
    return null;
  }

  /**
   * step takes the newest step back (undo) or makes it again (redo); null
   * when there is none, or when a file it touches changed since, or git has
   * the record as the step left it, which the notice says: a decision git
   * has is amended, not taken back. That step is forgotten, the ones under
   * it stay, and nothing is written. A generated page is not held to its
   * text: the pages are made again from the records, since one the step does
   * not touch may have changed meanwhile.
   * Which step is newest is asked in the edit's own turn, so that two
   * presses in a row take back two edits. onStep hears the step once it has
   * happened, and why its pages could not be made again, if they couldn't.
   */
  async function step(dir: Direction, onStep?: OnStep): Promise<EditOutcome | null> {
    const next = steps.next(dir);
    if (!next) return null;
    const h = host.value;
    let taking: UndoStep<Place> | undefined;
    let unmade: string | null = null;
    const outcome = await change(
      async (f) => {
        const next = steps.next(dir);
        if (!next) return null;
        const path = blockedBy(dir, next, f, isGenerated);
        if (path !== null) {
          steps.drop(next);
          notices.value = blockedNotice(dir, next.label, path, options.hasHistory?.() ?? false);
          return null;
        }
        const held = dir === "undo" ? await heldByGit(h, next.after) : null;
        if (held !== null) {
          steps.drop(next);
          const notice = heldNotice(next.label, held);
          gitHas.value = { notice, path: held };
          notices.value = notice;
          return null;
        }
        const { from, to } = sides(dir, next);
        const records = Object.entries(to).filter(([p]) => !isGenerated(p));
        const isAsLeft = Object.keys(to).every((p) => textIn(f, p) === from[p]);
        // A step of pages alone is taken back as it was, since making them again would undo nothing; one that touched none leaves them be.
        const isWhole = isAsLeft && (records.length === 0 || records.length === Object.keys(to).length);
        const result = await replay(h, f, isAsLeft ? to : Object.fromEntries(records), !isWhole);
        taking = next;
        unmade = result.unmade;
        return result.files;
      },
      `${dir === "undo" ? "Undo" : "Redo"} ${next.label}`,
      () => {
        if (!taking) return;
        steps.took(dir, taking);
        onStep?.(taking, unmade);
      },
    );
    return taking ? outcome : null;
  }
  /** undo takes back the last saved edit (step). */
  const undo = (onStep?: OnStep) => step("undo", onStep);
  /** redo makes the last undone edit again (step). */
  const redo = (onStep?: OnStep) => step("redo", onStep);

  /** applyRestore gives files the older texts History or git has of them, as one change, and makes the generated pages again; the notice says when it can't. It rejects, writing nothing, when a file no longer holds its text of shown (checkShown). */
  async function applyRestore(texts: Files, shown: Files): Promise<EditOutcome> {
    const h = host.value;
    const label = saveLabel("Restore");
    let unmade: string | null = null;
    const outcome = await change(
      async (f) => {
        checkShown(f, shown, texts);
        const result = await replay(h, f, texts, true);
        unmade = result.unmade;
        return result.files;
      },
      label,
      remembering(label),
    );
    if (unmade !== null && (outcome === "saved" || outcome === "pending")) notices.value = `Restored. ${unmadeNotice(unmade)}`;
    return outcome;
  }

  /**
   * restoreProblems is what putting texts in place would do that the user
   * should know first: a record git has as it is now, which is amended
   * rather than rewritten, and what lint would report as errors and doesn't
   * now, but of the generated pages, which a restore makes again.
   */
  async function restoreProblems(texts: Files): Promise<string[]> {
    const now = files.value;
    const said = (r: LintResult) => r.diagnostics.filter((d) => d.severity === "error" && !isGenerated(d.file)).map((d) => `${d.file}: ${d.message}`);
    const [held, before, after] = await Promise.all([
      heldByGit(host.value, Object.fromEntries(Object.keys(texts).map((p) => [p, textIn(now, p)]))),
      core.lint(now),
      core.lint({ ...now, ...texts }),
    ]);
    const known = new Set(said(before));
    const fresh = [...new Set(said(after))].filter((problem) => !known.has(problem));
    return held === null ? fresh : [`${held}: git already has this as it is now. A new edit keeps both; restoring rewrites the record.`, ...fresh];
  }

  /**
   * edit runs ops through core.edit on the files as they stand once any
   * save in progress is done, checks that none of the files it changes
   * moved on disk since it was read (a file that did is reloaded, never
   * overwritten), writes them with the generated pages they make stale, and
   * lints and models the result. It gives
   * the outcome and the IDs of the records core created, which a re-read
   * (see change) can make other than a preview's. Given expected (path to
   * text, null for absent), the edit runs only on files that still hold
   * exactly that, checked after any re-read, and otherwise rejects with
   * StaleEditError and writes nothing: an agent's proposal replays only
   * onto the files it was made from. Given want too (the proposal's
   * changes), it writes only if the edit leaves exactly those: a reload
   * meanwhile (another gantry.yaml, say) could make the same edits land
   * elsewhere or read otherwise, and that is refused the same way.
   */
  async function edit(
    ops: EditOp[],
    expected?: Record<string, string | null>,
    want?: Record<string, string | null>,
  ): Promise<{ outcome: EditOutcome; created: string[] }> {
    let created: string[] = [];
    // A host that writes only what core made for it (Host.edit) runs the edit itself.
    const h = host.value;
    // The generated pages an edit makes stale are written with it, so a save
    // never leaves lint errors the person did not cause.
    const withPages: EditOp[] = [...ops, { op: "generate" }];
    const run = (f: Files) => (h?.edit ? h.edit(f, withPages) : core.edit(f, withPages));
    const label = saveLabel(labelOf(ops));
    const outcome = await change(async (f) => {
      if (expected && Object.entries(expected).some(([p, text]) => (Object.hasOwn(f, p) ? f[p] : null) !== text)) {
        throw new StaleEditError();
      }
      // A host that keeps what its edit made (Host.edit) would hold a refused
      // replay, so the replay is first tried on core alone, which keeps nothing.
      if (want && !leaves(f, (await core.edit(f, ops)).files, want)) throw new StaleEditError();
      const res = await run(f);
      created = res.created;
      return res.files;
    }, label, remembering(label), ops);
    return { outcome, created };
  }

  /**
   * tidy runs `gantry fmt` (format) or `gantry generate` (generate) on the
   * files as they stand once any save in progress is done, and saves what
   * it changes, as one change; generate also deletes obsolete generated
   * pages. A host that writes only what core made for it runs it itself.
   */
  function tidy(kind: Tidy): Promise<EditOutcome> {
    const h = host.value;
    const label = saveLabel(kind === "format" ? "Format Files" : "Generate Pages");
    return change((f) => (h?.tidy ? h.tidy(f, kind) : tidyChanges(core, f, kind)), label, remembering(label));
  }

  /** apply is edit's outcome alone. */
  async function apply(
    ops: EditOp[],
    expected?: Record<string, string | null>,
    want?: Record<string, string | null>,
  ): Promise<EditOutcome> {
    return (await edit(ops, expected, want)).outcome;
  }

  /**
   * capture records inputs as evidence frames, with options, through the
   * host's own core.capture, once any save in progress is done. Like an
   * edit it never writes over a newer file: if the evidence manifest moved
   * on disk since it was read, the project is reloaded and nothing is
   * written (reloaded). Otherwise the manifest and the new blobs are
   * written and taken into the files in place, as a save's are (the
   * manifest stamped, each blob as its head), with no fresh read, so open
   * drafts stay; the model and lint follow. It gives the outcome, and core's result
   * (the frames and warnings to show) when it wrote. A write that fails
   * rejects, and the next capture computes afresh; so does core refusing
   * the inputs or options. Only a host with capture takes one.
   */
  function capture(inputs: CaptureInput[], options: CaptureOptions): Promise<{ outcome: EditOutcome; result: CaptureResult | null }> {
    const h = host.value;
    if (!h?.capture) return Promise.reject(new Error("Captures are recorded in the desktop app; this folder is open in the browser."));
    const record = h.capture.bind(h);
    const gen = generation;
    return serial(async () => {
      if (gen !== generation) return { outcome: movedOn(h), result: null };
      if (Object.keys(unsaved).length > 0) {
        throw new Error("A change waits to be saved: Save again, in the notice, first, then record the capture.");
      }
      const manifest = manifestPath(model.value?.config.content ?? DEFAULT_CONTENT);
      const changed = await changedOnDisk(h, [manifest], gen);
      if (gen !== generation) return { outcome: movedOn(h), result: null };
      if (changed) {
        await reloadNow();
        return { outcome: "reloaded", result: null };
      }
      const result = await record(inputs, options);
      if (gen !== generation) return { outcome: movedOn(h), result: null };
      try {
        await h.write(result.files, result.blobs, { label: "Record Capture", kept: Object.keys(result.files) });
      } catch (err) {
        // Part of it may be on disk: the manifest is checked by its text next time.
        if (gen === generation && Object.hasOwn(result.files, manifest)) unverified.set(manifest, result.files[manifest] ?? null);
        throw err;
      }
      // As a save does: the manifest takes its new stamp, the blobs come in
      // as their heads (as a read gives them), and the model and lint follow.
      const written = Object.keys(result.files);
      let now: (Stamp | null)[];
      try {
        now = await Promise.all(written.map((p) => h.stat(p)));
      } catch (err) {
        if (gen === generation) for (const p of written) unverified.set(p, result.files[p] ?? null);
        throw err;
      }
      if (gen !== generation) return { outcome: "discarded", result };
      written.forEach((p, i) => {
        stamps.set(p, now[i] ?? null);
        unverified.delete(p);
      });
      const heads = Object.fromEntries(Object.entries(result.blobs).map(([p, data]) => [p, headText(data)]));
      const blobStamps = await Promise.all(Object.keys(heads).map((p) => h.stat(p).catch(() => null)));
      if (gen !== generation) return { outcome: "discarded", result };
      Object.keys(heads).forEach((p, i) => headStamps.set(p, blobStamps[i] ?? null));
      for (const p of [...written, ...Object.keys(heads)]) {
        loaded.add(p);
        if (!skipped(p)) pathInventory?.add(p);
      }
      files.value = { ...files.value, ...result.files, ...heads };
      await derive(files.value, gen).done;
      return { outcome: "saved", result };
    });
  }

  /** retrySave writes the changes a failed save kept. */
  function retrySave(): Promise<EditOutcome> {
    const h = host.value;
    if (!h) return Promise.reject(new Error("No project is open; open one, then edit it."));
    const gen = generation;
    return serial(() => (gen !== generation ? Promise.resolve<EditOutcome>("discarded") : save(h, gen, {}, "Save Again")));
  }

  /**
   * Scope the new listing with the metadata already read. A newly listed
   * input such as an ignore file or manifest will itself be in scope, so
   * a reload can then read it before selecting the rest of the project.
   */
  async function scopeChanged(previous: ReadonlySet<string>, paths: ReadonlySet<string>): Promise<boolean> {
    const snapshot = files.value;
    for (const path of Object.keys(snapshot)) {
      // Full reads are stamped, but a removed evidence head has no stamp.
      if (previous.has(path) && !paths.has(path)) return true;
    }
    const manifest = manifestPath(model.value?.config.content ?? DEFAULT_CONTENT);
    const metadata = new Set([CONFIG_FILE, STARBOARD_FILE, AIRFRAME_FILE, manifest, ".gitignore"]);
    const listing = Object.fromEntries([...paths].map((path) => [
      path,
      (metadata.has(path) || path.endsWith("/.gitignore")) && Object.hasOwn(snapshot, path) ? (snapshot[path] ?? "") : "",
    ]));
    const { read, heads } = await core.scope(listing);
    return read.some((path) => !Object.hasOwn(snapshot, path)) || heads.some((path) => !Object.hasOwn(snapshot, path));
  }

  /**
   * refreshHeads reads again each evidence head whose stamp changed (Git
   * LFS replaced a pointer with its image, or back), and only those heads:
   * the files take the new heads in place, their blob URLs are forgotten,
   * and the model and lint follow, with no fresh read of the project. A
   * head gone from disk needs the project read afresh: it reports "reload".
   */
  async function refreshHeads(h: Host, gen: number): Promise<"reload" | "done"> {
    const paths = [...headStamps.keys()];
    const now = await Promise.all(paths.map((p) => h.stat(p)));
    if (gen !== generation) return "done";
    const stampNow = new Map(paths.map((p, i) => [p, now[i] ?? null]));
    const moved = paths.filter((p) => !same(stampNow.get(p) ?? null, headStamps.get(p) ?? null));
    if (moved.length === 0) return "done";
    if (moved.some((p) => stampNow.get(p) === null)) return "reload";
    const texts = await Promise.all(moved.map((p) => h.readHead(p, HEAD_BYTES)));
    if (gen !== generation) return "done";
    if (texts.some((t) => t === null)) return "reload";
    const changed: Record<string, string> = {};
    moved.forEach((p, i) => {
      headStamps.set(p, stampNow.get(p) ?? null);
      const text = texts[i] as string;
      if (files.value[p] !== text) changed[p] = text;
    });
    // Every moved blob is read again when shown: its bytes past the head
    // may differ even where the head does not.
    const revs = { ...blobRevs.value };
    for (const p of moved) {
      const url = blobs.get(p);
      blobs.delete(p);
      void url?.then((u) => u && URL.revokeObjectURL(u));
      revs[p] = (revs[p] ?? 0) + 1;
    }
    blobRevs.value = revs;
    if (Object.keys(changed).length === 0) return "done";
    files.value = { ...files.value, ...changed };
    await derive(files.value, gen).done;
    return "done";
  }

  /**
   * checkDisk reloads if a read file's stamp or the scoped read set
   * changed. A change confined to the name-only inventory refreshes lint;
   * a changed evidence head is read again on its own (refreshHeads).
   * It runs after any save, reports whether it reloaded, and turns a
   * failure into a notice.
   */
  function checkDisk(): Promise<boolean> {
    const queued = generation;
    return serial(async () => {
      const h = host.value;
      const gen = generation;
      // Nothing to check when the host was read afresh since this was asked
      // for, or an open is reading one now.
      if (!h || gen !== queued || opening !== null) return false;
      try {
        const changed = await changedOnDisk(h, [...new Set([...stamps.keys(), ...unverified.keys()])], gen);
        if (gen !== generation) return false;
        if (changed) {
          await reloadNow();
          return true;
        }
        const previous = pathInventory;
        if (h.listPaths && previous !== undefined) {
          const names = await h.listPaths();
          if (gen !== generation) return false;
          const paths = new Set(names.filter((p) => !skipped(p) && unsaved[p] !== null));
          if (paths.size !== previous.size || [...paths].some((p) => !previous.has(p))) {
            const rescope = await scopeChanged(previous, paths);
            if (gen !== generation) return false;
            if (rescope) {
              await reloadNow();
              return true;
            }
            await lintFiles(files.value, gen, paths);
            if (gen === generation) pathInventory = paths;
          }
        }
        if (gen !== generation) return false;
        if ((await refreshHeads(h, gen)) === "reload" && gen === generation) {
          await reloadNow();
          return true;
        }
        return false;
      } catch (err) {
        if (gen === generation) notices.value = checkFailedNotice(err);
        return false;
      }
    });
  }

  /** markDownloaded clears dirty and pending once a view-only host's changes are downloaded. */
  function markDownloaded(): void {
    batch(() => {
      dirty.value = new Set();
      pending.value = { ...(host.value?.pending?.() ?? {}) };
    });
  }

  function close(): void {
    generation++;
    opening = null;
    stamps = new Map();
    headStamps = new Map();
    loaded = new Set();
    pathInventory = undefined;
    unverified = new Map();
    unsaved = {};
    revokeBlobs();
    steps.clear();
    batch(() => {
      gitHas.value = null;
      host.value = null;
      files.value = {};
      model.value = null;
      modelHost.value = null;
      lint.value = null;
      dirty.value = new Set();
      pending.value = {};
      notices.value = null;
    });
  }

  return {
    host,
    files,
    model,
    currentModel,
    lint,
    rules,
    dirty,
    notices,
    pending,
    reads,
    open,
    reload,
    warm,
    edit,
    apply,
    tidy,
    undo,
    redo,
    canUndo: steps.canUndo,
    canRedo: steps.canRedo,
    undoLabel: steps.undoLabel,
    redoLabel: steps.redoLabel,
    gitHas,
    isGenerated,
    applyRestore,
    restoreProblems,
    capture,
    blobURL,
    blobRevs,
    retrySave,
    checkDisk,
    markDownloaded,
    close,
  };
}

export type AppState = ReturnType<typeof createState>;
