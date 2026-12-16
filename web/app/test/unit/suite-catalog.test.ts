// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

import { batch, signal } from "@preact/signals";
import { describe, expect, it, vi } from "vitest";
import { connectSuiteCatalog } from "../../src/host/suite-catalog.ts";
import type { StudioEntry } from "../../src/studio.ts";

function screen(id: string, run = vi.fn()): StudioEntry {
  return { app: "starboard", kind: "screen", id, label: id, run };
}

function peerToken(id: string) {
  return { record: { kind: "token", id }, label: id, detail: "" };
}

function deferred() {
  let resolve!: (value?: unknown) => void;
  let reject!: (error: unknown) => void;
  const pending = new Promise<unknown>((done, fail) => { resolve = done; reject = fail; });
  return { pending, resolve, reject };
}

describe("native same-project records", () => {
  it("serializes writes and discards outdated publication work", async () => {
    const root = signal<number | undefined>(10);
    const local = signal([screen("first")]);
    const firstPublish = deferred();
    const publish = vi.fn((args: Record<string, unknown>) =>
      args["rootId"] === 10 ? firstPublish.pending : Promise.resolve());
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => root.value, localEntries: () => local.value, notice: vi.fn(),
      invoke: (command, args) => command === "studio_publish" ? publish(args) : Promise.resolve([]),
    });
    try {
      batch(() => {
        root.value = 20;
        local.value = [screen("skipped")];
      });
      batch(() => {
        root.value = 30;
        local.value = [screen("current")];
      });
      expect(publish.mock.calls.map(([args]) => args["rootId"])).toEqual([10]);
      firstPublish.resolve();
      await vi.waitFor(() => {
        expect(publish.mock.calls.map(([args]) => args["rootId"])).toEqual([10, 10, 30]);
      });
      expect(publish.mock.calls[1]?.[0]["entries"]).toEqual([]);
      expect(publish.mock.calls[2]?.[0]["entries"]).toMatchObject([{ record: { id: "current" } }]);
    } finally {
      firstPublish.resolve();
      catalog.stop();
    }
  });

  it.each(["close project", "stop bridge"])("withdraws an in-flight catalog when asked to %s", async action => {
    const root = signal<number | undefined>(10);
    const firstPublish = deferred();
    const records = new Map<number, unknown[]>();
    const publish = vi.fn(async ({ rootId, entries }: Record<string, unknown>) => {
      if (typeof rootId !== "number" || !Array.isArray(entries)) throw new Error("Invalid publication");
      if (entries.length > 0) await firstPublish.pending;
      records.set(rootId, entries);
    });
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => root.value, localEntries: () => [screen("trip.timeline")], notice: vi.fn(),
      invoke: (command, args) => command === "studio_publish" ? publish(args) : Promise.resolve([]),
    });
    try {
      if (action === "close project") root.value = undefined;
      else catalog.stop();
      expect(publish).toHaveBeenCalledOnce();
      firstPublish.resolve();
      await vi.waitFor(() => {
        expect(publish).toHaveBeenLastCalledWith({ rootId: 10, entries: [] });
        expect(records.get(10)).toEqual([]);
      });
    } finally {
      firstPublish.resolve();
      catalog.stop();
    }
  });

  it("waits for a withdrawal before republishing a reopened root", async () => {
    const root = signal<number | undefined>(10);
    const local = signal([screen("first")]);
    const withdrawal = deferred();
    const publish = vi.fn((args: Record<string, unknown>) => (
      args["rootId"] === 10 && (args["entries"] as unknown[]).length === 0
        ? withdrawal.pending : Promise.resolve()
    ));
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => root.value, localEntries: () => local.value, notice: vi.fn(),
      invoke: (command, args) => command === "studio_publish" ? publish(args) : Promise.resolve([]),
    });
    try {
      root.value = 20;
      await vi.waitFor(() => {
        expect(publish).toHaveBeenLastCalledWith({ rootId: 10, entries: [] });
      });
      batch(() => {
        root.value = 10;
        local.value = [screen("reopened")];
      });
      expect(publish).toHaveBeenCalledTimes(2);
      withdrawal.resolve();
      await vi.waitFor(() => {
        expect(publish.mock.calls.map(([args]) => args["rootId"])).toEqual([10, 10, 10]);
        expect(publish.mock.calls[2]?.[0]["entries"]).toMatchObject([{ record: { id: "reopened" } }]);
      });
    } finally {
      withdrawal.resolve();
      catalog.stop();
    }
  });

  it("drops a late catalog and keeps contextual links scoped to the current project", async () => {
    const root = signal<number | undefined>(10);
    const firstRead = deferred();
    const send = vi.fn();
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => root.value, localEntries: () => [], notice: vi.fn(),
      invoke: (command, args) => {
        if (command === "studio_send") send(args);
        if (command === "studio_read" && args["app"] === "airframe") {
          return args["rootId"] === 10 ? firstRead.pending : Promise.resolve([peerToken("fresh-token")]);
        }
        return Promise.resolve([]);
      },
    });
    try {
      root.value = 20;
      await vi.waitFor(() => { expect(catalog.has("airframe", "token", "fresh-token")).toBe(true); });
      firstRead.resolve([peerToken("stale-token")]);
      await firstRead.pending;
      expect(catalog.has("airframe", "token", "stale-token")).toBe(false);
      expect(catalog.jump("airframe", "token", "stale-token")).toBe(false);
      expect(catalog.jump("airframe", "token", "fresh-token")).toBe(true);
      await vi.waitFor(() => {
        expect(send).toHaveBeenCalledExactlyOnceWith({
          rootId: 20, app: "airframe", record: { kind: "token", id: "fresh-token" },
        });
      });
      root.value = undefined;
      expect(catalog.entries()).toEqual([]);
    } finally {
      firstRead.resolve();
      catalog.stop();
    }
  });

  it("keeps a delayed launch failure out of a project opened afterward", async () => {
    const root = signal<number | undefined>(10);
    const attempt = deferred();
    const notice = vi.fn();
    const send = vi.fn(() => attempt.pending);
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => root.value, localEntries: () => [], notice,
      invoke: (command, args) => {
        if (command === "studio_send") return send();
        return Promise.resolve(args["app"] === "airframe" ? [peerToken("button-bg")] : []);
      },
    });
    try {
      await vi.waitFor(() => { expect(catalog.has("airframe", "token", "button-bg")).toBe(true); });
      expect(catalog.jump("airframe", "token", "button-bg")).toBe(true);
      await vi.waitFor(() => { expect(send).toHaveBeenCalledOnce(); });
      root.value = 20;
      attempt.reject(new Error("old launch failed"));
      await attempt.pending.catch(() => undefined);
      expect(notice).not.toHaveBeenCalled();
    } finally {
      attempt.resolve();
      catalog.stop();
    }
  });

  it("rechecks the current record before following a reply", async () => {
    const destination = screen("trip.timeline");
    const current = signal([destination]);
    const take = deferred();
    const readJump = vi.fn(() => take.pending);
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => 10, localEntries: () => current.value, notice: vi.fn(),
      invoke: (command) => command === "studio_take" ? readJump() : Promise.resolve([]),
    });
    try {
      await vi.waitFor(() => { expect(readJump).toHaveBeenCalled(); });
      current.value = [screen("replacement")];
      take.resolve({ kind: "screen", id: "trip.timeline" });
      await take.pending;
      expect(destination.run).not.toHaveBeenCalled();
    } finally {
      take.resolve();
      catalog.stop();
    }
  });

  it("publishes Unicode text within native byte limits and skips invalid identities", () => {
    const publish = vi.fn();
    const catalog = connectSuiteCatalog({
      app: "starboard", root: () => 10, notice: vi.fn(),
      localEntries: () => [screen("../bad"), {
        ...screen("trip.timeline"), label: "a" + "🪴".repeat(128), detail: "hello\u0085world",
      }],
      invoke: async (command, args) => {
        if (command === "studio_publish") publish(args);
        return [];
      },
    });
    try {
      const entries = publish.mock.calls[0]?.[0]["entries"];
      expect(entries).toHaveLength(1);
      expect(entries[0]).toMatchObject({ record: { kind: "screen", id: "trip.timeline" }, detail: "hello world" });
      expect(new TextEncoder().encode(entries[0].label).length).toBeLessThanOrEqual(256);
      expect(entries[0].label).not.toMatch(/\p{Cs}/u);
    } finally {
      catalog.stop();
    }
  });
});
