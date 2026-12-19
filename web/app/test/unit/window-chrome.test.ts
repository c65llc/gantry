// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The macOS window's chrome (src/host/window-chrome.ts) against a fake of
// Tauri's window: the traffic lights' room goes in full screen and comes
// back after it; and the traffic lights tauri.conf.json places sit in the
// middle of the toolbar and inside the room the chrome leaves them.

import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

import { followMacChrome, MAC_OVERLAY, setMacChrome } from "../../src/host/window-chrome.ts";
import type { ChromeRoot, ChromeWindow } from "../../src/host/window-chrome.ts";

/** FakeWindow answers isFullscreen when told to, in any order, and resizes on demand. */
class FakeWindow implements ChromeWindow {
  fullscreen = false;
  private resized: (() => void) | null = null;
  private pending: (() => void)[] = [];
  held = false;

  isFullscreen(): Promise<boolean> {
    const now = this.fullscreen;
    if (!this.held) return Promise.resolve(now);
    return new Promise((resolve) => this.pending.push(() => resolve(now)));
  }

  onResized(handler: () => void): Promise<() => void> {
    this.resized = handler;
    return Promise.resolve(() => undefined);
  }

  setTitle(): Promise<void> {
    return Promise.resolve();
  }

  resize(fullscreen: boolean): void {
    this.fullscreen = fullscreen;
    this.resized?.();
  }

  /** answer answers the held question at index i. */
  answer(i: number): void {
    this.pending[i]?.();
  }
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

describe("the macOS window's chrome", () => {
  it("leaves the traffic lights their room, and none in full screen", () => {
    const root: ChromeRoot = { dataset: {} };
    setMacChrome(root, false);
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
    setMacChrome(root, true);
    expect(root.dataset["chrome"]).toBeUndefined();
  });

  it("drops the room on entering full screen and gives it back on leaving", async () => {
    const win = new FakeWindow();
    const root: ChromeRoot = { dataset: {} };
    await followMacChrome(win, root);
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
    win.resize(true);
    await settle();
    expect(root.dataset["chrome"]).toBeUndefined();
    win.resize(false);
    await settle();
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
  });

  it("starts without the room in a window already full screen", async () => {
    const win = new FakeWindow();
    win.fullscreen = true;
    const root: ChromeRoot = { dataset: {} };
    await followMacChrome(win, root);
    expect(root.dataset["chrome"]).toBeUndefined();
  });

  it("keeps the latest answer when an older one comes after it", async () => {
    const win = new FakeWindow();
    const root: ChromeRoot = { dataset: {} };
    await followMacChrome(win, root);
    win.held = true;
    win.resize(true);
    win.resize(false);
    win.answer(1);
    await settle();
    win.answer(0);
    await settle();
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
  });

  it("leaves the chrome as it is when the window cannot say", async () => {
    const root: ChromeRoot = { dataset: {} };
    let resized: () => void = () => undefined;
    const win: ChromeWindow = {
      isFullscreen: () => Promise.reject(new Error("not allowed")),
      onResized: (handler) => {
        resized = handler;
        return Promise.resolve();
      },
      setTitle: () => Promise.resolve(),
    };
    await expect(followMacChrome(win, root)).rejects.toThrow("not allowed");
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
    resized();
    await settle();
    expect(root.dataset["chrome"]).toBe(MAC_OVERLAY);
  });
});

describe("the window's capability", () => {
  it("lets the page ask whether the window is full screen, and the toolbar zoom it on a double-click", () => {
    const caps = JSON.parse(readFileSync(new URL("../../../desktop/src-tauri/capabilities/default.json", import.meta.url), "utf8")) as { permissions: string[] };
    expect(caps.permissions).toContain("core:window:allow-is-fullscreen");
    expect(caps.permissions).toContain("core:window:allow-set-title");
    expect(caps.permissions).toContain("core:window:allow-internal-toggle-maximize");
    expect(caps.permissions).toContain("core:window:allow-start-dragging");
  });
});

describe("the traffic lights' place", () => {
  const crate = new URL("../../../desktop/src-tauri/", import.meta.url);
  const conf = JSON.parse(readFileSync(new URL("tauri.conf.json", crate), "utf8")) as {
    app: { windows: { label: string; trafficLightPosition?: { x: number; y: number } }[] };
  };
  const chrome = readFileSync(new URL("../../src/generated/chrome.css", import.meta.url), "utf8");
  const px = (re: RegExp) => Number(re.exec(chrome)?.[1]);

  it("is the middle of the toolbar, inside the room the chrome leaves them", () => {
    const at = conf.app.windows.find((w) => w.label === "main")?.trafficLightPosition;
    expect(at).toBeDefined();
    const toolbar = px(/--toolbar-h:\s*(\d+)px/);
    const inset = px(/\[data-chrome='mac-overlay'\]\s*\{\s*--traffic-inset:\s*(\d+)px/);
    // A traffic light is 16pt tall with its hit area and the three are 54pt
    // from the first's left edge to the last's right.
    expect(toolbar).toBe(52);
    expect((at?.y ?? 0) * 2 + 16).toBe(toolbar);
    expect((at?.x ?? 0) + 54).toBeLessThanOrEqual(inset);
  });
});
