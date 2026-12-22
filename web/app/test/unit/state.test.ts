// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { EditOp, Files, LintResult, Model, RuleInfo } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import type { Host } from "../../src/host/host.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { fromDirectoryInput } from "../../src/host/readonly.ts";
import { createState, needsRetry, RELOADED_NOTICE, StaleEditError } from "../../src/state.ts";
import type { StateCore } from "../../src/state.ts";

const RULING = "docs/design/rulings/a.md";
const OTHER = "docs/design/rulings/b.md";

const project: Files = {
  "gantry.yaml": "version: 1\n",
  [RULING]: "# A\n",
  [OTHER]: "# B\n",
};

const EMPTY_MODEL: Model = {
  config: {
    content: "docs/design",
    platforms: [],
    core: false,
    apps: [],
    appearances: [],
    severities: [],
    classes: [],
    classOwes: {},
    owners: [],
    requiredRulingFields: [],
    defectPrefix: "D-",
    gates: {},
    testGlobs: {},
  },
  rulings: [],
  defects: [],
  passes: [],
  primers: [],
  frames: [],
  citedBy: {},
  loadErrors: 0,
  references: {},
};

const RULES: RuleInfo[] = [
  { id: "ruling-edited-without-amendment", rung: "history", kind: "correctness", default: "error", summary: "s", docs: "d" },
];

// fakeCore stands in for the worker: an amend op whose ruling is a path
// sets that file to its summary, or, given change, appends change to what
// files holds there (so a lost update shows); lint counts the files as
// warnings; model is empty.
function fakeCore(log: string[] = []): StateCore {
  return {
    edit(files: Files, ops: EditOp[]) {
      log.push("edit");
      const changed: Record<string, string> = {};
      for (const op of ops) {
        if (op.op === "generate") continue;
        const key = op.ruling ?? "";
        changed[key] = op.change !== undefined ? (changed[key] ?? files[key] ?? "") + op.change : (op.summary ?? "");
      }
      return Promise.resolve({ files: changed, created: [], diagnostics: [] });
    },
    lint(files: Files): Promise<LintResult> {
      log.push("lint");
      return Promise.resolve({ diagnostics: [], tally: [], errors: 0, warnings: Object.keys(files).length, infos: 0, passed: true });
    },
    model(): Promise<Model> {
      log.push("model");
      return Promise.resolve(EMPTY_MODEL);
    },
    scope(files: Files) {
      return Promise.resolve({ content: EMPTY_MODEL.config.content, read: Object.keys(files), heads: [] });
    },
    rules(): Promise<RuleInfo[]> {
      log.push("rules");
      return Promise.resolve(RULES);
    },
    format(files: Files) {
      log.push("format");
      return Promise.resolve({ "gantry.yaml": `${files["gantry.yaml"] ?? ""}# formatted\n` });
    },
    generate(files: Files) {
      log.push("generate");
      return Promise.resolve({ write: { "docs/design/generated/index.md": "# Index\n" }, remove: Object.keys(files).filter((p) => p.endsWith("/old.md")) });
    },
  };
}

/** spy wraps a host and logs stat and write calls in order. */
function spy(host: Host, log: string[]): Host {
  return {
    kind: host.kind,
    name: host.name,
    canWrite: host.canWrite,
    readAll: () => {
      log.push("readAll");
      return host.readAll();
    },
    readHead: (path, n) => host.readHead(path, n),
    readBlob: (path) => host.readBlob(path),
    stat: (path) => {
      log.push(`stat ${path}`);
      return host.stat(path);
    },
    write: (changes) => {
      log.push(`write ${Object.keys(changes).join(",")}`);
      return host.write(changes);
    },
  };
}

const setOp = (path: string, value: string): EditOp => ({ op: "amend", ruling: path, summary: value });
const appendOp = (path: string, value: string): EditOp => ({ op: "amend", ruling: path, change: value });

