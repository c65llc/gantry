// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The History pane, its restore dialog, the notice that a project isn't in
// git, Settings…'s Clear History and the View menu's Show History.

import { signal } from "@preact/signals";
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { SettingsDialog } from "../../src/components/AppShell.tsx";
import { GitNotice, HistoryPanel, laterThan, sayDay } from "../../src/components/HistoryPanel.tsx";
import { gitLook, historyPort, historyProblem, historySteps } from "../../src/file-history.ts";
import { gitAccess, resetGitAccess, settingsOpen } from "../../src/host/git-access.ts";
import type { HistoryPort, HistoryStep } from "../../src/host/history-port.ts";
import { shellCommands } from "../../src/menu-commands.ts";
import { historyOpen, openPane, paneOpen, paneShows, resetStudioPaneChoices, studioPaneLayout, togglePane } from "../../src/shell.ts";
import { shellHost } from "../../src/shell-adapter.ts";

const now = Date.now();
const step = (id: number, more: Partial<HistoryStep> = {}): HistoryStep => ({ id, at: now, kind: "app", label: `Step ${id}`, files: [{ path: "a.md", change: "changed" }], ...more });

const project = shellHost.history;
let port: HistoryPort;
let root: HTMLElement;

beforeEach(() => {
  // jsdom has no dialogs.
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
  port = {
    sync: vi.fn(async () => undefined),
    steps: vi.fn(async () => []),
    texts: vi.fn(async () => ({ before: { "a.md": "old\n" }, after: { "a.md": "new\n" } })),
    clear: vi.fn(async () => undefined),
    look: vi.fn(async () => null),
    versions: vi.fn(async () => [{ commit: "abc", at: now, author: "Ada", subject: "Start" }]),
    versionText: vi.fn(async (): Promise<string | null> => "first\n"),
  };
  historyPort.value = port;
  vi.spyOn(project, "files").mockReturnValue({ "a.md": "now\n", "b.md": "b\n" });
  vi.spyOn(project, "record").mockReturnValue({ name: "Record A", files: ["a.md"] });
  vi.spyOn(project, "problems").mockResolvedValue([]);
  vi.spyOn(project, "restore").mockResolvedValue(null);
  root = document.createElement("div");
  document.body.append(root);
});

afterEach(() => {
  act(() => render(null, root));
  root.remove();
  historyPort.value = null;
  historySteps.value = [];
  historyProblem.value = null;
  gitLook.value = null;
  historyOpen.value = false;
  settingsOpen.value = false;
  studioPaneLayout.value = null;
  resetStudioPaneChoices();
  resetGitAccess();
  vi.restoreAllMocks();
});

const show = (what: Parameters<typeof render>[0]) => act(() => render(what, root));
const button = (name: string): HTMLButtonElement => {
  const found = [...root.querySelectorAll("button")].find((b) => b.textContent?.trim().startsWith(name));
  if (!found) throw new Error(`no button ${name} in ${root.textContent}`);
  return found;
};
/** press clicks a button, and waits for what its effects ask to be answered and shown. */
const press = async (name: string) => {
  await act(() => button(name).click());
  for (let i = 0; i < 2; i++) await act(() => new Promise<void>((resolve) => setTimeout(resolve, 0)));
};
const text = () => root.textContent ?? "";

