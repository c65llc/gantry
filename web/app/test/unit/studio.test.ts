// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

import { describe, expect, it } from "vitest";

import { displayedInspector, searchStudio, shortcutFor, viewAccelerator } from "../../src/studio.ts";
import type { StudioEntry } from "../../src/studio.ts";

const entries: StudioEntry[] = [
  { app: "airframe", kind: "token", id: "button-bg", label: "Button background", detail: "blue-600", run: () => {} },
  { app: "gantry", kind: "ruling", id: "button", label: "Primary buttons", run: () => {} },
  { app: "starboard", kind: "screen", id: "auth.sign-in#sign-in", label: "Sign in", detail: "Primary button", run: () => {} },
  { app: "suite", kind: "action", id: "presentation", label: "Toggle Presentation Mode", run: () => {} },
];

describe("desktop workspace search", () => {
  it("ranks exact identities before related text and filters by category", () => {
    expect(searchStudio(entries, "button").map(({ id }) => id)).toEqual(["button", "button-bg", "auth.sign-in#sign-in"]);
    expect(searchStudio(entries, "$btn").map(({ id }) => id)).toEqual(["button-bg"]);
    expect(searchStudio(entries, "!button").map(({ id }) => id)).toEqual(["button"]);
    expect(searchStudio(entries, "@sign in").map(({ id }) => id)).toEqual(["auth.sign-in#sign-in"]);
    expect(searchStudio(entries, ">present").map(({ id }) => id)).toEqual(["presentation"]);
  });
  it("caps large result sets and keeps deterministic order", () => {
    const results = Array.from({ length: 65 }, (_, index): StudioEntry => ({
      app: "airframe", kind: "token", id: String(index), label: "Color", run: () => {},
    }));
    expect(searchStudio(results, "")).toEqual(results.slice(0, 40));
  });
});

describe("desktop workspace controls", () => {
  it("shows the automatic inspector only for content or an active Agent", () => {
    expect(displayedInspector(null, false, false, false)).toBe(false);
    expect(displayedInspector(null, true, false, false)).toBe(true);
    expect(displayedInspector(null, false, true, false)).toBe(true);
    expect(displayedInspector(false, true, false, false)).toBe(false);
    expect(displayedInspector(true, false, false, false)).toBe(true);
    expect(displayedInspector(null, true, false, true)).toBe(false);
  });

  it("maps explicit desktop chords without consuming shifted text shortcuts", () => {
    const mac = { metaKey: true, ctrlKey: false, shiftKey: false, altKey: false };
    expect(shortcutFor({ ...mac, key: "k" }, true)).toBe("search");
    expect(shortcutFor({ ...mac, key: "p", shiftKey: true }, true)).toBe("presentation");
    expect(shortcutFor({ ...mac, key: "2" }, true)).toBe("gantry");
    expect(shortcutFor({ ...mac, key: "\\", altKey: true }, true)).toBe("inspector");
    expect(shortcutFor({ ...mac, key: "K", shiftKey: true }, true)).toBeUndefined();
    expect(shortcutFor({ ...mac, key: "k" }, false)).toBeUndefined();
    expect(shortcutFor({ ...mac, key: "k", metaKey: false, ctrlKey: true }, false)).toBe("search");
  });
});

it("reserves the first three Mac workspace shortcuts for switching suite apps", () => {
  expect(viewAccelerator(0, true)).toBe("Alt+CmdOrCtrl+1");
  expect(viewAccelerator(2, true)).toBe("Alt+CmdOrCtrl+3");
  expect(viewAccelerator(3, true)).toBe("CmdOrCtrl+4");
  expect(viewAccelerator(0, false)).toBe("CmdOrCtrl+1");
  expect(viewAccelerator(9, true)).toBeUndefined();
});
