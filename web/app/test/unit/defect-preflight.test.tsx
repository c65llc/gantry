// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// @vitest-environment jsdom

import type { Model } from "@c65llc/gantry-core";
import { h, render } from "preact";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { NewDefect } from "../../src/components/NewDefect.tsx";

const fixture = vi.hoisted(() => ({
  host: { value: { kind: "vscode", canWrite: true, paths: ["gantry.yaml"] } },
  edit: vi.fn(),
  lint: vi.fn(),
}));
vi.mock("../../src/store.ts", () => ({
  app: { host: fixture.host, files: { value: { "gantry.yaml": "version: 1" } }, reads: { value: 1 } },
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
  expect(document.body.textContent).toContain("Project preflight");
  expect(fixture.lint).toHaveBeenCalledWith(
    { "gantry.yaml": "version: 1", [file]: "title: Look at @ruling:unknown" },
    { paths: ["gantry.yaml", file] },
  );
});
