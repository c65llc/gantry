// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import { h, render } from "preact";
import { act } from "preact/test-utils";
import { expect, it, vi } from "vitest";

import { AppShell } from "../../src/components/AppShell.tsx";
import { MemoryHost } from "../../src/host/memory.ts";
import { app } from "../../src/store.ts";

it("dismisses the open project menu from its trigger and permits reopening", async () => {
  vi.stubGlobal("__APP_VERSION__", "test");
  const root = document.createElement("div");
  document.body.append(root);
  const previous = app.host.value;
  app.host.value = new MemoryHost({ "gantry.yaml": "version: 1\n" }, { name: "menu-fixture" });
  try {
    await act(async () => render(h(AppShell, { inProject: true, children: h("button", { id: "outside-menu" }, "Fixture") }), root));
    const trigger = root.querySelector<HTMLButtonElement>('button[aria-haspopup="menu"]');
    if (!trigger) throw new Error("Project menu trigger missing");
    await act(async () => trigger.click());
    expect(root.querySelector('[role="menu"]')).not.toBeNull();
    trigger.focus();
    expect(document.activeElement).toBe(trigger);
    const escape = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    await act(async () => { trigger.dispatchEvent(escape); });
    expect(escape.defaultPrevented).toBe(true);
    expect(root.querySelector('[role="menu"]')).toBeNull();
    await vi.waitFor(() => expect(document.activeElement).toBe(trigger));

    await act(async () => trigger.click());
    const item = root.querySelector<HTMLElement>('[role="menuitem"]');
    if (!item) throw new Error("Project menu item missing");
    item.focus();
    await act(async () => { item.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true })); });
    expect(root.querySelector('[role="menu"]')).toBeNull();
    await vi.waitFor(() => expect(document.activeElement).toBe(trigger));

    // A pointer click on a button need not move focus to it in WebKit.
    await act(async () => trigger.click());
    const outside = root.querySelector<HTMLButtonElement>("#outside-menu");
    if (!outside) throw new Error("Outside focus target missing");
    outside.focus();
    expect(document.activeElement).toBe(outside);
    const outsideEscape = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    await act(async () => { outside.dispatchEvent(outsideEscape); });
    expect(outsideEscape.defaultPrevented).toBe(true);
    expect(root.querySelector('[role="menu"]')).toBeNull();
    await vi.waitFor(() => expect(document.activeElement).toBe(trigger));
  } finally {
    await act(async () => render(null, root));
    app.host.value = previous;
    root.remove();
    vi.unstubAllGlobals();
  }
});
