// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The e2e tests' way into the app, installed only when navigator.webdriver
// is true (browser automation), and its own chunk otherwise never loaded.
// It opens files (and blobs, as arrays of bytes) in a memory host, reads
// the open memory host's files (and no other host's), changes one of them
// underneath the app as an outside editor would (put, again only on a
// memory host), makes its next writes fail as a folder refusing them
// would, reads the model the app holds, and applies edit ops as a view
// would. It also opens files on the desktop app's path, over a stand-in
// for its Rust side (e2e-tauri.ts), sends that side's events, and reads
// what the app wrote there. It reaches no file a page script could not
// already have handed the app.

import type { EditOp, Files, Model } from "@c65llc/gantry-core";

import { StubDesktop } from "./e2e-tauri.ts";
import type { Written } from "./e2e-tauri.ts";
import { MemoryHost } from "./host/memory.ts";
import { TauriHost } from "./host/tauri.ts";
import { enableStudio } from "./shell-adapter.ts";
import type { EditOutcome } from "./state.ts";
import { app, createProject, followDropsOn, openDesktopOn, openMemory } from "./store.ts";

export interface E2EHook {
  open(files: Files, name: string, blobs?: Record<string, number[]>): Promise<void>;
  files(): Promise<Files | null>;
  put(path: string, text: string): Promise<void>;
  failWrites(reasons: string[]): Promise<void>;
  model(): Model | null;
  /** Resolves once core has started (state.warm), as it does soon after the app loads. */
  ready(): Promise<void>;
  apply(ops: EditOp[]): Promise<EditOutcome>;
  /** Opens files in the desktop app's host, over a stand-in for Rust whose HEAD is commit. */
  openDesktop(files: Files, name: string, commit: string, studio?: boolean): Promise<void>;
  /** Listens, as the desktop app's Open screen does, for drops made before a project is open, over a fresh stand-in for Rust. */
  desktopOpenScreen(): Promise<void>;
  /** Sends an event as the desktop app's Rust side would. */
  desktopEmit(event: string, payload: unknown): void;
  /** Has the desktop stand-in's git hold every file as it is now. */
  desktopCommit(): void;
  /** What the app has written through the desktop stand-in. */
  desktopWrites(): Written | null;
  /** Runs New Project in the desktop app's host, over a stand-in for Rust whose dialog picks an empty folder called name. */
  newDesktopProject(profile: string, name: string): Promise<void>;
}

let desktop: StubDesktop | null = null;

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
    openDesktop: (files, name, commit, studio = false) => {
      desktop = new StubDesktop(files, name, commit);
      const bridge = desktop.bridge();
      if (studio) enableStudio(bridge, host => host instanceof TauriHost ? host.rootId : undefined);
      return openDesktopOn(bridge);
    },
    desktopOpenScreen: async () => {
      desktop = new StubDesktop({}, "none", "");
      await followDropsOn(desktop.bridge());
    },
    desktopEmit: (event, payload) => desktop?.emit(event, payload),
    desktopCommit: () => desktop?.commitAll(),
    desktopWrites: () => desktop?.writes() ?? null,
    newDesktopProject: (profile, name) => {
      desktop = new StubDesktop({}, name, "");
      return createProject(profile, desktop.bridge());
    },
  };
  (globalThis as unknown as { __gantryE2E: E2EHook }).__gantryE2E = hook;
}