/** gated wraps a host so each write waits for release(); writes counts them. */
function gated(host: Host) {
  let open: () => void = () => undefined;
  let gate = Promise.resolve();
  const state = { writes: 0, afterWrite: (): void => undefined };
  const close = () => {
    gate = new Promise<void>((resolve) => (open = resolve));
  };
  const wrapped: Host = {
    kind: host.kind,
    name: host.name,
    canWrite: host.canWrite,
    readAll: () => host.readAll(),
    readHead: (path, n) => host.readHead(path, n),
    readBlob: (path) => host.readBlob(path),
    stat: (path) => host.stat(path),
    write: async (changes) => {
      state.writes++;
      await gate;
      await host.write(changes);
      state.afterWrite();
    },
  };
  return { host: wrapped, close, release: () => open(), state };
}

/** settle lets every queued microtask and timer-free promise run. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

describe("open", () => {
  it("exposes a catalog model only for the current checkout, even when the new model fails", async () => {
    const core = fakeCore();
    const original = await core.model(project);
    const recovered = { ...original };
    let rejectModel: (reason: Error) => void = () => undefined;
    const pendingModel = new Promise<Model>((_resolve, reject) => { rejectModel = reject; });
    const state = createState({ ...core, model: (files) => {
      const marker = files["catalog-marker"];
      return marker === "blocked" ? pendingModel : Promise.resolve(marker === "recovered" ? recovered : original);
    } });
    const first = createMemoryHost(project, { name: "first" });
    const second = createMemoryHost({ ...project, "catalog-marker": "blocked" }, { name: "second" });
    await state.open(first);
    expect(state.currentModel.value).toBe(original);

    const changing = state.open(second);
    await settle();
    expect(state.host.value).toBe(second);
    expect(state.model.value).toBe(original);
    expect(state.currentModel.value).toBeNull();
    rejectModel(new Error("the new checkout is unreadable"));
    await expect(changing).rejects.toThrow("the new checkout is unreadable");
    expect(state.currentModel.value).toBeNull();

    await state.open(createMemoryHost({ ...project, "catalog-marker": "recovered" }, { name: "third" }));
    expect(state.currentModel.value).toBe(recovered);
    state.close();
    expect(state.currentModel.value).toBeNull();
  });

  it("reads the host and lints and models what it read", async () => {
    const state = createState(fakeCore());
    await state.open(createMemoryHost(project, { name: "travel-app" }));
    expect(state.host.value?.name).toBe("travel-app");
    expect(state.files.value).toEqual(project);
    expect(state.lint.value?.warnings).toBe(3);
    expect(state.model.value).toEqual(EMPTY_MODEL);
    expect(state.rules.value).toEqual(RULES);
    expect(state.notices.value).toBeNull();
    expect(state.pending.value).toEqual({});
  });

  it("keeps the newer project when an older open finishes last", async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => (release = resolve));
    const slow = createMemoryHost(project, { name: "slow" });
    const slowHost: Host = {
      kind: "memory",
      name: "slow",
      canWrite: true,
      readAll: async () => {
        await gate;
        return slow.readAll();
      },
      readHead: (path, n) => slow.readHead(path, n),
      readBlob: (path) => slow.readBlob(path),
      stat: (path) => slow.stat(path),
      write: (changes) => slow.write(changes),
    };
    const state = createState(fakeCore());
    const first = state.open(slowHost);
    await state.open(createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "fast" }));
    release();
    await first;
    expect(state.host.value?.name).toBe("fast");
    expect(Object.keys(state.files.value)).toEqual(["gantry.yaml"]);
  });
});

describe("apply", () => {
  it("edits through core, sets files, stats each file, then writes", async () => {
    const log: string[] = [];
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore(log));
    await state.open(spy(host, log));
    log.length = 0;

    const result = await state.apply([setOp(RULING, "# A1\n")]);
    expect(result).toBe("saved");
    const firstWrite = log.findIndex((l) => l.startsWith("write"));
    expect(log.slice(0, firstWrite + 1)).toEqual(["edit", `stat ${RULING}`, `write ${RULING}`]);
    expect(state.files.value[RULING]).toBe("# A1\n");
    expect((await host.readAll())[RULING]).toBe("# A1\n");
    expect(state.dirty.value.size).toBe(0);
  });

  it("reloads instead of writing when a file changed on disk since it was read", async () => {
    const log: string[] = [];
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore(log));
    await state.open(spy(host, log));
    host.put(RULING, "# A from an agent\n"); // an agent or editor wrote it
    log.length = 0;

    const result = await state.apply([setOp(RULING, "# A mine\n")]);
    expect(result).toBe("reloaded");
    expect(log.some((l) => l.startsWith("write"))).toBe(false);
    expect(state.files.value[RULING]).toBe("# A from an agent\n");
    expect(state.notices.value).toBe(RELOADED_NOTICE);
    expect(RELOADED_NOTICE).toBe("Reloaded: changed on disk");
    expect((await host.readAll())[RULING]).toBe("# A from an agent\n");

    // After the reload, the next edit is based on the new contents and saves.
    expect(await state.apply([setOp(RULING, "# A both\n")])).toBe("saved");
    expect((await host.readAll())[RULING]).toBe("# A both\n");
  });

  it("an edit given the files it expects runs only on those, and otherwise writes nothing", async () => {
    const log: string[] = [];
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore(log));
    await state.open(spy(host, log));
    log.length = 0;
    await expect(state.apply([setOp(RULING, "# A mine\n")], { [RULING]: "# A then\n" })).rejects.toBeInstanceOf(StaleEditError);
    await expect(state.apply([setOp(RULING, "# A mine\n")], { "docs/design/rulings/new.md": "x" })).rejects.toBeInstanceOf(StaleEditError);
    expect(log.some((l) => l.startsWith("write") || l === "edit")).toBe(false);
    expect(await state.apply([setOp(RULING, "# A mine\n")], { [RULING]: "# A\n", "docs/design/rulings/new.md": null })).toBe("saved");
    expect((await host.readAll())[RULING]).toBe("# A mine\n");
  });

  it("an edit given the changes it must leave writes nothing when it would leave others", async () => {
    const log: string[] = [];
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore(log));
    await state.open(spy(host, log));
    log.length = 0;
    const want = { [RULING]: "# A mine\n" };
    // The same edit now makes other text, or touches a file the proposal did not show.
    await expect(state.apply([setOp(RULING, "# A other\n")], { [RULING]: "# A\n" }, want)).rejects.toBeInstanceOf(StaleEditError);
    await expect(state.apply([setOp(RULING, "# A mine\n"), setOp(OTHER, "# B new\n")], { [RULING]: "# A\n" }, want)).rejects.toBeInstanceOf(StaleEditError);
    expect(log.some((l) => l.startsWith("write"))).toBe(false);
    expect(await state.apply([setOp(RULING, "# A mine\n")], { [RULING]: "# A\n" }, want)).toBe("saved");
    expect((await host.readAll())[RULING]).toBe("# A mine\n");
  });

  it("a replay refused for its changes never reaches a host that keeps its edits", async () => {
    const kept: EditOp[][] = [];
    const core = fakeCore();
    const host = createMemoryHost(project, { name: "p" });
    const keeping = Object.assign(Object.create(host) as Host, {
      edit: (f: Files, ops: EditOp[]) => {
        kept.push(ops);
        return core.edit(f, ops);
      },
    });
    const state = createState(core);
    await state.open(keeping);
    const want = { [RULING]: "# A mine\n" };
    await expect(state.apply([setOp(RULING, "# A other\n")], { [RULING]: "# A\n" }, want)).rejects.toBeInstanceOf(StaleEditError);
    expect(kept).toEqual([]);
    expect(await state.apply([setOp(RULING, "# A mine\n")], { [RULING]: "# A\n" }, want)).toBe("saved");
    expect(kept).toHaveLength(1);
  });

  it("treats a file deleted on disk as changed", async () => {
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore());
    await state.open(host);
    host.remove(OTHER);
    expect(await state.apply([setOp(OTHER, "# A2\n")])).toBe("reloaded");
    expect(state.files.value).not.toHaveProperty(OTHER);
  });

  it("writes a new file that is still absent on disk", async () => {
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.apply([setOp("docs/design/rulings/c.md", "# B\n")])).toBe("saved");
    expect((await host.readAll())["docs/design/rulings/c.md"]).toBe("# B\n");
  });

  it("on a view-only host, keeps the change pending and dirty", async () => {
    const host = createMemoryHost(project, { name: "p", canWrite: false });
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.apply([setOp(RULING, "x\n")])).toBe("pending");
    expect([...state.dirty.value]).toEqual([RULING]);
    expect(state.files.value[RULING]).toBe("x\n");
  });

  it("checkDisk reloads when anything read has changed, and says so", async () => {
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.checkDisk()).toBe(false);
    host.put(OTHER, "# Changed\n");
    expect(await state.checkDisk()).toBe(true);
    expect(state.files.value[OTHER]).toBe("# Changed\n");
    expect(state.notices.value).toBe(RELOADED_NOTICE);
  });

  it("reads counts each fresh read of the host (open, reload), not saves", async () => {
    const host = createMemoryHost(project, { name: "p" });
    const state = createState(fakeCore());
    expect(state.reads.value).toBe(0);
    await state.open(host);
    expect(state.reads.value).toBe(1);
    expect(await state.apply([setOp(OTHER, "# B\n")])).toBe("saved");
    expect(state.reads.value).toBe(1);
    host.put(OTHER, "# C\n");
    await state.checkDisk();
    expect(state.reads.value).toBe(2);
  });
});

describe("tidy", () => {
  it("writes fmt's changes, and generate's with an obsolete page deleted, each as one change", async () => {
    const host = createMemoryHost({ ...project, "docs/design/generated/old.md": "old\n" }, { name: "p" });
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.tidy("format")).toBe("saved");
    expect((await host.readAll())["gantry.yaml"]).toBe(`${project["gantry.yaml"]}# formatted\n`);
    expect(await state.tidy("generate")).toBe("saved");
    const now = await host.readAll();
    expect(now["docs/design/generated/index.md"]).toBe("# Index\n");
    expect(now).not.toHaveProperty("docs/design/generated/old.md");
  });
});

describe("serialised saves", () => {
  it("two edits on one path and a focus check right after a write: no reload, both saved", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const g = gated(mem);
    const state = createState(fakeCore());
    await state.open(g.host);
    // Window focus arrives the moment the first write lands, before the
    // app has re-stamped the file.
    let focus: Promise<boolean> | undefined;
    g.state.afterWrite = () => {
      focus ??= state.checkDisk();
    };
    g.close();
    const first = state.apply([appendOp(OTHER, "one\n")]);
    const second = state.apply([appendOp(OTHER, "two\n")]);
    await settle();
    g.release();
    expect(await first).toBe("saved");
    expect(await second).toBe("saved");
    expect(await focus).toBe(false);
    expect(state.notices.value).toBeNull();
    expect((await mem.readAll())[OTHER]).toBe("# B\none\ntwo\n");
    expect(state.files.value[OTHER]).toBe("# B\none\ntwo\n");
    expect(state.dirty.value.size).toBe(0);
  });

  it("an edit queued behind a check that reads the project again is reloaded, not discarded, and writes nothing", async () => {
    // The VS Code panel's case: a reload check is stat'ing the files when
    // the user types in a buffer and saves an edit in the panel. The check
    // sees the typing and reads the project again under the queued edit.
    const mem = createMemoryHost(project, { name: "p" });
    let open: () => void = () => undefined;
    let gate: Promise<void> | null = new Promise<void>((resolve) => (open = resolve));
    const writes: string[] = [];
    const host: Host = {
      kind: mem.kind,
      name: mem.name,
      canWrite: mem.canWrite,
      readAll: () => mem.readAll(),
      readHead: (path, n) => mem.readHead(path, n),
      readBlob: (path) => mem.readBlob(path),
      stat: async (path) => {
        if (gate) await gate;
        return mem.stat(path);
      },
      write: (changes) => {
        writes.push(...Object.keys(changes));
        return mem.write(changes);
      },
    };
    const state = createState(fakeCore());
    gate = null;
    await state.open(host);
    gate = new Promise<void>((resolve) => (open = resolve));
    const check = state.checkDisk();
    await settle();
    mem.put(RULING, "# A typed in the editor\n");
    const edit = state.apply([setOp(RULING, "# A mine\n")]);
    await settle();
    gate = null;
    open();
    expect(await check).toBe(true);
    expect(await edit).toBe("reloaded");
    expect(writes).toEqual([]);
    expect(state.notices.value).toBe(RELOADED_NOTICE);
    expect((await mem.readAll())[RULING]).toBe("# A typed in the editor\n");
    expect(state.files.value[RULING]).toBe("# A typed in the editor\n");
  });

  it("an edit that finishes after another project opened leaves the new project alone", async () => {
    const one = gated(createMemoryHost(project, { name: "one" }));
    const two = createMemoryHost({ "gantry.yaml": "version: 1\n", [OTHER]: "# Two\n" }, { name: "two" });
    const state = createState(fakeCore());
    await state.open(one.host);
    one.close();
    const edit = state.apply([setOp(OTHER, "# One edited\n")]);
    await settle();
    await state.open(two);
    one.release();
    expect(await edit).toBe("discarded");
    expect(state.host.value?.name).toBe("two");
    expect(state.files.value[OTHER]).toBe("# Two\n");
    expect(state.dirty.value.size).toBe(0);
    // two's stamps are its own: an edit there saves rather than reloading.
    expect(await state.apply([setOp(OTHER, "# Two edited\n")])).toBe("saved");
    expect((await two.readAll())[OTHER]).toBe("# Two edited\n");
  });
});

describe("a write that fails", () => {
  it("keeps the edit unsaved and dirty, says so, and saves it on retry", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    let failing = true;
    const host: Host = {
      kind: "memory",
      name: "p",
      canWrite: true,
      readAll: () => mem.readAll(),
      readHead: (path, n) => mem.readHead(path, n),
      readBlob: (path) => mem.readBlob(path),
      stat: (path) => mem.stat(path),
      write: (changes) => (failing ? Promise.reject(new Error("The folder is no longer allowed.")) : mem.write(changes)),
    };
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    expect(state.notices.value).toMatch(/^Not saved: The folder is no longer allowed\./);
    expect(state.files.value[RULING]).toBe("# A1\n");
    expect([...state.dirty.value]).toEqual([RULING]);
    expect((await mem.readAll())[RULING]).toBe("# A\n");

    failing = false;
    expect(await state.retrySave()).toBe("saved");
    expect((await mem.readAll())[RULING]).toBe("# A1\n");
    expect(state.dirty.value.size).toBe(0);
    expect(state.notices.value).toBeNull();
  });

  it("the next edit carries the unsaved change with it", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    let failing = true;
    const host: Host = {
      kind: "memory",
      name: "p",
      canWrite: true,
      readAll: () => mem.readAll(),
      readHead: (path, n) => mem.readHead(path, n),
      readBlob: (path) => mem.readBlob(path),
      stat: (path) => mem.stat(path),
      write: (changes) => (failing ? Promise.reject(new Error("denied")) : mem.write(changes)),
    };
    const state = createState(fakeCore());
    await state.open(host);
    await state.apply([setOp(RULING, "s1\n")]);
    failing = false;
    expect(await state.apply([setOp(OTHER, "# A2\n")])).toBe("saved");
    const disk = await mem.readAll();
    expect(disk[RULING]).toBe("s1\n");
    expect(disk[OTHER]).toBe("# A2\n");
    expect(state.dirty.value.size).toBe(0);
  });
});

/** slowRead wraps a host so its readAll waits for release(). */
function slowRead(host: Host) {
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => (release = resolve));
  const wrapped: Host = { ...host, kind: host.kind, name: host.name, canWrite: host.canWrite,
    readAll: async () => {
      await gate;
      return host.readAll();
    },
    stat: (path) => host.stat(path),
    write: (changes) => host.write(changes),
  };
  return { host: wrapped, release };
}

