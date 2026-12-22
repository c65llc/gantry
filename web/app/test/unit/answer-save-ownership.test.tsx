// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom
import { h, render } from "preact";
import { act } from "preact/test-utils";
import { afterEach, expect, it, vi } from "vitest";
import type { EditOp, Model, Ruling } from "@c65llc/gantry-core";

const core = vi.hoisted(() => ({ edit: vi.fn() }));
vi.mock("../../src/core.ts", () => ({ getCore: () => core }));

import { AnswerForm } from "../../src/components/AnswerForm.tsx";
import { draftOf, keepDraft, rulingDraftKey } from "../../src/drafts.ts";
import { MemoryHost } from "../../src/host/memory.ts";
import type { AnswerDraft } from "../../src/model/answer.ts";
import { app } from "../../src/store.ts";

const ruling = { id: "tab-bar", noun: "Tab bar", owner: "system", status: "proposed", body: "", cells: {}, amendments: [], fields: {}, assertions: [], refs: [] } as unknown as Ruling;
const model = { config: { gates: {}, platforms: ["web"], apps: [], owners: ["system", "app"], requiredRulingFields: ["owner"] }, rulings: [ruling], passes: [], frames: [] } as unknown as Model;
const key = rulingDraftKey("answer", ruling.id);
const original = { host: app.host.value, files: app.files.value };
let root: HTMLElement;

afterEach(async () => {
  await act(async () => render(null, root));
  root.remove();
  keepDraft(key, undefined);
  app.host.value = original.host;
  app.files.value = original.files;
  vi.restoreAllMocks();
});

async function open(): Promise<void> {
  core.edit.mockResolvedValue({ files: { "ruling.md": "First" }, diagnostics: [] });
  app.host.value = new MemoryHost({}, { name: "Corten" });
  app.files.value = { "ruling.md": "Original" };
  root = document.body.appendChild(document.createElement("div"));
  await act(async () => render(h(AnswerForm, { model, ruling }), root));
}

const button = (name: string): HTMLButtonElement => {
  const found = [...root.querySelectorAll("button")].find((b) => b.textContent === name);
  if (!found) throw new Error(`Missing button ${name}`);
  return found;
};
const press = (name: string) => act(async () => button(name).click());
const type = (draft: AnswerDraft) => act(async () => keepDraft(key, draft));
const sent = (apply: { mock: { calls: [EditOp[], ...unknown[]][] } }, at: number) => apply.mock.calls[at]?.[0][0];

it("saves an assertion once when the answer is edited while its draft saves", async () => {
  let finish!: (outcome: "saved") => void;
  const apply = vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; })).mockResolvedValue("saved");
  await open();
  await type({ body: "At the bottom.", assertions: ["ui-test:web:T.a"] });
  await vi.waitFor(() => expect(button("Save draft").disabled).toBe(false));
  await press("Save draft");
  await type({ body: "At the top.", assertions: ["ui-test:web:T.a"] });
  await act(async () => finish("saved"));
  expect(draftOf(key)).toEqual({ body: "At the top.", assertions: [] });
  await press("Save draft");
  expect(sent(apply, 0)).toMatchObject({ assertions: ["ui-test:web:T.a"] });
  expect(sent(apply, 1)).not.toHaveProperty("assertions");
});

it("keeps what was typed after a failed save once the retry lands", async () => {
  let finish!: (outcome: "failed") => void;
  vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  vi.spyOn(app, "retrySave").mockResolvedValue("saved");
  await open();
  await type({ body: "At the bottom.", assertions: ["ui-test:web:T.a"] });
  await press("Save draft");
  await type({ body: "At the top.", assertions: ["ui-test:web:T.a"] });
  await act(async () => finish("failed"));
  await press("Retry save");
  expect(draftOf(key)).toEqual({ body: "At the top.", assertions: [] });
});

it("keeps what was typed after a failed save when the project is read again", async () => {
  let finish!: (outcome: "failed") => void;
  vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await open();
  await type({ body: "At the bottom." });
  await press("Save draft");
  await type({ body: "At the top." });
  await act(async () => finish("failed"));
  await act(async () => { app.reads.value++; });
  expect(draftOf(key)).toEqual({ body: "At the top." });
});