describe("the History pane", () => {
  it("lists the steps by day, for the project or the record showing", async () => {
    historySteps.value = [step(3, { label: "Edit Flow", files: [{ path: "b.md", change: "changed" }] }), step(2, { label: "Rename", at: now - 26 * 60 * 60 * 1000 })];
    show(h(HistoryPanel, null));
    expect([...root.querySelectorAll(".history__label")].map((l) => l.textContent)).toEqual(["Edit Flow", "Rename"]);
    expect(root.querySelector(".history__day")?.textContent).toBe("Today");
    await press("Record A");
    expect([...root.querySelectorAll(".history__label")].map((l) => l.textContent)).toEqual(["Rename"]);
  });

  it("says when there is nothing, and why History could not be read", () => {
    historyProblem.value = "History could not be read: disk full.";
    show(h(HistoryPanel, null));
    expect(text()).toContain("No changes yet");
    expect(root.querySelector('[role="alert"]')?.textContent).toContain("disk full");
  });

  it("shows what a step changed, and restores the version before it as one step", async () => {
    historySteps.value = [step(3), step(2, { label: "Rename" }), step(1)];
    vi.spyOn(project, "problems").mockResolvedValue(["a.md: broken"]);
    show(h(HistoryPanel, null));
    await press("Rename");
    expect(root.querySelector(".history__line--gone")?.textContent).toContain("old");
    await press("Restore Before");
    const dialog = root.querySelector("dialog");
    expect(dialog?.textContent).toContain("Restore to before “Rename”?");
    expect(dialog?.querySelector(".history__line--new")?.textContent).toContain("old");
    // The step itself and the one after it are what the version before it undoes.
    expect([...(dialog?.querySelectorAll(".history__later li") ?? [])].map((l) => l.textContent?.split(",")[0])).toEqual(["Step 3", "Rename", "a.md: broken"]);
    await press("Restore 1 file");
    expect(project.restore).toHaveBeenCalledWith("Restore Version", { "a.md": "old\n" }, { "a.md": "now\n", "b.md": "b\n" });
    expect(root.querySelector("dialog")).toBeNull();
  });

  it("keeps the dialog and says why when a restore is refused", async () => {
    historySteps.value = [step(1)];
    vi.spyOn(project, "restore").mockResolvedValue("Not restored: save the draft first.");
    show(h(HistoryPanel, null));
    await press("Step 1");
    await press("Restore After");
    await press("Restore 1 file");
    expect(root.querySelector("dialog")?.textContent).toContain("Not restored: save the draft first.");
  });

  it("leaves a file that wasn't there then, and has nothing to do for one that is as it was", async () => {
    historySteps.value = [step(1, { files: [{ path: "a.md", change: "created" }, { path: "b.md", change: "changed" }] })];
    port.texts = async () => ({ before: { "a.md": null, "b.md": "b\n" }, after: { "a.md": "x\n", "b.md": "c\n" } });
    show(h(HistoryPanel, null));
    await press("Step 1");
    await press("Restore Before");
    expect(root.querySelector("dialog")?.textContent).toContain("left as it is now: a.md");
    expect(root.querySelector("dialog")?.textContent).toContain("already hold this version");
  });

  it("offers no way to take back all of a move of git's, only files one by one", async () => {
    historySteps.value = [step(1, { kind: "git", label: "Git moved" })];
    show(h(HistoryPanel, null));
    await press("Git moved");
    expect(text()).toContain("Use git to go back");
    await press("Restore Before");
    expect(button("Restore 0 files").disabled).toBe(true);
    const box = root.querySelector<HTMLInputElement>('dialog input[type="checkbox"]');
    await act(async () => box?.click());
    await vi.waitFor(() => expect(button("Restore 1 file").disabled).toBe(false));
  });

  it("waits for the check for errors before it can be confirmed", async () => {
    historySteps.value = [step(1)];
    let found: (problems: string[]) => void = () => undefined;
    vi.spyOn(project, "problems").mockReturnValue(new Promise((resolve) => (found = resolve)));
    show(h(HistoryPanel, null));
    await press("Step 1");
    await press("Restore Before");
    expect(button("Restore 1 file").disabled).toBe(true);
    await act(async () => found([]));
    await vi.waitFor(() => expect(button("Restore 1 file").disabled).toBe(false));
  });

  it("checks for errors again when the project changes under it, however it changes", async () => {
    historySteps.value = [step(1)];
    const files = signal<Record<string, string>>({ "a.md": "now\n", "b.md": "b\n" });
    const reads = signal(1);
    vi.spyOn(project, "files").mockImplementation(() => ({ ...files.value }));
    vi.spyOn(project, "reads").mockImplementation(() => reads.value);
    const found: ((problems: string[]) => void)[] = [];
    vi.spyOn(project, "problems").mockImplementation(() => new Promise((resolve) => void found.push(resolve)));
    show(h(HistoryPanel, null));
    await press("Step 1");
    await press("Restore Before");
    await vi.waitFor(() => expect(found).toHaveLength(1));
    // Another file changes: what is found of the files as they were is no answer.
    await act(async () => void (files.value = { "a.md": "now\n", "b.md": "uses a\n" }));
    await vi.waitFor(() => expect(found).toHaveLength(2));
    await act(async () => found[0]?.([]));
    expect(button("Restore 1 file").disabled).toBe(true);
    await act(async () => found[1]?.(["b.md: broken"]));
    await vi.waitFor(() => expect(button("Restore 1 file").disabled).toBe(false));
    expect(root.querySelector("dialog")?.textContent).toContain("b.md: broken");
    // A read that changed only files History doesn't keep.
    await act(async () => void (reads.value = 2));
    expect(button("Restore 1 file").disabled).toBe(true);
    expect(root.querySelector("dialog")?.textContent).not.toContain("b.md: broken");
    await vi.waitFor(() => expect(found).toHaveLength(3));
    await act(async () => found[2]?.([]));
    expect(button("Restore 1 file").disabled).toBe(false);
    expect(found).toHaveLength(3);
  });

  it("says a version could not be read", async () => {
    historySteps.value = [step(1)];
    port.texts = () => Promise.reject(new Error("That version could not be read."));
    show(h(HistoryPanel, null));
    await press("Step 1");
    expect(root.querySelector('[role="alert"]')?.textContent).toContain("could not be read");
    expect(button("Restore Before").disabled).toBe(true);
  });
});

