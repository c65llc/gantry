// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// @vitest-environment jsdom
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The native window's title (src/host/window-chrome.ts followTitle) follows
// the page's <title>, which AppShell sets to the open project's name.

import { describe, expect, it } from "vitest";

import { followTitle } from "../../src/host/window-chrome.ts";

describe("followTitle", () => {
  function fakeDocument(title: string) {
    const doc = { title, head: {} as Node };
    let changed: (() => void) | null = null;
    let stopped = false;
    const observe = (_target: Node, handler: () => void) => {
      changed = handler;
      return () => {
        stopped = true;
      };
    };
    return { doc, observe, change: (next: string) => { doc.title = next; changed?.(); }, stopped: () => stopped };
  }

  it("should give the window the page's title now and after each change, once per title", () => {
    const titles: string[] = [];
    const fake = fakeDocument("Gantry");
    const stop = followTitle({ setTitle: (t) => { titles.push(t); return Promise.resolve(); } }, fake.doc, fake.observe);
    fake.change("reference-slice — Gantry");
    fake.change("reference-slice — Gantry");
    expect(titles).toEqual(["Gantry", "reference-slice — Gantry"]);
    stop();
    expect(fake.stopped()).toBe(true);
  });

  it("should report a title the window refuses and keep following", async () => {
    const warned: unknown[] = [];
    const warn = console.warn;
    console.warn = (...args: unknown[]) => { warned.push(args[1]); };
    try {
      const fake = fakeDocument("Gantry");
      const refusal = new Error("not allowed");
      followTitle({ setTitle: () => Promise.reject(refusal) }, fake.doc, fake.observe);
      await Promise.resolve();
      await Promise.resolve();
      expect(warned).toEqual([refusal]);
    } finally {
      console.warn = warn;
    }
  });

  it("should follow the document's <title> by default", async () => {
    const titles: string[] = [];
    document.title = "Gantry";
    const stop = followTitle({ setTitle: (t) => { titles.push(t); return Promise.resolve(); } }, document);
    document.title = "reference-slice — Gantry";
    await new Promise((resolve) => setTimeout(resolve, 0));
    stop();
    document.title = "after";
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(titles).toEqual(["Gantry", "reference-slice — Gantry"]);
  });
});
