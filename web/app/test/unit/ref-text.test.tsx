// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, describe, expect, it } from "vitest";

import { RefChip } from "../../src/components/RefChip.tsx";
import { RefText } from "../../src/components/RefText.tsx";

afterEach(() => render(null, document.body));

const model = {
  config: { defectPrefix: "D-" },
  references: {},
  rulings: [{ id: "tabs", noun: "Tab bar" }],
  defects: [{ id: "D-042", title: "Labels clip" }],
  passes: [{ id: "037-editor-iphone", title: "Editor on iPhone" }],
  primers: [{ platform: "ios" }],
  frames: [],
} as unknown as Model;

describe("RefText", () => {
  it("links references to records the project holds, shows any other as code, and keeps the text", () => {
    const text = "Per @ruling:tabs, D-042 and @pass:037-editor-iphone; not @ruling:gone or D-9.";
    render(h(RefText, { text, model }), document.body);
    expect([...document.querySelectorAll("a")].map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["@ruling:tabs", "#/ruling/tabs"],
      ["D-042", "#/defects?focus=D-042"],
      ["@pass:037-editor-iphone", "#/pass/037-editor-iphone"],
    ]);
    expect([...document.querySelectorAll(".ref-unknown")].map((c) => c.textContent)).toEqual(["@ruling:gone", "D-9"]);
    expect(document.body.textContent).toBe(text);
  });

  it("renders markup in the text as text", () => {
    render(h(RefText, { text: `<img src=x onerror="alert(1)"> @ruling:tabs`, model }), document.body);
    expect(document.querySelector("img")).toBeNull();
    expect(document.body.textContent).toContain("<img src=x");
  });
});

describe("RefChip", () => {
  it("links a known record, with its name", () => {
    render(h("ul", null, h(RefChip, { target: "ruling:tabs", model })), document.body);
    const link = document.querySelector("a");
    expect(link?.getAttribute("href")).toBe("#/ruling/tabs");
    expect(link?.textContent).toBe("ruling tabs Tab bar");
  });

  it("marks a record the project does not hold, in words", () => {
    render(h("ul", null, h(RefChip, { target: "defect:D-999", model })), document.body);
    expect(document.querySelector("a")).toBeNull();
    expect(document.body.textContent).toBe("defect D-999 (not in this project)");
  });

  it("shows a primer, which has no page, unlinked", () => {
    render(h("ul", null, h(RefChip, { target: "primer:ios", model })), document.body);
    expect(document.querySelector("a")).toBeNull();
    expect(document.body.textContent).toBe("primer ios");
  });
});