describe("git in the History pane", () => {
  it("lists the files git lacks, and nothing of git with its access off", () => {
    show(h(HistoryPanel, null));
    expect(text()).not.toMatch(/git/i);
    act(() => void (gitLook.value = { repository: true, head: null, files: { "a.md": "changed", "b.md": "untracked", "c.md": "saved" } }));
    expect(text()).toContain("2 files have changes git doesn’t have yet");
    expect(text()).toContain("b.md: Not in git yet");
    act(() => void (gitLook.value = { repository: true, head: null, files: { "a.md": "saved" } }));
    expect(text()).toContain("Git has every file as it is now");
  });

  it("shows a file's versions when asked, and restores one", async () => {
    gitLook.value = { repository: true, head: null, files: { "a.md": "changed" } };
    show(h(HistoryPanel, null));
    await press("Record A");
    expect(port.versions).not.toHaveBeenCalled();
    await press("Show Versions in Git");
    expect(text()).toContain("Start");
    await press("Restore…");
    await press("Restore 1 file");
    expect(project.restore).toHaveBeenCalledWith("Restore Git Version", { "a.md": "first\n" }, { "a.md": "now\n", "b.md": "b\n" });
  });

  it("asks for the versions again once git has another commit, and shows only the last answer", async () => {
    const look = (head: string) => ({ repository: true, head, files: { "a.md": "saved" as const } });
    const version = (subject: string) => ({ commit: subject, at: now, author: "Ada", subject });
    const answers: { found: (v: ReturnType<typeof version>[]) => void; failed: (err: Error) => void }[] = [];
    port.versions = vi.fn(() => new Promise<ReturnType<typeof version>[]>((found, failed) => void answers.push({ found, failed })));
    gitLook.value = look("one");
    show(h(HistoryPanel, null));
    await press("Record A");
    await press("Show Versions in Git");
    await act(async () => answers[0]?.found([]));
    expect(text()).toContain("No commit has this file yet");
    // The same commit seen again asks nothing.
    await act(async () => void (gitLook.value = look("one")));
    expect(port.versions).toHaveBeenCalledTimes(1);
    await act(async () => void (gitLook.value = look("two")));
    await vi.waitFor(() => expect(port.versions).toHaveBeenCalledTimes(2));
    await act(async () => void (gitLook.value = look("three")));
    await vi.waitFor(() => expect(port.versions).toHaveBeenCalledTimes(3));
    await act(async () => answers[2]?.found([version("Third")]));
    await act(async () => answers[1]?.found([version("Second")]));
    expect(text()).toContain("Third");
    expect(text()).not.toContain("Second");
    await act(async () => void (gitLook.value = look("four")));
    await vi.waitFor(() => expect(port.versions).toHaveBeenCalledTimes(4));
    await act(async () => answers[3]?.failed(new Error("git took too long.")));
    expect(text()).toContain("git took too long.");
  });

  it("can ask for the versions again when git fails", async () => {
    gitLook.value = { repository: true, head: null, files: { "a.md": "changed" } };
    port.versions = vi.fn().mockRejectedValueOnce(new Error("git took too long.")).mockResolvedValue([{ commit: "abc", at: now, author: "Ada", subject: "Start" }]);
    show(h(HistoryPanel, null));
    await press("Record A");
    await press("Show Versions in Git");
    await vi.waitFor(() => expect(text()).toContain("git took too long."));
    await press("Show Versions in Git");
    await vi.waitFor(() => expect(text()).toContain("Start"));
    expect(text()).not.toContain("git took too long.");
  });

  it("offers no version of one project's in another opened meanwhile", async () => {
    gitLook.value = { repository: true, head: null, files: { "a.md": "changed" } };
    let read: (text: string) => void = () => undefined;
    port.versionText = () => new Promise((resolve) => (read = resolve));
    show(h(HistoryPanel, null));
    await press("Record A");
    await press("Show Versions in Git");
    await press("Restore…");
    act(() => void (historyPort.value = { ...port }));
    await act(async () => read("first\n"));
    expect(root.querySelector("dialog")).toBeNull();
  });

  it("says when a commit has no such file, and when git fails", async () => {
    gitLook.value = { repository: true, head: null, files: { "a.md": "changed" } };
    port.versionText = async () => null;
    show(h(HistoryPanel, null));
    await press("Record A");
    await press("Show Versions in Git");
    await press("Restore…");
    expect(text()).toContain("a.md was deleted in that commit");
  });
});

