// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

import { effect, signal } from "@preact/signals";

import { SUITE_APPS } from "../studio.ts";
import type { StudioEntry, SuiteApp } from "../studio.ts";

const APP_RECORDS = {
  starboard: ["screen", "region", "flow"],
  gantry: ["ruling", "defect", "pass", "frame"],
  airframe: ["token", "component"],
} as const;
const MAX_ENTRIES = 2_048;
const MAX_ID_BYTES = 256;
// Leave space within the native packet limit for its project identifier and envelope.
const MAX_CATALOG_BYTES = 1_750_000;
const encoder = new TextEncoder();
const decoder = new TextDecoder();

export type StudioRecordKind = typeof APP_RECORDS[SuiteApp][number];
export const STUDIO_CATALOG_COMMANDS = ["studio_publish", "studio_read", "studio_send", "studio_take"] as const;
type StudioCatalogCommand = typeof STUDIO_CATALOG_COMMANDS[number];

interface StudioRecord { kind: StudioRecordKind; id: string }
interface CatalogEntry { record: StudioRecord; label: string; detail: string }

interface CatalogOptions {
  app: SuiteApp;
  invoke(command: StudioCatalogCommand, args: Record<string, unknown>): Promise<unknown>;
  root(): number | undefined;
  localEntries(): StudioEntry[] | null;
  notice(message: string): void;
}

const asRecord = (value: unknown): Record<string, unknown> | null =>
  value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;

const kindFor = (app: SuiteApp, kind: unknown): kind is StudioRecordKind =>
  (APP_RECORDS[app] as readonly unknown[]).includes(kind);

function recordFrom(app: SuiteApp, value: unknown): StudioRecord | null {
  const entry = asRecord(value);
  const kind = entry?.["kind"];
  const id = entry?.["id"];
  return kindFor(app, kind) && typeof id === "string" &&
    id.trim().length > 0 && !/[/\\\p{Cc}\p{Cs}]/u.test(id) && encoder.encode(id).length <= MAX_ID_BYTES
    ? { kind, id } : null;
}

function cleanText(value: string, bytes: number): string {
  const normalized = value.replace(/[\s\p{Cc}]+/gu, " ").trim();
  const buffer = new Uint8Array(bytes);
  const { written } = encoder.encodeInto(normalized, buffer);
  return decoder.decode(buffer.subarray(0, written));
}

function key(record: StudioRecord): string {
  return record.kind + "\0" + record.id;
}

function toCatalog(app: SuiteApp, entries: StudioEntry[]): CatalogEntry[] {
  const seen = new Set<string>();
  const allowed: CatalogEntry[] = [];
  let bytes = 0;
  for (const entry of entries) {
    if (entry.app !== app) continue;
    const record = recordFrom(app, { kind: entry.kind, id: entry.id });
    if (!record) continue;
    const id = key(record);
    if (seen.has(id)) continue;
    seen.add(id);
    const label = cleanText(entry.label, 256) || cleanText(entry.id, 256);
    if (!label) continue;
    const item = { record, label, detail: cleanText(entry.detail ?? "", 512) };
    bytes += encoder.encode(JSON.stringify(item)).length + 1;
    if (bytes > MAX_CATALOG_BYTES) break;
    allowed.push(item);
    if (allowed.length === MAX_ENTRIES) break;
  }
  return allowed;
}

function readCatalog(app: SuiteApp, value: unknown): CatalogEntry[] {
  if (!Array.isArray(value)) return [];
  return value.slice(0, MAX_ENTRIES).flatMap(entry => {
    const item = asRecord(entry);
    const record = recordFrom(app, item?.["record"]);
    return record && typeof item?.["label"] === "string" && typeof item["detail"] === "string"
      ? [{ record, label: item["label"], detail: item["detail"] }]
      : [];
  });
}

function errorText(error: unknown): string {
  const detail = asRecord(error)?.["message"];
  return typeof detail === "string" ? detail : String(error);
}

