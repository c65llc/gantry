// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model, Ruling } from "@c65llc/gantry-core";
import { RulingPanel } from "../../src/views/Ruling.tsx";
import { signal } from "@preact/signals";
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { Markdown } from "../../src/components/Markdown.tsx";
import { RefChip } from "../../src/components/RefChip.tsx";
import { RefText } from "../../src/components/RefText.tsx";

const shell = vi.hoisted(() => ({ hasSuiteRecord: vi.fn(), jumpToSuiteRecord: vi.fn() }));
vi.mock("../../src/shell-adapter.ts", () => shell);

afterEach(() => {
  render(null, document.body);
  vi.resetAllMocks();
});

describe("Suite references", () => {
  it("opens a Starboard region from note text while leaving unmatched IDs inert", () => {
    shell.hasSuiteRecord.mockImplementation((app, kind, id) =>
      app === "starboard" && kind === "region" && id === "trip.timeline#add-activity",
    );
    render(h(RefText, {
      text: "See @screen:trip.timeline#add-activity and @screen:missing.",
      model: null,
    }), document.body);
    const [action] = document.querySelectorAll("button");
    expect(action?.textContent).toBe("@screen:trip.timeline#add-activity");
    action?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("starboard", "region", "trip.timeline#add-activity");
    expect(document.querySelector("code")?.textContent).toBe("@screen:missing");
  });

  it("opens a known Airframe token from a reference chip", () => {
    shell.hasSuiteRecord.mockReturnValue(true);
    render(h("ul", null, h(RefChip, { target: "token:ink-faint", model: null })), document.body);
    const action = document.querySelector("button");
    expect(action?.textContent).toBe("token ink-faint");
    action?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("airframe", "token", "ink-faint");
  });

  it("updates Markdown when the catalog loads without linking code spans", () => {
    const loaded = signal(false);
    shell.hasSuiteRecord.mockImplementation(() => loaded.value);
    render(h(Markdown, { text: "Open @screen:trip.timeline. Example: `@screen:trip.timeline`.", model: null }), document.body);
    expect(document.querySelectorAll("button")).toHaveLength(0);
    act(() => { loaded.value = true; });
    const actions = document.querySelectorAll("button");
    expect(actions).toHaveLength(1);
    actions[0]?.click();
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("starboard", "screen", "trip.timeline");
    expect(document.querySelector("code")?.textContent).toBe("@screen:trip.timeline");
  });
});

it("links a Figma reference in one-line text without treating it as a suite record", () => {
  render(h(RefText, { text: "Review @figma:DesignKey/01:002 and @figma:bad/invalid.", model: null }), document.body);
  const link = document.querySelector("a");
  expect(link?.textContent).toBe("@figma:DesignKey/01:002");
  expect(link?.getAttribute("href")).toBe("https://www.figma.com/design/DesignKey?node-id=01-002");
  expect(link?.getAttribute("target")).toBe("_blank");
  expect(document.querySelector("code.ref-unknown")?.textContent).toBe("@figma:bad/invalid");
});

it("shows canonical design citations and cell links on a ruling", () => {
  const ruling = { id: "tabs", status: "ruled", apps: [], cells: { ios: { default: "Use @figma:Cell/3:4", apps: {} } },
    design: ["@figma:Design/1:2"], refs: ["@figma:Also/5:6"], body: "", assertions: [], amendments: [], base: "base" } as unknown as Ruling;
  const model = { config: { platforms: ["ios"], defectPrefix: "D-" }, rulings: [ruling], passes: [], defects: [], frames: [], citedBy: {}, references: {} } as unknown as Model;
  render(h(RulingPanel, { ruling, model }), document.body);
  expect([...document.querySelectorAll("a[href^='https://www.figma.com']")].map(a => a.getAttribute("href"))).toEqual([
    "https://www.figma.com/design/Design?node-id=1-2", "https://www.figma.com/design/Also?node-id=5-6", "https://www.figma.com/design/Cell?node-id=3-4",
  ]);
});
