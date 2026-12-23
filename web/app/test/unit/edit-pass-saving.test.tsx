// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model, Pass } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { EditPass } from "../../src/components/EditPass.tsx";
import { NewPass } from "../../src/components/NewPass.tsx";
import { draftOfPass } from "../../src/model/pass.ts";
import { draftOf, keepDraft, NEW_PASS_DRAFT, passDraftKey } from "../../src/drafts.ts";

const fixture = vi.hoisted(() => ({
  host: { value: { kind: "vscode", canWrite: true, paths: ["gantry.yaml"] } },
  edit: vi.fn(),
  lint: vi.fn(),
  save: vi.fn(),
}));
vi.mock("../../src/store.ts", () => ({
  app: { host: fixture.host, files: { value: { "gantry.yaml": "version: 1" } }, reads: { value: 1 }, model: { value: null }, edit: fixture.save },
}));
vi.mock("../../src/core.ts", () => ({
  getCore: () => ({ edit: fixture.edit, lint: fixture.lint }),
}));

const model = { config: { platforms: [], appearances: [], apps: [] }, rulings: [], passes: [], defects: [], frames: [] } as unknown as Model;
const pass = { id: "001-first", title: "First", date: "2026-12-01", status: "open", platforms: [], appearances: [], apps: [], rulings: [], defects: [], body: "" } as unknown as Pass;
const key = passDraftKey(pass.id);
const submit = () => document.querySelector<HTMLButtonElement>('button[type="submit"]');
const fields = () => document.querySelector<HTMLFieldSetElement>("fieldset.form-fields");

beforeEach(() => {
  Object.defineProperty(HTMLDialogElement.prototype, "showModal", {
    configurable: true,
    value(this: HTMLDialogElement) {
      this.open = true;
    },
  });
});

afterEach(() => {
  render(null, document.body);
  Reflect.deleteProperty(HTMLDialogElement.prototype, "showModal");
  vi.resetAllMocks();
});

it.each([["saved"], ["failed"]])("lets nothing be typed over a pass whose save outlives its dialog (%s)", async (outcome) => {
  const file = "docs/design/passes/001-first.md";
  fixture.edit.mockResolvedValue({ files: { [file]: "title: Second" }, created: [], diagnostics: [] });
  fixture.lint.mockResolvedValue({ diagnostics: [] });
  let finish: (result: unknown) => void = () => {};
  fixture.save.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  keepDraft(key, { ...draftOfPass(pass), title: "Second" });
  const open = () => render(h(EditPass, { model, pass, onDone: () => {} }), document.body);
  open();
  await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
  submit()?.click();
  await vi.waitFor(() => expect(fixture.save).toHaveBeenCalledTimes(1));
  await vi.waitFor(() => expect(fields()?.disabled).toBe(true));

  render(null, document.body);
  open();
  expect(document.body.textContent).toContain("This pass is still being saved.");
  expect(fields()?.disabled).toBe(true);
  expect(submit()?.disabled).toBe(true);

  finish({ outcome, created: [] });
  await vi.waitFor(() => expect(fields()?.disabled).toBe(false));
  expect(draftOf(key)).toBeUndefined();
  expect(fixture.save).toHaveBeenCalledTimes(1);
});

it("leaves what is typed in the project opened while a pass was saving", async () => {
  const first = fixture.host.value;
  fixture.edit.mockResolvedValue({ files: { "docs/design/passes/001-first.md": "title: Second" }, created: [], diagnostics: [] });
  fixture.lint.mockResolvedValue({ diagnostics: [] });
  let finish: (result: unknown) => void = () => {};
  fixture.save.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  keepDraft(key, { ...draftOfPass(pass), title: "Second" });
  render(h(EditPass, { model, pass, onDone: () => {} }), document.body);
  await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
  submit()?.click();
  await vi.waitFor(() => expect(fixture.save).toHaveBeenCalledTimes(1));
  render(null, document.body);

  fixture.host.value = { ...first };
  const other = { ...draftOfPass(pass), title: "Typed in the other project" };
  keepDraft(key, other);
  finish({ outcome: "discarded", created: [] });
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(draftOf(key)).toBe(other);
  keepDraft(key, undefined);
  fixture.host.value = first;
});

it.each([["saved"], ["failed"]])("starts no second pass from a form opened again while the first is saved (%s)", async (outcome) => {
  fixture.edit.mockResolvedValue({ files: { "docs/design/passes/002-second.md": "title: Second" }, created: [], diagnostics: [] });
  fixture.lint.mockResolvedValue({ diagnostics: [] });
  let finish: (result: unknown) => void = () => {};
  fixture.save.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  keepDraft(NEW_PASS_DRAFT, { slug: "second", title: "Second", isSlugEdited: false });
  const open = () => render(h(NewPass, { onDone: () => {} }), document.body);
  open();
  await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
  submit()?.click();
  await vi.waitFor(() => expect(fixture.save).toHaveBeenCalledTimes(1));

  render(null, document.body);
  open();
  expect(document.body.textContent).toContain("This pass is still being saved.");
  expect(fields()?.disabled).toBe(true);
  expect(submit()?.disabled).toBe(true);

  finish({ outcome, created: [] });
  await vi.waitFor(() => expect(fields()?.disabled).toBe(false));
  // The draft went with the write, so the form is empty, not ready to start the same pass again.
  expect(draftOf(NEW_PASS_DRAFT)).toBeUndefined();
  expect(submit()?.disabled).toBe(true);
  expect(fixture.save).toHaveBeenCalledTimes(1);
});
