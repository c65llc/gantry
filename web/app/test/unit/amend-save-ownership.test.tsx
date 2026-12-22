// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, expect, it, vi } from "vitest";
import type { Model, Ruling } from "@c65llc/gantry-core";
const core = vi.hoisted(() => ({ edit: vi.fn() }));
vi.mock("../../src/core.ts", () => ({ getCore: () => core }));
import { AmendForm } from "../../src/components/AmendForm.tsx";
import { keepDraft } from "../../src/drafts.ts";
import { app } from "../../src/store.ts";
import { MemoryHost } from "../../src/host/memory.ts";
const ruling = { id: "outline-row", body: "Original", cells: { macos: { default: "Original keyboard", apps: { corten: "Original app answer" } }, android: { default: "Original touch", apps: {} } }, amendments: [], fields: {}, assertions: [], refs: [] } as unknown as Ruling;
const model = { config: { gates: {}, platforms: ["macos", "android"], apps: ["corten"] }, rulings: [ruling], passes: [], frames: [] } as unknown as Model;
const originalHost = app.host.value;
const originalFiles = app.files.value;
const originalReads = app.reads.value;
let root: HTMLElement | null = null;
afterEach(async () => {
  if (root) { const element = root; await act(async () => render(null, element)); element.remove(); }
  keepDraft("ruling:outline-row", undefined);
  root = null; app.host.value = originalHost; app.files.value = originalFiles; app.reads.value = originalReads; vi.restoreAllMocks();
});
function control<T extends HTMLInputElement | HTMLTextAreaElement>(root: HTMLElement, name: string): T {
  const label = [...root.querySelectorAll("label")].find((candidate) => candidate.textContent === name);
  const element = label?.htmlFor ? document.getElementById(label.htmlFor) : null;
  if (!element) throw new Error(`Missing control ${name}`);
  return element as T;
}
it.each(["saved", "pending", "retry saved", "retry pending", "unchanged saved", "unchanged pending", "cancel saved", "cancel error", "project saved", "ruling saved", "reload saved", "double saved", "project error", "ruling error", "reload error", "unchanged error", "unmounted saved", "unmounted error", "own reload", "cancel reloaded", "project reloaded", "ruling reloaded", "unmounted reloaded", "cancel failed", "cancel same failed", "cancel same saved"] as const)("keeps newer content after an earlier amendment finishes: %s", async (scenario) => {
  core.edit.mockResolvedValue({ files: { "ruling.md": "First" }, diagnostics: [] });
  app.host.value = new MemoryHost({}, { name: "Corten" }); app.files.value = { "ruling.md": "Original" };
  let finish!: () => void;
  let reject!: (error: Error) => void;
  const pending = new Promise<"saved" | "pending" | "failed" | "reloaded">((resolve, no) => {
    reject = no;
    finish = () => resolve((scenario === "own reload" || scenario.endsWith("reloaded")) ? "reloaded" : (scenario.startsWith("retry") || scenario.endsWith("failed")) ? "failed" : scenario.endsWith("pending") ? "pending" : "saved");
  });
  const retry = vi.spyOn(app, "retrySave").mockResolvedValue(scenario === "retry pending" ? "pending" : "saved");
  const applied = scenario === "own reload" ? pending.then((outcome) => { app.reads.value++; return outcome; }) : pending;
  const apply = vi.spyOn(app, "apply").mockReturnValue(applied);
  const element = document.body.appendChild(document.createElement("div")); root = element;
  await act(async () => render(h(AmendForm, { model, ruling }), element));
  const toggle = element.querySelector("button");
  if (!toggle) throw new Error("Missing amendment toggle");
  await act(async () => toggle.click());
  const body = control<HTMLTextAreaElement>(element, "Current answer (Markdown)");
  const summary = control<HTMLInputElement>(element, "Summary");
  const form = element.querySelector("form");
  if (!form) throw new Error("Missing amendment form");
  await act(async () => {
    summary.value = "First amendment"; summary.dispatchEvent(new Event("input", { bubbles: true }));
    body.value = "First answer"; body.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await vi.waitFor(async () => {
    await act(async () => {});
    const save = form.querySelector<HTMLButtonElement>('button[type="submit"]');
    expect(save?.disabled).toBe(false);
  });
  try {
    await act(async () => {
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      if (scenario === "double saved") form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    });
    expect(apply).toHaveBeenCalledTimes(1);
    const isObsolete = /^(cancel|project|ruling|reload|unmounted)/.test(scenario);
    if (scenario.startsWith("unmounted")) {
      await act(async () => render(null, element));
      await act(async () => render(h(AmendForm, { model, ruling }), element));
      // What was typed is kept, so the form comes back open with it.
      expect(control<HTMLInputElement>(element, "Summary").value).toBe("First amendment");
      // It is still being written, so it is not offered again.
      await vi.waitFor(async () => {
        await act(async () => {});
        expect(element.querySelector(".amend__diff")).not.toBeNull();
      });
      expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
    } else if (scenario.startsWith("cancel")) {
      const closeButton = [...form.querySelectorAll("button")].find((button) => button.textContent === "Close");
      if (!closeButton) throw new Error("Missing Close");
      await act(async () => closeButton.click());
      await act(async () => toggle.click());
    } else if (scenario.startsWith("project")) {
      await act(async () => { app.host.value = new MemoryHost({}, { name: "Other project" }); render(h(AmendForm, { model, ruling }), element); });
    } else if (scenario.startsWith("ruling")) {
      await act(async () => render(h(AmendForm, { model, ruling: { ...ruling, id: "other-row" } }), element));
    } else if (scenario.startsWith("reload")) {
      await act(async () => { app.reads.value++; render(h(AmendForm, { model, ruling }), element); });
    }
    if (!scenario.startsWith("unchanged") && !scenario.startsWith("cancel same")) await act(async () => {
      const currentBody = control<HTMLTextAreaElement>(element, "Current answer (Markdown)");
      currentBody.value = "Newer answer 🐟"; currentBody.dispatchEvent(new Event("input", { bubbles: true }));
      const currentSummary = control<HTMLInputElement>(element, "Summary");
      currentSummary.value = "Newer summary"; currentSummary.dispatchEvent(new Event("input", { bubbles: true }));
      const macos = control<HTMLTextAreaElement>(element, "macos default");
      macos.value = "Newer keyboard answer"; macos.dispatchEvent(new Event("input", { bubbles: true }));
      const android = control<HTMLTextAreaElement>(element, "android default");
      android.value = "Newer touch answer"; android.dispatchEvent(new Event("input", { bubbles: true }));
      const application = control<HTMLTextAreaElement>(element, "macos / corten override");
      application.value = "Newer app answer"; application.dispatchEvent(new Event("input", { bubbles: true }));
    });
    if (scenario.startsWith("cancel")) {
      await vi.waitFor(async () => {
        await act(async () => {});
        expect(element.querySelector(".amend__diff")).not.toBeNull();
      });
      expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
      expect(element.querySelector<HTMLFieldSetElement>("fieldset")?.disabled).toBe(false);
      await act(async () => { element.querySelector("form")?.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })); });
      expect(apply).toHaveBeenCalledTimes(1);
    }
    if (isObsolete && !scenario.startsWith("cancel")) await vi.waitFor(async () => {
      await act(async () => {});
      expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false);
    });
    if (scenario === "cancel same saved") control<HTMLInputElement>(element, "Summary").focus();
    await act(async () => {
      if (scenario.endsWith("error")) reject(new Error("Original disk failure")); else finish();
      await applied.catch(() => undefined);
    });
    if (scenario.startsWith("retry") || scenario.endsWith("failed")) {
      const retryButton = element.querySelector<HTMLButtonElement>('button[type="submit"]');
      if (!retryButton) throw new Error("Missing retry control");
      expect(retryButton.textContent).toBe("Retry save");
      await act(async () => retryButton.click());
      expect(retry).toHaveBeenCalledTimes(1);
    }
    if (scenario === "cancel same saved") {
      expect(element.querySelector("form")).not.toBeNull();
      expect(control<HTMLInputElement>(element, "Summary").value).toBe("");
      expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
      expect(document.activeElement).not.toBe(toggle);
    } else if (scenario === "unchanged error") {
      expect(element.querySelector("form")).not.toBeNull();
      expect(control<HTMLTextAreaElement>(element, "Current answer (Markdown)").value).toBe("First answer");
      expect(element.querySelector('[role="status"]')?.textContent).toContain("Original disk failure");
      expect(element.querySelector('[role="status"]')?.textContent).toContain("save again");
    } else if (scenario.startsWith("unchanged") || scenario === "cancel same failed") {
      expect(element.querySelector("form")).toBeNull();
      expect(document.activeElement).toBe(toggle);
    } else {
      expect(element.querySelector("form")).not.toBeNull();
      expect(control<HTMLTextAreaElement>(element, "Current answer (Markdown)").value).toBe("Newer answer 🐟");
      expect(control<HTMLInputElement>(element, "Summary").value).toBe("Newer summary");
      expect(control<HTMLTextAreaElement>(element, "macos default").value).toBe("Newer keyboard answer");
      expect(control<HTMLTextAreaElement>(element, "android default").value).toBe("Newer touch answer");
      expect(control<HTMLTextAreaElement>(element, "macos / corten override").value).toBe("Newer app answer");
      if (scenario === "own reload") expect(element.querySelector('[role="status"]')?.textContent).toContain("changed on disk");
      else if (isObsolete && !scenario.endsWith("failed")) expect(element.querySelector('[role="status"]')?.textContent).toBe("");
      else expect(element.querySelector('[role="status"]')?.textContent).toContain("newer draft");
    }
    expect(apply.mock.calls[0]?.[0]).toEqual([expect.objectContaining({ body: "First answer" })]);
  } finally { await act(async () => { finish(); await applied.catch(() => undefined); }); }
});