it("offers no second save to a form drawn again while the first is still running", async () => {
  let finish!: (outcome: "saved") => void;
  const apply = vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await open();
  await type({ body: "At the bottom." });
  await vi.waitFor(() => expect(button("Save draft").disabled).toBe(false));
  await press("Save draft");
  await act(async () => render(null, root));
  await act(async () => render(h(AnswerForm, { model, ruling }), root));
  expect(button("Save draft").disabled).toBe(true);
  await press("Save draft");
  expect(apply).toHaveBeenCalledTimes(1);
  await act(async () => finish("saved"));
  expect(draftOf(key)).toBeUndefined();
});

it("comes back to a failed save as one to retry, not to make again", async () => {
  let finish!: (outcome: "failed") => void;
  const apply = vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  const retry = vi.spyOn(app, "retrySave").mockResolvedValue("saved");
  await open();
  await type({ body: "At the bottom.", assertions: ["ui-test:web:T.a"] });
  await vi.waitFor(() => expect(button("Save draft").disabled).toBe(false));
  await press("Save draft");
  await type({ body: "At the top.", assertions: ["ui-test:web:T.a"] });
  app.dirty.value = new Set(["ruling.md"]);
  await act(async () => finish("failed"));
  const again = async () => {
    await act(async () => render(null, root));
    await act(async () => render(h(AnswerForm, { model, ruling }), root));
  };
  await again();
  await press("Retry save");
  expect(apply).toHaveBeenCalledTimes(1);
  expect(retry).toHaveBeenCalledTimes(1);
  expect(draftOf(key)).toEqual({ body: "At the top.", assertions: [] });
});

it("comes back to a failed save that the notice wrote meanwhile as saved", async () => {
  vi.spyOn(app, "apply").mockResolvedValue("failed");
  await open();
  await type({ body: "At the bottom." });
  await vi.waitFor(() => expect(button("Save draft").disabled).toBe(false));
  app.dirty.value = new Set(["ruling.md"]);
  await press("Save draft");
  await act(async () => render(null, root));
  app.dirty.value = new Set();
  await act(async () => render(h(AnswerForm, { model, ruling }), root));
  expect(root.textContent).toContain("Draft saved.");
  expect(button("Save draft").disabled).toBe(true);
});

it("offers no way to clear an owner, which an answer cannot save", async () => {
  await open();
  const owners = [...root.querySelectorAll("select")].find((s) => s.value === "system");
  expect([...(owners?.options ?? [])].map((o) => o.value)).toEqual(["system", "app"]);
});

it("adds an assertion a core test holds, for a project with a core", async () => {
  await open();
  const platforms = () => [...root.querySelectorAll<HTMLOptionElement>("[role=group] select:last-of-type option")].map((o) => o.value);
  expect(platforms()).toEqual(["web"]);
  const config = { ...model.config, core: true };
  await act(async () => render(h(AnswerForm, { model: { ...model, config }, ruling }), root));
  expect(platforms()).toEqual(["web", "core"]);
});

it("offers a retry in the form drawn again before the save failed", async () => {
  let finish!: (outcome: "failed") => void;
  const apply = vi.spyOn(app, "apply").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  const retry = vi.spyOn(app, "retrySave").mockResolvedValue("saved");
  await open();
  await type({ body: "At the bottom.", assertions: ["ui-test:web:T.a"] });
  await vi.waitFor(() => expect(button("Save draft").disabled).toBe(false));
  app.dirty.value = new Set(["ruling.md"]);
  await press("Save draft");
  await act(async () => render(null, root));
  await act(async () => render(h(AnswerForm, { model, ruling }), root));
  await act(async () => finish("failed"));
  await press("Retry save");
  expect(apply).toHaveBeenCalledTimes(1);
  expect(retry).toHaveBeenCalledTimes(1);
  expect(draftOf(key)).toBeUndefined();
  expect(button("Save draft").disabled).toBe(true);
  app.dirty.value = new Set();
});
