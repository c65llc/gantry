// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { checkNewProject, createProjectFolder, memoryRecentStore, NEW_PROJECT_LIMITS, ProjectCreationError, restoreRecent } from "../../src/host/fsaccess.ts";
import type { ScopeFn } from "../../src/host/host.ts";
import { folder } from "./fake-fs.ts";

const scope: ScopeFn = (files) => {
  const paths = Object.keys(files).sort();
  return Promise.resolve({ content: "docs/design", read: paths, heads: [] });
};

const plan = {
  "gantry.yaml": "version: 1\n",
  ".gitattributes": "* text=auto eol=lf\n",
  "docs/design/rulings/.gitkeep": "",
  "docs/design/generated/ledger.md": "# Ledger\n",
};

describe("createProjectFolder", () => {
  it("writes the plan into the picked empty folder with gantry.yaml last, then opens and remembers it", async () => {
    const dir = folder("fresh", {});
    const store = memoryRecentStore();
    const host = await createProjectFolder({ scope, store, picker: () => Promise.resolve(dir), plan: () => Promise.resolve(plan) });
    expect(host.name).toBe("fresh");
    expect(await host.readAll()).toEqual(plan);
    const writes = dir.log.ops.filter((op) => op.startsWith("createWritable "));
    expect(writes).toHaveLength(4);
    expect(writes.at(-1)).toBe("createWritable gantry.yaml");
    expect((await restoreRecent({ store })).map((r) => r.name)).toEqual(["fresh"]);
  });

  it("opens the picker before asking for the plan, as a browser's user gesture needs", async () => {
    const order: string[] = [];
    const dir = folder("fresh", {});
    await createProjectFolder({
      scope,
      store: memoryRecentStore(),
      picker: () => {
        order.push("picker");
        return Promise.resolve(dir);
      },
      plan: () => {
        order.push("plan");
        return Promise.resolve(plan);
      },
    });
    expect(order).toEqual(["picker", "plan"]);
  });

  it("refuses a folder that holds anything, hidden files included, without asking for the plan", async () => {
    let asked = false;
    const dir = folder("full", { ".DS_Store": "x" });
    const made = createProjectFolder({
      scope,
      store: memoryRecentStore(),
      picker: () => Promise.resolve(dir),
      plan: () => {
        asked = true;
        return Promise.resolve(plan);
      },
    });
    await expect(made).rejects.toThrow("The folder full already holds .DS_Store. Choose an empty folder and retry New Project.");
    expect(asked).toBe(false);
  });

  it("refuses a folder that filled while the plan was made", async () => {
    const dir = folder("racing", {});
    const made = createProjectFolder({
      scope,
      store: memoryRecentStore(),
      picker: () => Promise.resolve(dir),
      plan: () => {
        dir.put("notes.txt", "hi");
        return Promise.resolve(plan);
      },
    });
    await expect(made).rejects.toThrow("already holds notes.txt");
    expect(dir.log.ops.filter((op) => op.startsWith("createWritable "))).toEqual([]);
  });

  it("passes the picker's AbortError through, so Cancel is not an error", async () => {
    const abort = new DOMException("cancelled", "AbortError");
    const made = createProjectFolder({ scope, store: memoryRecentStore(), picker: () => Promise.reject(abort), plan: () => Promise.resolve(plan) });
    await expect(made).rejects.toBe(abort);
  });

  it("says to delete what it wrote when a write fails part way, and never writes gantry.yaml then", async () => {
    const dir = folder("fresh", {});
    dir.log.failWrite = "ledger.md";
    const made = createProjectFolder({ scope, store: memoryRecentStore(), picker: () => Promise.resolve(dir), plan: () => Promise.resolve(plan) });
    await expect(made).rejects.toThrow(/could not finish the new project in fresh: disk full\. Delete the files it wrote there/);
    expect(dir.log.ops).not.toContain("createWritable gantry.yaml");
  });
});

describe("checkNewProject", () => {
  it("accepts a new project's files", () => {
    expect(() => checkNewProject(plan)).not.toThrow();
  });

  it.each(["../x", "a/./b", ".git/config", "docs/.GIT/x", "a\\b", "bad name/x", "trailing./x", "x".repeat(241)])("refuses the path %j", (path) => {
    expect(() => checkNewProject({ ...plan, [path]: "" })).toThrow(ProjectCreationError);
  });

  it("refuses a plan without gantry.yaml, with too many files or too many bytes", () => {
    const headless: Record<string, string> = { ...plan };
    delete headless["gantry.yaml"];
    expect(() => checkNewProject(headless)).toThrow(/lack gantry.yaml/);
    const many = { ...plan, ...Object.fromEntries(Array.from({ length: NEW_PROJECT_LIMITS.files }, (_, i) => [`docs/design/generated/${i}.md`, ""])) };
    expect(() => checkNewProject(many)).toThrow(/size limit/);
    expect(() => checkNewProject({ ...plan, "gantry.yaml": "x".repeat(NEW_PROJECT_LIMITS.bytes + 1) })).toThrow(/size limit/);
  });
});