describe("open while a check or reload is queued", () => {
  it("a focus check queued behind a save does not reload the old project over a new open", async () => {
    const one = createMemoryHost(project, { name: "one" });
    const two = slowRead(createMemoryHost({ ...project, [OTHER]: "# Two\n" }, { name: "two" }));
    const g = gated(one);
    const state = createState(fakeCore());
    await state.open(g.host);
    g.close();
    const saving = state.apply([setOp(OTHER, "# A1\n")]);
    await settle();
    one.put(RULING, "# A outside\n"); // the check would reload one
    const check = state.checkDisk();
    const opening = state.open(two.host);
    g.release();
    await settle(); // the save and the check run while two is still being read
    two.release();
    await Promise.all([saving, check, opening]);
    await settle();
    expect(state.host.value?.name).toBe("two");
    expect(state.files.value[OTHER]).toBe("# Two\n");
    expect(state.notices.value).toBeNull();
  });

  it("a reload queued behind a save does not replace a newer open", async () => {
    const one = createMemoryHost(project, { name: "one" });
    const two = createMemoryHost({ ...project, [OTHER]: "# Two\n" }, { name: "two" });
    const g = gated(one);
    const state = createState(fakeCore());
    await state.open(g.host);
    g.close();
    const saving = state.apply([setOp(OTHER, "# A1\n")]);
    await settle();
    const reloading = state.reload();
    const opening = state.open(two);
    g.release();
    await Promise.all([saving, reloading, opening]);
    await settle();
    expect(state.host.value?.name).toBe("two");
    expect(state.files.value[OTHER]).toBe("# Two\n");
    expect(state.notices.value).toBeNull();
  });
});