it("does not offer an amendment again after its write failed while the reader was elsewhere", async () => {
  core.edit.mockResolvedValue({ files: { "ruling.md": "First" }, diagnostics: [] });
  app.host.value = new MemoryHost({}, { name: "Corten" }); app.files.value = { "ruling.md": "Original" };
  let fail!: () => void;
  const failed = new Promise<"failed">((resolve) => { fail = () => resolve("failed"); });
  vi.spyOn(app, "apply").mockReturnValue(failed);
  const element = document.body.appendChild(document.createElement("div")); root = element;
  await act(async () => render(h(AmendForm, { model, ruling }), element));
  await act(async () => element.querySelector("button")?.click());
  const summary = control<HTMLInputElement>(element, "Summary");
  await act(async () => { summary.value = "First amendment"; summary.dispatchEvent(new Event("input", { bubbles: true })); });
  await vi.waitFor(async () => {
    await act(async () => {});
    expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false);
  });
  await act(async () => { element.querySelector("form")?.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })); });
  await act(async () => render(null, element));
  await act(async () => { fail(); await failed; });
  // The amendment is in the files, for the notice's Save again: a form that offered it too would add it twice.
  await act(async () => render(h(AmendForm, { model, ruling }), element));
  expect(element.querySelector("form")).toBeNull();
});
