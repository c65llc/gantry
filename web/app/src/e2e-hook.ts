// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The e2e tests' way into the app, installed only when navigator.webdriver
// is true (browser automation), and its own chunk otherwise never loaded.
// It opens files (and blobs, as arrays of bytes) in a memory host, reads
// the open memory host's files (and no other host's), changes one of them
// underneath the app as an outside editor would (put, again only on a
// memory host), makes its next writes fail as a folder refusing them
// would, reads the model the app holds, and applies edit ops as a view
// would. It reaches no file a page script could not already have
// handed the app.

import type { EditOp, Files, Model } from "@c65llc/gantry-core";

import { MemoryHost } from "./host/memory.ts";
import type { EditOutcome } from "./state.ts";
import { app, openMemory } from "./store.ts";

export interface E2EHook {
  open(files: Files, name: string, blobs?: Record<string, number[]>): Promise<void>;
  files(): Promise<Files | null>;
  put(path: string, text: string): Promise<void>;
  failWrites(reasons: string[]): Promise<void>;
  model(): Model | null;
  /** Resolves once core has started (state.warm), as it does soon after the app loads. */
  ready(): Promise<void>;
  apply(ops: EditOp[]): Promise<EditOutcome>;
}

export function install(): void {
  const hook: E2EHook = {
    open: (files, name, blobs) =>
      openMemory(files, name, blobs && new Map(Object.entries(blobs).map(([p, b]) => [p, Uint8Array.from(b)]))),
    files: async () => {
      const host = app.host.value;
      return host instanceof MemoryHost ? host.readAll() : null;
    },
    put: (path, text) => {
      const host = app.host.value;
      if (!(host instanceof MemoryHost)) return Promise.reject(new Error("put changes only a memory host's files"));
      host.put(path, text);
      return Promise.resolve();
    },
    failWrites: (reasons) => {
      const host = app.host.value;
      if (!(host instanceof MemoryHost)) return Promise.reject(new Error("failWrites fails only a memory host's writes"));
      host.failWrites(...reasons);
      return Promise.resolve();
    },
    model: () => app.model.value,
    ready: () => app.warm(),
    apply: (ops) => app.apply(ops),
  };
  (globalThis as unknown as { __gantryE2E: E2EHook }).__gantryE2E = hook;
}