describe("close", () => {
  it("close forgets the project", async () => {
    const state = createState(fakeCore());
    await state.open(createMemoryHost(project, { name: "p" }));
    state.close();
    expect(state.host.value).toBeNull();
    expect(state.files.value).toEqual({});
    expect(state.lint.value).toBeNull();
    expect(state.pending.value).toEqual({});
  });
});

/** flaky wraps a memory host whose stat and write fail while the flags say so. */
function flaky(mem: ReturnType<typeof createMemoryHost>) {
  const flags = { statFails: false, writeFailsAfter: -1 };
  const host: Host = {
    kind: "memory",
    name: mem.name,
    canWrite: true,
    readAll: () => mem.readAll(),
    readHead: (path, n) => mem.readHead(path, n),
    readBlob: (path) => mem.readBlob(path),
    stat: (path) =>
      flags.statFails ? Promise.reject(new DOMException("The request is not allowed.", "NotAllowedError")) : mem.stat(path),
    write: async (changes) => {
      if (flags.writeFailsAfter < 0) return mem.write(changes);
      // Writes file by file, as the fsaccess host does, failing part way.
      let n = 0;
      for (const [path, text] of Object.entries(changes)) {
        if (n++ === flags.writeFailsAfter) throw new Error("The disk is full.");
        await mem.write({ [path]: text });
      }
    },
  };
  return { host, flags };
}

