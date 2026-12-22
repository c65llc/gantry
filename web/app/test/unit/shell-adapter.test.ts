// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Gantry's ShellHost (src/shell-adapter.ts): what the shared shell shows
// of Gantry.

import { render } from "preact";
import { afterEach, describe, expect, it } from "vitest";

import { keepDraft } from "../../src/drafts.ts";
import { hrefFor, route } from "../../src/router.ts";
import { shellHost, subtitleFor } from "../../src/shell-adapter.ts";
import { app, createProject, dropNotice, newProjectBlocker, newProjectOpen, newRecord } from "../../src/store.ts";
import { createMemoryHost } from "../../src/host/memory.ts";

afterEach(() => {
  dropNotice.value = null;
  render(null, document.body);
});

it("says what a link followed here opens, for the start screen", () => {
  const at = route.value;
  for (const [to, words] of [
    [{ name: "ruling", id: "tab-bar" }, "the ruling tab-bar"],
    [{ name: "pass", id: "001" }, "the pass 001"],
    [{ name: "defects", query: { focus: "D-1" } }, "the defect D-1"],
    [{ name: "defects" }, null],
    [{ name: "ledger" }, null],
  ] as const) {
    route.value = to;
    expect(shellHost.linkedTo()).toBe(words);
  }
  route.value = at;
});

describe("Gantry's shell host", () => {
  it("names Gantry and its links", () => {
    expect(shellHost.name).toBe("Gantry");
    expect(shellHost.projectFile).toBe("gantry.yaml");
    expect(shellHost.docs).toBe("https://gantry.uijig.com");
    expect(shellHost.source).toBe("https://github.com/c65llc/gantry");
    expect(shellHost.openFolderKbd).toBe("⌘O");
  });

  it("switches between Ledger, Defects and Compare, and Problems is the Lint view", () => {
    expect(shellHost.views.map((v) => [v.label, hrefFor(v.to)])).toEqual([
      ["Ledger", "#/ledger"],
      ["Defects", "#/defects"],
      ["Passes", "#/passes"],
      ["Compare", "#/compare"],
    ]);
    expect(shellHost.problems).toEqual({ to: { name: "lint" }, isView: true });
  });

  it("says the selection under the name, and View only for a view-only project", () => {
    expect(app.model.value).toBeNull();
    expect(shellHost.subtitle).toBe(subtitleFor);
    expect(subtitleFor({ name: "ruling", id: "tabs" }, false)).toBe("tabs");
    expect(subtitleFor({ name: "lint" }, true)).toBe("View only · Problems");
    expect(subtitleFor({ name: "ledger" }, true)).toBe("View only");
  });

  it("offers its File and Project commands only with a project open", () => {
    expect(shellHost.commands()).toEqual([]);
    expect(shellHost.nativeMenu).toBeNull();
  });

  it("offers New Project… with no project open where a browser writes folders, and it opens the dialog", () => {
    const g = globalThis as unknown as Record<string, unknown>;
    g["showDirectoryPicker"] = () => Promise.reject(new DOMException("cancelled", "AbortError"));
    try {
      const commands = shellHost.commands();
      expect(commands.map((c) => [c.id, c.label, c.menu, c.enabled])).toEqual([["new-project", "New Project…", "file", true]]);
      commands[0]?.run();
      expect(newProjectOpen.value).toBe(true);
    } finally {
      newProjectOpen.value = false;
      delete g["showDirectoryPicker"];
    }
  });

  it("says why New Project cannot run, and runs nothing then", async () => {
    expect(newProjectBlocker()).toMatch(/needs the desktop app or a browser that edits folders in place/);
    expect(newProjectBlocker(true)).toBeNull();
    await createProject("minimal");
    expect(app.notices.value).toMatch(/needs the desktop app/);
  });

  it("counts a recent project's rulings and defects", () => {
    expect(shellHost.recentCounts({ rulings: 1, defects: 3, errors: 0, warnings: 0 })).toBe("1 ruling · 3 defects");
  });

  it("draws an external link as a link, or as its label and URL in the desktop app", () => {
    const { ExternalLink } = shellHost;
    render(ExternalLink({ href: "https://example.test", external: true, children: "Docs" }), document.body);
    expect(document.body.innerHTML).toBe('<a href="https://example.test">Docs</a>');
    render(ExternalLink({ href: "https://example.test", external: false, children: "Docs" }), document.body);
    expect(document.body.textContent).toBe("Docs: https://example.test");
    expect(document.body.querySelector("a")).toBeNull();
  });

  it("is the browser's outside the desktop app, and shows what a drop did", () => {
    expect(shellHost.desktop()).toBeNull();
    expect(shellHost.cliSetup()).toBeNull();
    expect(shellHost.pendingChanges()).toBe(0);
    // What is typed and not saved is lost with the project too, so closing it asks.
    keepDraft("a form", "typed");
    expect(shellHost.pendingChanges()).toBe(1);
    keepDraft("a form", undefined);
    expect(shellHost.notice()).toBeNull();
    dropNotice.value = "Dropped 2 files.";
    expect(shellHost.notice()).toBe("Dropped 2 files.");
  });
});

describe("the File menu's new-record dialogs", () => {
  it("dismisses an open dialog when another project is opened or this one is closed", () => {
    const first = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "a" });
    const second = createMemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "b" });
    app.host.value = first;
    newRecord.value = "ruling";
    app.host.value = second;
    expect(newRecord.value).toBeNull();
    newRecord.value = "pass";
    app.host.value = null;
    expect(newRecord.value).toBeNull();
  });
});
