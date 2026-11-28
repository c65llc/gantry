// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A project's core runs one call at a time, whoever asks, and the model is
// read only when something asks for it.

import { beforeEach, describe, expect, it } from "vitest";

import type { GantryCore } from "@c65llc/gantry-core";

import { Projects, serial } from "../../src/projects.ts";
import { Uri } from "vscode";

import { disk } from "./vscode-stub.ts";

/** slowCore answers each call after a delay, and records the most calls ever in flight and the calls made. */
function slowCore(): { core: GantryCore; maxInFlight: () => number; calls: string[] } {
  let active = 0;
  let max = 0;
  const calls: string[] = [];
  const slow = (name: string, value: unknown) => async () => {
    calls.push(name);
    active++;
    max = Math.max(max, active);
    await new Promise((r) => setTimeout(r, 15));
    active--;
    return value;
  };
  const core = {
    scope: slow("scope", { content: "docs", read: ["gantry.yaml"], heads: [] }),
    lint: slow("lint", { diagnostics: [], tally: [] }),
    model: slow("model", { config: { defectPrefix: "D-" } }),
    refs: slow("refs", []),
    close: () => undefined,
  } as unknown as GantryCore;
  return { core, maxInFlight: () => max, calls };
}

beforeEach(() => disk.clear());

describe("serial", () => {
  it("never overlaps two calls on one core, even when asked at once", async () => {
    const { core, maxInFlight } = slowCore();
    const s = serial(core);
    await Promise.all([s.lint({}), s.model({}), s.refs("", "D-", false), s.lint({})]);
    expect(maxInFlight()).toBe(1);
  });

  it("goes on after a call fails, and lets close through", async () => {
    const s = serial({ lint: () => Promise.reject(new Error("boom")), model: async () => 7, close: () => "closed" } as never) as never as {
      lint(): Promise<unknown>;
      model(): Promise<unknown>;
      close(): unknown;
    };
    await expect(s.lint()).rejects.toThrow("boom");
    expect(await s.model()).toBe(7);
    expect(s.close()).toBe("closed");
  });
});

describe("Projects.model", () => {
  it("is read when asked, once, until the project changes; and it never overlaps a lint", async () => {
    disk.set("/w/a/gantry.yaml", new TextEncoder().encode("version: 1\n"));
    const { core, maxInFlight, calls } = slowCore();
    const projects = new Projects(() => core);
    await projects.refresh();
    const p = projects.projectFor(Uri.file("/w/a/x.ts"));
    if (!p) throw new Error("no project");
    expect(calls).toEqual([]);

    const files = {};
    const lint = p.core.lint(files);
    const [a, b] = await Promise.all([projects.model(p), projects.model(p), lint]);
    expect(a).toBe(b);
    expect(calls.filter((c) => c === "model")).toHaveLength(1);
    expect(maxInFlight()).toBe(1);

    await projects.model(p);
    expect(calls.filter((c) => c === "model")).toHaveLength(1);
    projects.invalidate(p);
    await projects.model(p);
    expect(calls.filter((c) => c === "model")).toHaveLength(2);
    projects.dispose();
  });
});