describe("a save that fails before or after the write", () => {
  it("a stat that throws before the write keeps the edit unsaved, says so, and saves it on retry", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    flags.statFails = true;
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    expect(state.notices.value).toMatch(/^Not saved: The request is not allowed\./);
    expect([...state.dirty.value]).toEqual([RULING]);

    flags.statFails = false;
    // A later edit to another file carries the kept one with it.
    expect(await state.apply([setOp(OTHER, "# A2\n")])).toBe("saved");
    const disk = await mem.readAll();
    expect(disk[RULING]).toBe("# A1\n");
    expect(disk[OTHER]).toBe("# A2\n");
    expect(state.dirty.value.size).toBe(0);
    expect(state.notices.value).toBeNull();
  });

  it("a stat that throws after the write lands in the failed path, and retry saves without a reload", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    const write = host.write;
    host.write = async (changes) => {
      await write(changes);
      flags.statFails = true; // access is revoked right after the write
    };
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    // The write landed: the notice says so, not "Not saved", and still offers Save again.
    expect(state.notices.value).toMatch(/^Saved, not confirmed: The request is not allowed\./);
    expect(needsRetry(state.notices.value)).toBe(true);
    host.write = write;
    flags.statFails = false;
    expect(await state.retrySave()).toBe("saved");
    expect(state.notices.value).toBeNull();
    expect((await mem.readAll())[RULING]).toBe("# A1\n");
  });

  it("after a failed post-write stat, an outside edit before the retry is reloaded, not overwritten", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    const write = host.write;
    host.write = async (changes) => {
      await write(changes);
      flags.statFails = true;
    };
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    host.write = write;
    flags.statFails = false;
    mem.put(RULING, "# A outside\n"); // minutes later, before the reconnect
    expect(await state.retrySave()).toBe("reloaded");
    expect(state.notices.value).toBe(RELOADED_NOTICE);
    expect((await mem.readAll())[RULING]).toBe("# A outside\n");
    expect(state.files.value[RULING]).toBe("# A outside\n");
  });

  it("after a failed post-write stat, the focus check also sees an outside edit", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    const write = host.write;
    host.write = async (changes) => {
      await write(changes);
      flags.statFails = true;
    };
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    host.write = write;
    flags.statFails = false;
    expect(await state.checkDisk()).toBe(false); // the app's own write, read back: not a change
    mem.put(RULING, "# A outside\n");
    expect(await state.checkDisk()).toBe(true);
    expect(state.files.value[RULING]).toBe("# A outside\n");
  });

  it("a write that fails part way leaves what landed unverified, so retry reads it back and writes the rest", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    flags.writeFailsAfter = 1; // RULING lands, OTHER does not
    expect(await state.apply([setOp(RULING, "# A1\n"), setOp(OTHER, "# B1\n")])).toBe("failed");
    expect((await mem.readAll())[RULING]).toBe("# A1\n");
    expect((await mem.readAll())[OTHER]).toBe("# B\n");

    flags.writeFailsAfter = -1;
    expect(await state.retrySave()).toBe("saved");
    expect(state.notices.value).toBeNull();
    expect((await mem.readAll())[OTHER]).toBe("# B1\n");
  });

  it("a write that fails part way, then an outside edit to a file that landed: retry reloads", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    flags.writeFailsAfter = 1; // RULING lands, OTHER does not
    expect(await state.apply([setOp(RULING, "# A1\n"), setOp(OTHER, "# B1\n")])).toBe("failed");
    expect(state.notices.value).toMatch(/^Not saved: The disk is full\./);
    flags.writeFailsAfter = -1;
    mem.put(RULING, "# A outside\n");
    expect(await state.retrySave()).toBe("reloaded");
    expect((await mem.readAll())[RULING]).toBe("# A outside\n");
    expect((await mem.readAll())[OTHER]).toBe("# B\n");
  });

  it("reads back only the unverified file, when the host can read one file", async () => {
    const log: string[] = [];
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const watched = spy(host, log);
    watched.read = (path) => {
      log.push(`read ${path}`);
      return mem.read(path);
    };
    const state = createState(fakeCore());
    await state.open(watched);
    const write = host.write;
    host.write = async (changes) => {
      await write(changes);
      flags.statFails = true;
    };
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("failed");
    host.write = write;
    flags.statFails = false;
    log.length = 0;
    expect(await state.retrySave()).toBe("saved");
    expect(log).toContain(`read ${RULING}`);
    expect(log).not.toContain("readAll");
  });

  it("checkDisk never rejects: a stat that throws becomes a notice", async () => {
    const mem = createMemoryHost(project, { name: "p" });
    const { host, flags } = flaky(mem);
    const state = createState(fakeCore());
    await state.open(host);
    flags.statFails = true;
    expect(await state.checkDisk()).toBe(false);
    expect(state.notices.value).toMatch(/^Could not check the files on disk: The request is not allowed\./);
  });
});

