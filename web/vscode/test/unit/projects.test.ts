// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Projects: one core session per gantry.yaml, and the nearest project
// above a file (Review Focus 2's lookup, without VS Code).

import { beforeEach, describe, expect, it } from "vitest";

import type { GantryCore } from "@c65llc/gantry-core";

import { Projects } from "../../src/projects.ts";
import { Uri } from "vscode";

import { disk, findFilesCalls, findFilesDelays } from "./vscode-stub.ts";

const yaml = new TextEncoder().encode("version: 1\n");

/** fakeCore is a session that only records whether it was closed. */
function fakeCore(): GantryCore & { closed: boolean } {
  const core = { closed: false, close: () => void (core.closed = true) };
  return core as unknown as GantryCore & { closed: boolean };
}

let made: (GantryCore & { closed: boolean })[];
let projects: Projects;

beforeEach(async () => {
  disk.clear();
  findFilesCalls.length = 0;
  findFilesDelays.length = 0;
  for (const p of ["/w/a/gantry.yaml", "/w/a/sub/inner/gantry.yaml", "/w/b/node_modules/pkg/gantry.yaml", "/x/gantry.yaml"]) {
    disk.set(p, yaml);
  }
  made = [];
  projects = new Projects(() => {
    const core = fakeCore();
    made.push(core);
    return core;
  });
  await projects.refresh();
});

const root = (uri: string) => projects.projectFor(Uri.file(uri))?.root.path;

describe("Projects", () => {
  it("finds each gantry.yaml outside node_modules, each with its own core", () => {
    expect(findFilesCalls).toEqual([["**/gantry.yaml", "**/node_modules/**"]]);
    expect(projects.all().map((p) => p.root.path)).toEqual(["/w/a", "/w/a/sub/inner", "/x"]);
    expect(new Set(projects.all().map((p) => p.core)).size).toBe(3);
    expect(made).toHaveLength(3);
  });

  it("gives a file the nearest project above it", () => {
    expect(root("/w/a/docs/design/rulings/tabs.md")).toBe("/w/a");
    expect(root("/w/a/gantry.yaml")).toBe("/w/a");
    expect(root("/w/a/sub/inner/docs/design/rulings/tabs.md")).toBe("/w/a/sub/inner");
    expect(root("/w/a/sub/other.md")).toBe("/w/a");
    expect(root("/x/y/z.ts")).toBe("/x");
  });

  it("gives a file under no project nothing, even one whose path starts like a project's", () => {
    expect(root("/w/ab/gantry.yaml")).toBeUndefined();
    expect(root("/w/b/notes.md")).toBeUndefined();
    expect(root("/w/b/node_modules/pkg/docs/design/rulings/x.md")).toBeUndefined();
    expect(root("/w/a")).toBeUndefined(); // the folder itself is not inside it
  });

  it("gives each file its path relative to its project", () => {
    const uri = Uri.file("/w/a/sub/inner/docs/design/rulings/tabs.md");
    const p = projects.projectFor(uri);
    expect(p && projects.relativePath(p, uri)).toBe("docs/design/rulings/tabs.md");
  });

  it("refresh keeps the sessions of projects still there and closes the rest", async () => {
    let fired = 0;
    projects.onDidChange(() => fired++);
    await projects.refresh();
    expect(fired).toBe(0);
    expect(made).toHaveLength(3);

    disk.delete("/w/a/sub/inner/gantry.yaml");
    disk.set("/w/c/gantry.yaml", yaml);
    await projects.refresh();
    expect(fired).toBe(1);
    expect(projects.all().map((p) => p.root.path)).toEqual(["/w/a", "/w/c", "/x"]);
    expect(made.map((c) => c.closed)).toEqual([false, true, false, false]);
    expect(root("/w/a/sub/inner/docs/x.md")).toBe("/w/a");

    projects.dispose();
    expect(made.every((c) => c.closed)).toBe(true);
  });

  it("lists every project above a file, nearest first", () => {
    const roots = (uri: string) => projects.projectsFor(Uri.file(uri)).map((p) => p.root.path);
    expect(roots("/w/a/sub/inner/docs/x.md")).toEqual(["/w/a/sub/inner", "/w/a"]);
    expect(roots("/w/a/docs/x.md")).toEqual(["/w/a"]);
    expect(roots("/w/b/x.md")).toEqual([]);
  });

  it("a refresh in flight at dispose starts no session", async () => {
    disk.set("/w/d/gantry.yaml", yaml);
    findFilesDelays.push(20);
    const pending = projects.refresh();
    projects.dispose();
    await pending;
    expect(made).toHaveLength(3);
    expect(projects.all()).toEqual([]);
  });

  it("refreshes run in turn, so a slow, older listing never lands after a newer one", async () => {
    disk.set("/w/d/gantry.yaml", yaml);
    findFilesDelays.push(30, 0);
    const older = projects.refresh(); // lists /w/d, but answers late
    disk.delete("/w/d/gantry.yaml");
    const newer = projects.refresh(); // would answer first, without /w/d
    await Promise.all([older, newer]);
    expect(projects.all().map((p) => p.root.path)).toEqual(["/w/a", "/w/a/sub/inner", "/x"]);
  });
});
