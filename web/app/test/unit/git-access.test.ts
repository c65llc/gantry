// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The desktop app's Git access setting (src/host/git-access.ts), Settings…
// in the menu, and the Settings dialog that shows Rust's answers.

import { signal } from "@preact/signals";
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SettingsDialog } from "../../src/components/AppShell.tsx";
import { connectGitAccess, gitAccess, isGitAccessState, messageOf, resetGitAccess, setGitAccess, settingsOpen } from "../../src/host/git-access.ts";
import type { GitAccessState } from "../../src/host/git-access.ts";
import { shellCommands } from "../../src/menu-commands.ts";
import { agentOpen, agentSettingsOpen, localAgent } from "../../src/agent/store.ts";
import { app } from "../../src/store.ts";

const allowed: GitAccessState = { denied: false, locked: null, problem: null };
const denied: GitAccessState = { denied: true, locked: null, problem: null };

afterEach(() => {
  resetGitAccess();
  localAgent.value = null;
  agentOpen.value = false;
  agentSettingsOpen.value = false;
});

describe("the Git access setting", () => {
  it("is null outside the desktop app, and changing it there is refused", async () => {
    expect(gitAccess.value).toBeNull();
    await expect(setGitAccess(true)).rejects.toThrow("desktop app only");
  });

  it("reads Rust's setting, and shows Rust's answer to a change", async () => {
    const invoke = vi.fn(async (cmd: string, args?: Record<string, unknown>) =>
      cmd === "git_access_state" ? allowed : { ...allowed, denied: args?.["denied"] === true },
    );
    await connectGitAccess(invoke);
    expect(gitAccess.value).toEqual(allowed);
    await setGitAccess(true);
    expect(invoke).toHaveBeenLastCalledWith("git_access_set", { denied: true });
    expect(gitAccess.value).toEqual(denied);
  });

  it("says why when the setting cannot be read", async () => {
    await connectGitAccess(async () => Promise.reject({ name: "X", message: "no state" }));
    expect(gitAccess.value?.denied).toBe(true);
    expect(gitAccess.value?.problem).toContain("could not be read (no state)");
    await connectGitAccess(async () => ({ denied: "no" }));
    expect(gitAccess.value?.problem).toContain("its answer was not the setting");
  });

  it("rejects an answer that is not the setting, and keeps the setting", async () => {
    await connectGitAccess(async (cmd) => (cmd === "git_access_state" ? allowed : 42));
    await expect(setGitAccess(true)).rejects.toThrow("Restart the app and retry");
    expect(gitAccess.value).toEqual(allowed);
  });

  it("drops an older answer that arrives after a newer one", async () => {
    const answers: ((v: GitAccessState) => void)[] = [];
    await connectGitAccess(async (cmd) => (cmd === "git_access_state" ? allowed : new Promise((resolve) => answers.push(resolve))));
    const first = setGitAccess(true);
    const second = setGitAccess(false);
    answers[1]?.(allowed);
    await second;
    answers[0]?.(denied);
    await first;
    expect(gitAccess.value).toEqual(allowed);
  });

  it("ends a running local agent when the setting changes, so it restarts under the new one", async () => {
    const reset = vi.fn();
    const running = signal<string | null>("claude");
    let starting = false;
    const live = () => running.value !== null || starting;
    localAgent.value = { running, live, reset } as unknown as typeof localAgent.value;
    await connectGitAccess(async (cmd, args) => (cmd === "git_access_state" ? allowed : { ...allowed, denied: args?.["denied"] === true }));
    await expect(setGitAccess(false)).resolves.toBe(false);
    expect(reset).not.toHaveBeenCalled();
    await expect(setGitAccess(true)).resolves.toBe(true);
    expect(reset).toHaveBeenCalledTimes(1);
    running.value = null;
    await expect(setGitAccess(false)).resolves.toBe(false);
    // An agent still starting already has the old environment.
    starting = true;
    await expect(setGitAccess(true)).resolves.toBe(true);
    expect(reset).toHaveBeenCalledTimes(2);
  });

  it("checks answers and messages", () => {
    expect(isGitAccessState(allowed)).toBe(true);
    expect(isGitAccessState({ denied: true, locked: "x", problem: null })).toBe(true);
    expect(isGitAccessState(null)).toBe(false);
    expect(isGitAccessState({ denied: true, locked: 1, problem: null })).toBe(false);
    expect(messageOf(new Error("boom"))).toBe("boom");
    expect(messageOf("plain")).toBe("plain");
  });
});