describe("empty files", () => {
  it("an empty file filled on disk by someone else is reloaded, not overwritten", async () => {
    const mem = createMemoryHost({ ...project, "docs/design/rulings/empty.md": "" }, { name: "p" });
    const state = createState(fakeCore());
    await state.open(mem);
    mem.put("docs/design/rulings/empty.md", "# Someone else's\n");
    expect(await state.apply([setOp("docs/design/rulings/empty.md", "# Mine\n")])).toBe("reloaded");
    expect((await mem.readAll())["docs/design/rulings/empty.md"]).toBe("# Someone else's\n");
  });

  it("files a host read only in part (evidence heads) are stamped apart and never reloaded for", async () => {
    const log: string[] = [];
    const blob = "docs/design/evidence/blobs/aa/one.png";
    const mem = createMemoryHost({ ...project, [blob]: "head" }, { name: "p" });
    const host = spy(mem, log);
    host.partial = () => new Set([blob]);
    const state = createState(fakeCore());
    await state.open(host);
    expect(log).toContain(`stat ${blob}`);
    expect(log).toContain(`stat ${RULING}`);
    // Its head is unchanged on disk, so checking reads and reloads nothing.
    log.length = 0;
    expect(await state.checkDisk()).toBe(false);
    expect(log.filter((l) => !l.startsWith("stat") && !l.startsWith("listPaths"))).toEqual([]);
  });
});

