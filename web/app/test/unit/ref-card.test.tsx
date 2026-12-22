// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model, Reference } from "@c65llc/gantry-core";
import { Fragment, h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Markdown } from "../../src/components/Markdown.tsx";
import { RefCard } from "../../src/components/RefCard.tsx";
import { RefText } from "../../src/components/RefText.tsx";
import { holdsDemo } from "../../src/demo.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { refCard } from "../../src/ref-card.ts";
import { app } from "../../src/store.ts";

const shell = vi.hoisted(() => ({ hasSuiteRecord: vi.fn(), jumpToSuiteRecord: vi.fn() }));
vi.mock("../../src/shell-adapter.ts", () => shell);

const resolved = (title: string, facts: Reference["facts"] = []): Reference => ({ broken: "", nearest: "", title, facts });
const model = {
  config: { defectPrefix: "D-" }, rulings: [], defects: [], passes: [], primers: [], frames: [],
  references: {
    "@token:ink": resolved("", [{ label: "Value", value: "#111" }, { label: "Value in dark", value: "#eee" }]),
    "@screen:cart.main~empty#list": resolved("Your cart"),
    "@token:pay-min": { broken: "there is no token pay-min in Airframe's design-system", nearest: "@token:pay-target", title: "", facts: [] },
    "@defect:D-9": { broken: "there is no defect D-9", nearest: "", title: "", facts: [] },
  },
} as unknown as Model;

beforeEach(() => {
  // jsdom has no popovers.
  HTMLElement.prototype.showPopover = vi.fn();
  history.replaceState(null, "", "/app/");
});
afterEach(() => {
  render(null, document.body);
  refCard.value = null;
  app.host.value = null;
  vi.resetAllMocks();
});

async function open(text: string, as: typeof RefText | typeof Markdown = RefText): Promise<HTMLElement> {
  await act(() => render(h(Fragment, null, h(as, { text, model }), h(RefCard, null)), document.body));
  await act(() => document.querySelector<HTMLButtonElement>("button")?.click());
  return document.querySelector<HTMLElement>("[role=dialog]") as HTMLElement;
}

describe("a reference's card", () => {
  it.each([["one-line text", RefText], ["Markdown", Markdown]])("gives a token's values and the way to it, from %s", async (_, as) => {
    const card = await open("Drawn in @token:ink.", as);
    expect([...card.querySelectorAll("dl > div")].map((row) => row.textContent)).toEqual(["Value#111", "Value in dark#eee"]);
    const link = card.querySelector("a");
    expect(link?.textContent).toBe("Open in Airframe");
    expect(link?.getAttribute("href")).toBe("https://airframe.uijig.com/app/#/tokens/ink");
    expect(card.textContent).toContain("where you open this project’s folder");
  });

  it("paints a colour's value, and leaves one the browser cannot paint to its words", async () => {
    vi.stubGlobal("CSS", { supports: (_: string, value: string) => value !== "odd(1)" });
    const facts = [{ label: "Value", value: "oklch(from ink l c h)", color: "oklch(from #111 l c h)" }, { label: "Value in dark", value: "odd(1)", color: "odd(1)" }, { label: "Status", value: "ios" }];
    const swatched = { ...model, references: { "@token:wash": resolved("", facts) } } as unknown as Model;
    await act(() => render(h(Fragment, null, h(RefText, { text: "On @token:wash.", model: swatched }), h(RefCard, null)), document.body));
    await act(() => document.querySelector<HTMLButtonElement>("button")?.click());
    const swatches = [...document.querySelectorAll<HTMLElement>(".ref-card__swatch")];
    expect(swatches.map((el) => el.style.getPropertyValue("--swatch"))).toEqual(["oklch(from #111 l c h)"]);
    vi.unstubAllGlobals();
  });

  it("leads to the same demo", async () => {
    app.host.value = holdsDemo(createMemoryHost({}, { name: "calendar" }), "calendar");
    const card = await open("On @screen:cart.main~empty#list.");
    expect(card.textContent).toContain("Your cart");
    expect(card.querySelector("a")?.getAttribute("href")).toBe("https://starboard.uijig.com/app/?demo=calendar#/screens/cart.main");
    expect(card.textContent).not.toContain("folder");
  });

  it("leaves the demo out once another project is open at the demo's address", async () => {
    history.replaceState(null, "", "/app/?demo=calendar");
    app.host.value = createMemoryHost({}, { name: "calendar" });
    const card = await open("Drawn in @token:ink.");
    expect(card.querySelector("a")?.getAttribute("href")).toBe("https://airframe.uijig.com/app/#/tokens/ink");
  });

  it("jumps to the record in the desktop app beside it", async () => {
    shell.hasSuiteRecord.mockReturnValue(true);
    const card = await open("Drawn in @token:ink.");
    await act(() => card.querySelector("button")?.click());
    expect(shell.jumpToSuiteRecord).toHaveBeenCalledWith("airframe", "token", "ink");
    expect(document.querySelector("[role=dialog]")).toBeNull();
  });

  it.each([["one-line text", RefText], ["Markdown", Markdown]])("marks a broken reference where it stands, and names the nearest, from %s", async (_, as) => {
    const card = await open("At least @token:pay-min.", as);
    expect(document.querySelector("button")?.textContent).toBe("@token:pay-min (not found)");
    expect(card.textContent).toContain("Not found: there is no token pay-min in Airframe's design-system.");
    expect(card.textContent).toContain("Nearest name: @token:pay-target");
    expect(card.querySelector("a")).toBeNull();
  });

  it("knows a bare defect ID", async () => {
    const card = await open("Seen in D-9.");
    expect(card.textContent).toContain("there is no defect D-9");
    expect(card.textContent).not.toContain("Nearest");
  });

  it("goes back to the reference when it is shut, unless focus went elsewhere", async () => {
    const card = await open("Drawn in @token:ink.");
    const shut = Object.assign(new Event("toggle"), { newState: "closed" });
    await act(() => { card.dispatchEvent(shut); });
    expect(document.querySelector("[role=dialog]")).toBeNull();
    expect(document.activeElement?.textContent).toBe("@token:ink");
  });
});