describe("the notice that a project isn't in git", () => {
  it("shows only when git was asked and has no repository, until dismissed", async () => {
    show(h(GitNotice, null));
    expect(text()).toBe("");
    act(() => void (gitLook.value = { repository: false, head: null, files: {} }));
    expect(text()).toContain("This project isn’t in git");
    expect(text()).toContain("git init");
    await press("Dismiss");
    expect(text()).toBe("");
    act(() => void (historyPort.value = { ...port }));
    expect(text()).toContain("This project isn’t in git");
  });
});

describe("Settings… and the View menu", () => {
  it("clears History once asked twice", async () => {
    gitAccess.value = { denied: false, locked: null, problem: null };
    show(h(SettingsDialog, null));
    await press("Clear History…");
    expect(port.clear).not.toHaveBeenCalled();
    await press("Keep It");
    await press("Clear History…");
    await press("Clear for Every Project");
    expect(port.clear).toHaveBeenCalledTimes(1);
    expect(text()).toContain("History is cleared");
    port.clear = () => Promise.reject(new Error("History could not be cleared: busy."));
    await press("Clear History…");
    await press("Clear for Every Project");
    expect(text()).toContain("could not be cleared: busy");
  });

  it("shows and hides the pane from the View menu, in the desktop app only", () => {
    const command = () => shellCommands(true).find((c) => c.id === "pane:history");
    paneOpen.value = false;
    expect(command()?.label).toBe("Show History");
    command()?.run();
    expect(paneShows()).toBe("history");
    expect(command()?.label).toBe("Hide History");
    command()?.run();
    expect(paneShows()).toBeNull();
    historyPort.value = null;
    expect(command()).toBeUndefined();
  });

  it("stays from view to view on the desktop, until another tab or a presentation takes its place", () => {
    const layout = { presenting: false, wide: true, hasInspector: false, hasAgent: true };
    studioPaneLayout.value = layout;
    openPane("history");
    resetStudioPaneChoices();
    expect(paneShows()).toBe("history");
    studioPaneLayout.value = { ...layout, presenting: true };
    expect(paneShows()).toBeNull();
    studioPaneLayout.value = layout;
    togglePane("inspector");
    expect(paneShows()).toBe("inspector");
    openPane("history");
    togglePane("history");
    expect(historyOpen.value).toBe(false);
    expect(paneShows(), "closed, not on the Inspector").toBeNull();
  });
});

describe("what the pane says", () => {
  it("names the days", () => {
    const noon = new Date(2026, 11, 23, 12).getTime();
    expect(sayDay(noon, noon)).toBe("Today");
    expect(sayDay(noon - 86_400_000, noon)).toBe("Yesterday");
    expect(sayDay(noon - 3 * 86_400_000, noon)).toContain("20");
  });

  it("counts as later only the steps of the files put back", () => {
    const steps = [step(4), step(3, { files: [{ path: "b.md", change: "changed" }] }), step(2), step(1)];
    expect(laterThan(steps, { id: 2, includes: false }, new Set(["a.md"])).map((s) => s.id)).toEqual([4]);
    expect(laterThan(steps, { id: 2, includes: true }, new Set(["a.md"])).map((s) => s.id)).toEqual([4, 2]);
  });
});