describe("pending", () => {
  /** picked is what <input webkitdirectory> gives for a folder. */
  function picked(files: Files): File[] {
    return Object.entries(files).map(([path, text]) => {
      const file = new File([text], path.split("/").pop() as string, { lastModified: 5 });
      Object.defineProperty(file, "webkitRelativePath", { value: `p/${path}` });
      return file;
    });
  }
  const scope = (files: Files) =>
    Promise.resolve({ content: "docs/design", read: Object.keys(files).sort(), heads: [] });

  it("follows a view-only host's changes until they are downloaded", async () => {
    const host = await fromDirectoryInput(picked(project), { scope });
    const state = createState(fakeCore());
    await state.open(host);
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("pending");
    expect(state.pending.value).toEqual({ [RULING]: "# A1\n" });
    expect(await state.apply([setOp(OTHER, "# B1\n")])).toBe("pending");
    expect(state.pending.value).toEqual({ [RULING]: "# A1\n", [OTHER]: "# B1\n" });
    host.clearPending();
    state.markDownloaded();
    expect(state.pending.value).toEqual({});
    expect(state.dirty.value.size).toBe(0);
  });
});

describe("rules", () => {
  it("reads core's rules once, not on every lint", async () => {
    const log: string[] = [];
    const state = createState(fakeCore(log));
    await state.open(createMemoryHost(project, { name: "p" }));
    expect(await state.apply([setOp(RULING, "# A1\n")])).toBe("saved");
    expect(log.filter((l) => l === "rules")).toHaveLength(1);
    expect(log.filter((l) => l === "lint")).toHaveLength(2);
  });
});

