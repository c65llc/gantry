// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { NewDefect } from "../../src/components/NewDefect.tsx";
import { defectDraftKey, draftOf, keepDraft } from "../../src/drafts.ts";

const fixture = vi.hoisted(() => ({
  host: { value: { kind: "vscode", canWrite: true, paths: ["gantry.yaml"] } },
  edit: vi.fn(),
  lint: vi.fn(),
  save: vi.fn(),
}));
vi.mock("../../src/store.ts", () => ({
  app: { host: fixture.host, files: { value: { "gantry.yaml": "version: 1" } }, reads: { value: 1 }, model: { value: { config: { content: "docs/design" } } }, edit: fixture.save },
}));
vi.mock("../../src/core.ts", () => ({
  getCore: () => ({ edit: fixture.edit, lint: fixture.lint }),
}));

const model = {
  config: { classes: ["unseen"], severities: ["polish"], platforms: [], apps: [] },
  rulings: [],
  frames: [],
} as unknown as Model;
const file = "docs/design/defects/D-043.md";
const draft = { title: "Look at @ruling:unknown", class: "unseen", severity: "polish" };

async function openDefect(kind: string) {
  fixture.host.value.kind = kind;
  fixture.edit.mockResolvedValue({
    files: { [file]: "title: Look at @ruling:unknown" },
    created: ["D-043"],
    diagnostics: [{ file, rule: "ref-unresolved", severity: "error", message: "Unresolved ruling unknown" }],
  });
  fixture.lint.mockResolvedValue({ diagnostics: [] });
  render(h(NewDefect, { model, initial: draft, onDone: () => {} }), document.body);
  await vi.waitFor(() => expect(document.body.textContent).toContain(file));
}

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

it("keeps prospective edit diagnostics in the VS Code embedded preview", async () => {
  await openDefect("vscode");
  expect(fixture.lint).not.toHaveBeenCalled();
  expect(document.body.textContent).toContain("Unresolved ruling unknown");
});

it("lints the prospective whole project in the desktop app", async () => {
  await openDefect("tauri");
  expect(document.body.textContent).toContain("Checks that read git history run only from the command line.");
  expect(fixture.lint).toHaveBeenCalledWith(
    { "gantry.yaml": "version: 1", [file]: "title: Look at @ruling:unknown" },
    { paths: ["gantry.yaml", file] },
  );
  expect(fixture.edit.mock.calls[0]?.[1]).toEqual([expect.objectContaining({ op: "new-defect" }), { op: "generate" }]);
});

it("names the generated pages the save refreshes instead of showing them as changes", async () => {
  await openDefect("tauri");
  fixture.edit.mockResolvedValue({
    files: { [file]: "x", "docs/design/generated/ledger.md": "y", "docs/design/generated/defects.md": "z" },
    created: ["D-043"],
    diagnostics: [],
  });
  render(null, document.body);
  render(h(NewDefect, { model, initial: draft, onDone: () => {} }), document.body);
  await vi.waitFor(() => expect(document.body.textContent).toContain("Also refreshes 2 generated pages: defects.md, ledger.md."));
  expect(document.querySelectorAll(".edit-preview__file")).toHaveLength(1);
});

it.each([["saved"], ["failed"]])("files a defect once when its dialog is closed and opened again while it saves (%s)", async (outcome) => {
  const key = defectDraftKey(undefined, draft);
  keepDraft(key, { ...draft, body: "", rulings: [], platforms: [], apps: [], frames: [] });
  let finish: (result: unknown) => void = () => {};
  fixture.save.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  const submit = () => document.querySelector<HTMLButtonElement>('button[type="submit"]');
  await openDefect("tauri");
  await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
  submit()?.click();
  await vi.waitFor(() => expect(fixture.save).toHaveBeenCalledTimes(1));

  render(null, document.body);
  await openDefect("tauri");
  expect(document.body.textContent).toContain("This defect is still being saved.");
  expect(submit()?.disabled).toBe(true);

  finish({ outcome, created: ["D-043"] });
  // Written, or kept for the notice's Save again: either way the draft must not file it a second time.
  await vi.waitFor(() => expect(draftOf(key)).toBeUndefined());
  await vi.waitFor(() => expect(document.body.textContent).not.toContain("still being saved"));
  expect(fixture.save).toHaveBeenCalledTimes(1);
});