/** Connect the palette to local native records for the currently opened disk project. */
export function connectSuiteCatalog(options: CatalogOptions) {
  const others = (Object.keys(SUITE_APPS) as SuiteApp[]).filter(app => app !== options.app);
  const foreign = signal<Partial<Record<SuiteApp, CatalogEntry[]>>>({});
  const active = signal<number | undefined>(undefined);
  let nextPublication: { rootId: number; entries: CatalogEntry[] } | undefined;
  let publishing = false;
  let publishedRoot: number | undefined;
  let stopped = false;
  let sending = Promise.resolve();
  let latestDispatch = 0;

  async function writePublication(publication: { rootId: number; entries: CatalogEntry[] }) {
    try {
      await options.invoke("studio_publish", publication);
    } catch (error) {
      console.warn("Could not publish workspace search records.", errorText(error));
    }
  }

  async function publishCurrent() {
    if (publishing) return;
    publishing = true;
    try {
      while (nextPublication || publishedRoot !== undefined) {
        const rootId = stopped ? undefined : options.root();
        if (publishedRoot !== undefined && publishedRoot !== rootId) {
          const departedRoot = publishedRoot;
          publishedRoot = undefined;
          // The native root ID remains authorized after closing. Empty its records
          // before permitting another write, including a return to this root.
          await writePublication({ rootId: departedRoot, entries: [] });
          continue;
        }
        const publication = nextPublication;
        if (!publication) break;
        nextPublication = undefined;
        if (publication.rootId !== rootId) continue;
        publishedRoot = publication.rootId;
        await writePublication(publication);
      }
    } finally {
      publishing = false;
    }
  }

  const stopPublish = effect(() => {
    const rootId = options.root();
    const local = options.localEntries();
    nextPublication = rootId === undefined || local === null
      ? undefined : { rootId, entries: toCatalog(options.app, local) };
    void publishCurrent();
  });
  const stopFollow = effect(() => {
    const rootId = options.root();
    latestDispatch++;
    active.value = rootId;
    foreign.value = {};
    if (rootId === undefined) return;
    let live = true;
    let refreshing = false;
    let observed = "";
    let lastProblem = "";
    const refresh = async () => {
      if (refreshing) return;
      refreshing = true;
      try {
        const reports = await Promise.allSettled(others.map(async app =>
          [app, readCatalog(app, await options.invoke("studio_read", { rootId, app }))] as const,
        ));
        if (!live || rootId !== options.root()) return;
        const update: Partial<Record<SuiteApp, CatalogEntry[]>> = {};
        for (const [index, report] of reports.entries()) {
          if (report.status === "fulfilled") {
            update[report.value[0]] = report.value[1];
          } else {
            const peer = others[index];
            if (peer) update[peer] = foreign.peek()[peer] ?? [];
            const reason = errorText(report.reason);
            if (reason !== lastProblem) console.warn("Could not read workspace search records.", reason);
            lastProblem = reason;
          }
        }
        const serialized = JSON.stringify(update);
        if (serialized !== observed) {
          observed = serialized;
          foreign.value = update;
        }
        const local = options.localEntries();
        if (!local?.length) return;
        const records = toCatalog(options.app, local).map(item => item.record);
        const incoming = recordFrom(options.app, await options.invoke("studio_take", { rootId, records }));
        if (!live || rootId !== options.root() || !incoming) return;
        // Look up the destination again after the native call. An edit may have removed it.
        options.localEntries()?.find(entry => entry.kind === incoming.kind && entry.id === incoming.id)?.run();
      } catch (error) {
        const reason = errorText(error);
        if (live && reason !== lastProblem) console.warn("Could not open a suite search result.", reason);
        lastProblem = reason;
      } finally {
        refreshing = false;
      }
    };
    void refresh();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void refresh(); }, 800);
    const focus = () => void refresh();
    window.addEventListener("focus", focus);
    return () => {
      live = false;
      window.clearInterval(timer);
      window.removeEventListener("focus", focus);
    };
  });

  function has(app: SuiteApp, kind: StudioRecordKind, id: string): boolean {
    return active.value !== undefined && active.value === options.root() &&
      (foreign.value[app]?.some(entry => entry.record.kind === kind && entry.record.id === id) ?? false);
  }
  function jump(app: SuiteApp, kind: StudioRecordKind, id: string): boolean {
    const rootId = active.value;
    if (rootId === undefined || !has(app, kind, id)) return false;
    const attempt = ++latestDispatch;
    const isCurrent = () => !stopped && attempt === latestDispatch && rootId === options.root();
    sending = sending.then(async () => {
      if (!isCurrent()) return;
      try {
        await options.invoke("studio_send", { rootId, app, record: { kind, id } });
      } catch (error) {
        if (isCurrent()) {
          options.notice("Could not open " + SUITE_APPS[app] + " at " + id + ". Open the same project in both apps and retry. " + errorText(error));
        }
      }
    });
    return true;
  }
  function entries(): StudioEntry[] {
    if (active.value === undefined || active.value !== options.root()) return [];
    return others.flatMap(app => (foreign.value[app] ?? []).map((item): StudioEntry => ({
      app,
      kind: item.record.kind,
      id: item.record.id,
      label: item.label,
      detail: item.detail || item.record.id,
      run: () => { jump(app, item.record.kind, item.record.id); },
    })));
  }
  return {
    has, jump, entries,
    stop: () => {
      stopped = true;
      stopPublish();
      stopFollow();
      void publishCurrent();
    },
  };
}

/** A shell uses local search until its native entry point enables project links. */
export function createSuiteLinks() {
  const connected = signal<ReturnType<typeof connectSuiteCatalog> | null>(null);

  return {
    start(options: CatalogOptions) {
      connected.value?.stop();
      connected.value = connectSuiteCatalog(options);
    },
    entries: () => connected.value?.entries() ?? [],
    hasSuiteRecord: (app: SuiteApp, kind: StudioRecordKind, id: string) => connected.value?.has(app, kind, id) ?? false,
    jumpToSuiteRecord: (app: SuiteApp, kind: StudioRecordKind, id: string) => connected.value?.jump(app, kind, id) ?? false,
  };
}