describe("blobURL", () => {
  const png = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10]);
  const blob = "docs/design/evidence/blobs/aa/one.png";

  it("gives an object URL of the file's bytes, once per path, and null for a missing file", async () => {
    const state = createState(fakeCore());
    await state.open(createMemoryHost(project, { name: "p", blobs: new Map([[blob, png]]) }));
    const url = await state.blobURL(blob);
    expect(url).toMatch(/^blob:/);
    expect(await state.blobURL(blob)).toBe(url);
    expect(new Uint8Array(await (await fetch(url as string)).arrayBuffer())).toEqual(png);
    expect(await state.blobURL("docs/design/evidence/blobs/aa/gone.png")).toBeNull();
  });

  it("revokes its URLs when the project is closed or read afresh", async () => {
    const state = createState(fakeCore());
    const host = createMemoryHost(project, { name: "p", blobs: new Map([[blob, png]]) });
    await state.open(host);
    const first = (await state.blobURL(blob)) as string;
    host.put(RULING, "# A outside\n");
    expect(await state.checkDisk()).toBe(true); // read afresh
    await expect(fetch(first)).rejects.toThrow();
    const second = (await state.blobURL(blob)) as string;
    expect(second).not.toBe(first);
    state.close();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await expect(fetch(second)).rejects.toThrow();
    expect(await state.blobURL(blob)).toBeNull();
  });
});