describe("Settings…", () => {
  it("opens the desktop app's Settings when there is a Git access setting", async () => {
    expect(shellCommands(true).some((c) => c.id === "settings")).toBe(false);
    await connectGitAccess(async () => allowed);
    const settings = shellCommands(true).find((c) => c.id === "settings");
    expect(settings?.menu).toBe("app");
    settings?.run();
    expect(settingsOpen.value).toBe(true);
    expect(agentSettingsOpen.value).toBe(false);
  });
});

describe("the Settings dialog", () => {
  // jsdom has no modal dialogs: open and close set the attribute.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute("open");
  };
  let host: HTMLElement;
  const show = async () => {
    host = document.createElement("div");
    document.body.append(host);
    await act(async () => render(h(SettingsDialog, {}), host));
  };
  afterEach(() => {
    act(() => render(null, host));
    host.remove();
  });
  const box = () => host.querySelector<HTMLInputElement>('input[type="checkbox"]');
  const alerts = () => [...host.querySelectorAll('[role="alert"]')].map((e) => e.textContent);
  const settle = () => act(async () => new Promise((resolve) => setTimeout(resolve, 0)));

  it("shows nothing outside the desktop app", async () => {
    await show();
    expect(host.innerHTML).toBe("");
  });

  it("turns git off and on, and shows a refusal", async () => {
    let fail = false;
    await connectGitAccess(async (cmd, args) => {
      if (cmd === "git_access_state") return allowed;
      if (fail) throw { name: "GitAccessError", message: "could not save it" };
      return { ...allowed, denied: args?.["denied"] === true };
    });
    settingsOpen.value = true;
    await show();
    expect(host.querySelector("dialog")?.hasAttribute("open")).toBe(true);
    expect(host.querySelector("label")?.textContent).toContain("Allow Git access");
    expect(box()?.checked).toBe(true);
    await act(async () => box()?.click());
    await settle();
    expect(gitAccess.value?.denied).toBe(true);
    expect(box()?.checked).toBe(false);
    expect(host.textContent).not.toContain("The running agent was ended");
    fail = true;
    await act(async () => box()?.click());
    await settle();
    expect(alerts()).toEqual(["could not save it"]);
    expect(gitAccess.value?.denied).toBe(true);
    await act(async () => {
      settingsOpen.value = false;
    });
    expect(host.querySelector("dialog")?.hasAttribute("open")).toBe(false);
  });

  it("says when it ended a running agent", async () => {
    localAgent.value = { running: signal<string | null>("claude"), live: () => true, reset: vi.fn() } as unknown as typeof localAgent.value;
    await connectGitAccess(async (cmd, args) => (cmd === "git_access_state" ? allowed : { ...allowed, denied: args?.["denied"] === true }));
    settingsOpen.value = true;
    await show();
    await act(async () => box()?.click());
    await settle();
    expect(host.querySelector('[role="status"]')?.textContent).toContain("The running agent was ended");
  });

  it("explains a locked switch and a settings file it could not read", async () => {
    await connectGitAccess(async () => ({ denied: true, locked: "UIJIG_DENY_GIT is set", problem: "bad file" }));
    settingsOpen.value = true;
    await show();
    expect(box()?.disabled).toBe(true);
    expect(host.textContent).toContain("UIJIG_DENY_GIT is set");
    expect(alerts()).toEqual(["bad file"]);
    expect(host.textContent).not.toContain("Agent Settings…");
  });

  it("leads on to the agent's settings in a project with an agent", async () => {
    await connectGitAccess(async () => allowed);
    app.host.value = { kind: "memory" } as unknown as typeof app.host.value;
    settingsOpen.value = true;
    await show();
    const agent = [...host.querySelectorAll("button")].find((b) => b.textContent === "Agent Settings…");
    await act(async () => agent?.click());
    expect(settingsOpen.value).toBe(false);
    expect(agentSettingsOpen.value).toBe(true);
    expect(agentOpen.value).toBe(true);
    app.host.value = null;
  });
});
