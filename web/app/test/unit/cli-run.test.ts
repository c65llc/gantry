// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Project → Run Sweep… and the other CLI runs, from the page's side: the
// menu offers them only in the desktop app (the base runs only when
// gantry.yaml extends a base), the dialog's wording says how a run ended, a
// run that ends after the project changed is dropped, and a run that writes
// reads the project again.

import { afterEach, describe, expect, it, vi } from "vitest";

import { outcome } from "../../src/components/CliRun.tsx";
import type { Bridge } from "../../src/host/tauri.ts";
import { TauriHost } from "../../src/host/tauri.ts";
import type { CliRan } from "../../src/host/tauri-messages.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { shellHost } from "../../src/shell-adapter.ts";
import { app, cliRun, closeCliRun, runCli } from "../../src/store.ts";

const ran = (over: Partial<CliRan> = {}): CliRan => ({ command: "gantry sweep", code: 0, stdout: "", stderr: "", truncated: false, timedOut: false, ...over });

/** desktop is a TauriHost whose cli_run answers when answer is called, or fails with refusal. */
function desktop(refusal?: { name: string; message: string }) {
  let answer: (value: CliRan | null) => void = () => {};
  const bridge: Bridge = {
    invoke: (cmd) => {
      if (cmd !== "cli_run") return Promise.resolve(null);
      if (refusal) return Promise.reject(refusal);
      return new Promise((resolve) => (answer = resolve));
    },
    listen: () => Promise.resolve(() => {}),
  };
  const host = new TauriHost(bridge, { rootId: 0, name: "proj" }, { core: {} as never });
  return { host, answer: (value: CliRan | null) => answer(value) };
}

afterEach(() => {
  vi.restoreAllMocks();
  app.dirty.value = new Set();
  closeCliRun();
  app.host.value = null;
  app.notices.value = null;
});

describe("CLI runs", () => {
  it("says how a run ended and what to do next", () => {
    expect(outcome(ran())).toBe("gantry sweep finished.");
    expect(outcome(ran({ code: 2 }))).toBe("gantry sweep ended with exit code 2. Read its output below, fix what it names, then run it again.");
    expect(outcome(ran({ code: null }))).toMatch(/was stopped before it finished/);
    expect(outcome(ran({ code: null, timedOut: true }))).toMatch(/took too long and was stopped\. Run it in a terminal/);
  });

  it("shows the run while it goes, then its output; a declined run shows nothing", async () => {
    const { host, answer } = desktop();
    app.host.value = host;
    const going = runCli("sweep");
    expect(cliRun.value).toEqual({ label: "Run Sweep", ran: null });
    answer(ran({ stdout: "ok\n" }));
    await going;
    expect(cliRun.value).toEqual({ label: "Run Sweep", ran: ran({ stdout: "ok\n" }) });
    const declined = desktop();
    app.host.value = declined.host;
    const asking = runCli("evidence-pull");
    declined.answer(null);
    await asking;
    expect(cliRun.value).toBeNull();
  });

  it("drops a run that ends after the project changed, and says what failed otherwise", async () => {
    const { host, answer } = desktop();
    app.host.value = host;
    const going = runCli("doctor");
    app.host.value = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "other" });
    answer(ran({ command: "gantry doctor" }));
    await going;
    expect(cliRun.value?.ran ?? null).toBeNull();
    app.host.value = desktop({ name: "CliMissingError", message: "This copy of Gantry does not carry its command line tool." }).host;
    await runCli("doctor");
    expect(cliRun.value).toBeNull();
    expect(app.notices.value).toMatch(/does not carry its command line tool/);
  });

  it("is offered in the desktop app's Project menu only", () => {
    const { host } = desktop();
    app.host.value = host;
    // The commands need an open project's model; a stand-in is enough for the menu.
    app.model.value = { rulings: [], defects: [], passes: [], primers: [] } as never;
    try {
      const runs = shellHost.commands().filter((c) => c.id.startsWith("cli-"));
      expect(runs.map((c) => [c.id, c.label, c.menu])).toEqual([
        ["cli-sweep", "Run Sweep…", "project"],
        ["cli-doctor", "Run Doctor…", "project"],
        ["cli-lint-base", "Lint Against main…", "project"],
        ["cli-evidence-pull", "Pull Evidence…", "project"],
        ["cli-evidence-verify", "Verify Evidence…", "project"],
        ["cli-extends-status", "Base Status…", "project"],
        ["cli-extends-check", "Check Base for Updates…", "project"],
        ["cli-extends-vendor", "Vendor Base…", "project"],
        ["cli-extends-update", "Update Base…", "project"],
      ]);
      expect(runs.filter((c) => c.id.startsWith("cli-extends-")).every((c) => c.enabled === false)).toBe(true);
      app.host.value = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "p" });
      expect(shellHost.commands().filter((c) => c.id.startsWith("cli-"))).toEqual([]);
    } finally {
      app.model.value = null;
    }
  });

  it("enables the base runs only when gantry.yaml extends a base, as its loader reads it", () => {
    const { host } = desktop();
    app.host.value = host;
    // A quoted key or a flow mapping loads the same: the model says what gantry.yaml extends.
    app.model.value = { rulings: [], defects: [], passes: [], primers: [], config: { extends: { name: "house", repo: "r", commit: "c", path: "" } } } as never;
    try {
      const base = shellHost.commands().filter((c) => c.id.startsWith("cli-extends-"));
      expect(base.map((c) => c.enabled)).toEqual([true, true, true, true]);
      expect(base[0]?.separator).toBe(true);
    } finally {
      app.model.value = null;
    }
  });

  it("reads the project again after a run that writes, and refuses one over unsaved edits", async () => {
    const reload = vi.spyOn(app, "reload").mockResolvedValue();
    const { host, answer } = desktop();
    app.host.value = host;
    const going = runCli("extends-vendor");
    answer(ran({ command: "gantry extends vendor" }));
    await going;
    expect(reload).toHaveBeenCalledTimes(1);
    expect(app.notices.value).toBe("Read the project again after Vendor Base.");

    const checked = desktop();
    app.host.value = checked.host;
    const checking = runCli("extends-check");
    checked.answer(ran({ command: "gantry extends update --dry-run" }));
    await checking;
    expect(reload).toHaveBeenCalledTimes(1);

    closeCliRun();
    app.dirty.value = new Set(["rulings/r-1.md"]);
    await runCli("extends-update");
    expect(cliRun.value).toBeNull();
    expect(app.notices.value).toMatch(/^Save your changes first: Update Base reads the project again/);
  });

  it("keeps edits made while a writing run went, reading nothing over them", async () => {
    const reload = vi.spyOn(app, "reload").mockResolvedValue();
    const { host, answer } = desktop();
    const refresh = vi.spyOn(host, "refresh").mockResolvedValue();
    app.host.value = host;
    const going = runCli("extends-update");
    app.dirty.value = new Set(["rulings/r-1.md"]);
    answer(ran({ command: "gantry extends update" }));
    await going;
    expect(reload).not.toHaveBeenCalled();
    expect(refresh).not.toHaveBeenCalled();
    expect(app.notices.value).toBe("Update Base changed files on disk while you were editing. Save your changes, then reopen the project to read what it wrote.");
    expect(cliRun.value?.label).toBe("Update Base");
  });
});
