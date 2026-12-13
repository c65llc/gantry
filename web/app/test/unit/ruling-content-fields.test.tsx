// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import { h, render } from "preact";
import { useState } from "preact/hooks";
import { act } from "preact/test-utils";
import { afterEach, expect, it } from "vitest";
import type { Ruling } from "@c65llc/gantry-core";
import { emptyDraft } from "../../src/model/amend.ts";
import type { AmendDraft } from "../../src/model/amend.ts";
import { RulingContentFields } from "../../src/components/RulingContentFields.tsx";

const ruling = { body: "Native rows 🐟", cells: { macos: { default: "Keyboard", apps: { corten: "Return inserts", retired: "Old answer" } } } } as unknown as Ruling;
let host: HTMLDivElement | null = null;
let latest: Pick<AmendDraft, "body" | "cells"> = {};
afterEach(async () => { const container = host; if (container) { await act(async () => render(null, container)); container.remove(); } host = null; });
async function mount() {
  host = document.createElement("div"); document.body.append(host); latest = {};
  function Harness() {
    const [value, setValue] = useState<typeof latest>({});
    return h(RulingContentFields, { config: { platforms: ["macos", "android"], apps: ["corten", "constructor"] }, ruling, value, onChange: (update) => { setValue(current => { latest = update(current); return latest; }); } });
  }
  await act(async () => render(h(Harness, {}), host as HTMLDivElement));
  return host;
}
function control<T extends HTMLInputElement | HTMLTextAreaElement>(root: HTMLElement, label: string): T {
  const target = [...root.querySelectorAll("label")].find((item) => item.textContent === label);
  const input = target?.htmlFor ? document.getElementById(target.htmlFor) : target?.querySelector("input,textarea");
  if (!input) throw new Error(`Missing control ${label}`);
  return input as T;
}
it("shows the full answer, configured defaults and inherited app values without preparing changes", async () => {
  const root = await mount();
  expect(control<HTMLTextAreaElement>(root, "Current answer (Markdown)").value).toBe(ruling.body);
  expect(control<HTMLTextAreaElement>(root, "macos default").value).toBe("Keyboard");
  expect(control<HTMLInputElement>(root, "android / corten: use platform default").checked).toBe(true);
  expect(control<HTMLTextAreaElement>(root, "macos / constructor override").value).toBe("Keyboard");
  expect(latest).toEqual({});
});
it("edits the answer and default while retaining the other content draft", async () => {
  const root = await mount();
  const body = control<HTMLTextAreaElement>(root, "Current answer (Markdown)");
  await act(async () => { body.value = ""; body.dispatchEvent(new Event("input", { bubbles: true })); });
  const cell = control<HTMLTextAreaElement>(root, "macos default");
  await act(async () => { cell.value = "New keyboard"; cell.dispatchEvent(new Event("input", { bubbles: true })); });
  expect(latest).toEqual({ body: "", cells: { macos: { default: "New keyboard" } } });
});
it("resets an app override and enables a literal constructor app override", async () => {
  const root = await mount();
  await act(async () => control<HTMLInputElement>(root, "macos / corten: use platform default").click());
  expect(latest.cells?.macos?.apps?.corten).toBe(null);
  const inherited = control<HTMLTextAreaElement>(root, "macos / corten override");
  expect(inherited.disabled).toBe(true); expect(inherited.value).toBe("Keyboard");
  await act(async () => control<HTMLInputElement>(root, "macos / constructor: use platform default").click());
  expect(latest.cells?.macos?.apps?.constructor).toBe("Keyboard");
});
it("allows an orphan override to reset without creating new orphan assignments", async () => {
  const root = await mount();
  expect(control<HTMLTextAreaElement>(root, "macos / retired override").disabled).toBe(true);
  await act(async () => control<HTMLInputElement>(root, "macos / retired: use platform default").click());
  expect(latest.cells?.macos?.apps?.retired).toBe(null);
  expect(control<HTMLInputElement>(root, "macos / retired: use platform default").disabled).toBe(true);
});


it("keeps answer, both platform defaults and the latest inherited value in one input batch", async () => {
  const root = await mount();
  const body = control<HTMLTextAreaElement>(root, "Current answer (Markdown)");
  const macos = control<HTMLTextAreaElement>(root, "macos default");
  const android = control<HTMLTextAreaElement>(root, "android default");
  await act(async () => {
    body.value = "Batched answer 🐟"; body.dispatchEvent(new Event("input", { bubbles: true }));
    macos.value = "New keyboard default"; macos.dispatchEvent(new Event("input", { bubbles: true }));
    android.value = "New touch default"; android.dispatchEvent(new Event("input", { bubbles: true }));
    control<HTMLInputElement>(root, "macos / constructor: use platform default").click();
  });
  expect(latest).toEqual({ body: "Batched answer 🐟", cells: {
    macos: { default: "New keyboard default", apps: { constructor: "New keyboard default" } },
    android: { default: "New touch default" },
  } });
});

it("does not replace newer amendment metadata with the content controls' rendered snapshot", async () => {
  host = document.createElement("div"); document.body.append(host);
  let snapshot = emptyDraft();
  function Harness() {
    const [draft, setDraft] = useState<AmendDraft>(emptyDraft);
    const summary = (value: string) => setDraft(current => { snapshot = { ...current, summary: value }; return snapshot; });
    return <>
      <label for="batch-summary">Summary</label>
      <input id="batch-summary" value={draft.summary} onInput={event => summary(event.currentTarget.value)} />
      <RulingContentFields config={{ platforms: ["macos"], apps: ["corten"] }} ruling={ruling} value={draft}
        onChange={update => setDraft(current => { snapshot = { ...current, ...update(current) }; return snapshot; })} />
    </>;
  }
  const container = host;
  await act(async () => render(h(Harness, {}), container));
  const summary = control<HTMLInputElement>(container, "Summary");
  const body = control<HTMLTextAreaElement>(container, "Current answer (Markdown)");
  await act(async () => {
    summary.value = "Newer metadata"; summary.dispatchEvent(new Event("input", { bubbles: true }));
    body.value = "New answer"; body.dispatchEvent(new Event("input", { bubbles: true }));
  });
  expect(snapshot.summary).toBe("Newer metadata");
  expect(snapshot.body).toBe("New answer");
});
