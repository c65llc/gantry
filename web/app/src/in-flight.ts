// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The records being written, by their form's draft key. A form left while
// its save runs is gone, and the one drawn when the reader comes back would
// otherwise know nothing of it and offer the same change a second time.

import { signal } from "@preact/signals";

import type { Host } from "./host/host.ts";
import { app } from "./store.ts";

interface Write {
  key: string;
  host: Host | null;
  /** What is being written, as the form held it. */
  draft: unknown;
}

const writes = signal<readonly Write[]>([]);

/** isWriting reports whether a save of the open project's record under key is still running: any save, or the one of draft when it is given. */
export function isWriting(key: string, draft?: unknown): boolean {
  return writes.value.some((write) => write.key === key && write.host === app.host.value && (draft === undefined || write.draft === draft));
}

/** beginWrite says that draft is being written under key, until the function it returns is called. */
export function beginWrite(key: string, draft: unknown): () => void {
  const write: Write = { key, host: app.host.value, draft };
  writes.value = [...writes.value, write];
  return () => { writes.value = writes.value.filter((other) => other !== write); };
}

/** A change whose write failed: it is applied, and only its write is to be made again. */
export interface FailedWrite<T> {
  draft: T;
  /** Whether it marked a ruling as ruled. */
  settles: boolean;
  /** The read of the project it was applied to: a later one has dropped it. */
  reads: number;
}

const failures = signal<readonly (Write & { failed: FailedWrite<unknown> })[]>([]);

/** failedWrite is the open project's failed write under key, if any. The caller that kept it knows its type. */
export function failedWrite<T>(key: string): FailedWrite<T> | null {
  return (failures.value.find((write) => write.key === key && write.host === app.host.value)?.failed as FailedWrite<T> | undefined) ?? null;
}

/** keepFailedWrite keeps failed under key for the form that comes back to it; null forgets it. */
export function keepFailedWrite(key: string, failed: FailedWrite<unknown> | null): void {
  const others = failures.value.filter((write) => write.key !== key && write.host === app.host.value);
  failures.value = failed ? [...others, { key, host: app.host.value, draft: failed.draft, failed }] : others;
}
