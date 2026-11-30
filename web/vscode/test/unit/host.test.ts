// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// WorkspaceHost against the real gantry.wasm: the two-step scope, the
// skipped folders, and unsaved buffers laid over the disk.

import { fileURLToPath } from "node:url";

import { afterAll, beforeEach, describe, expect, it, vi } from "vitest";

import { createClient } from "@c65llc/gantry-core";

import { nodeTransport } from "../../src/core.ts";
import { WorkspaceHost } from "../../src/host.ts";
import { FileType, Uri, workspace } from "vscode";

import { disk } from "./vscode-stub.ts";

const coreDir = fileURLToPath(new URL("../../../core/", import.meta.url));

/** web/core's test worker, which Node runs from TypeScript, on the module `make wasm` built. */
const core = createClient(
  nodeTransport({
    worker: `${coreDir}test/node-worker.ts`,
    wasm: `${coreDir}dist/gantry.wasm`,
    wasmExec: `${coreDir}dist/wasm_exec.js`,
  }),
);
afterAll(() => core.close());

const encoder = new TextEncoder();

/** A content directory other than docs/design, so heads need the second scope. */
const CONFIG = `version: 1
content: ledger
platforms:
  ios:
    label: iOS
    tests: ["**/*.swift"]
`;

const MANIFEST = `frames:
  - id: f-ios
    sha256: "${"a".repeat(64)}"
    bytes: 3000
    mime: image/png
    platform: ios
    appearance: light
`;

const blob = `ledger/evidence/blobs/aa/${"a".repeat(64)}.png`;

beforeEach(() => {
  disk.clear();
  const files: Record<string, string | Uint8Array> = {
    "gantry.yaml": CONFIG,
    "ledger/rulings/tabs.md": "---\nid: tabs\n---\n",
    "ledger/evidence/manifest.yaml": MANIFEST,
    [blob]: new Uint8Array(3000).fill(65),
    "tests/TabsTests.swift": "class TabsTests { func testA() {} }\n",
    "src/app.ts": "not read",
    ".git/HEAD.swift": "ref: refs/heads/main\n",
    "node_modules/pkg/Vendored.swift": "class V { func testV() {} }\n",
    "vendor/node_modules/deep/Deep.swift": "",
  };
  for (const [name, data] of Object.entries(files)) {
    disk.set(`/p/${name}`, typeof data === "string" ? encoder.encode(data) : data);
  }
});

const host = () => new WorkspaceHost(Uri.file("/p"), (files) => core.scope(files));

describe("WorkspaceHost", () => {
  it("reads what the two-step scope names, and only that", async () => {
    const sel = await host().readAll();
    expect(sel.content).toBe("ledger");
    expect(Object.keys(sel.files).sort()).toEqual(
      [blob, "gantry.yaml", "ledger/evidence/manifest.yaml", "ledger/rulings/tabs.md", "tests/TabsTests.swift"].sort(),
    );
    expect([...sel.heads]).toEqual([blob]); // named only after the manifest was read in
    expect(sel.files[blob]).toBe("A".repeat(1024)); // a head, not the whole blob
    expect(sel.files["ledger/rulings/tabs.md"]).toBe("---\nid: tabs\n---\n");
  });

  it("skips .git and node_modules at any depth, even where a test glob matches", async () => {
    const { files } = await host().readAll();
    for (const name of Object.keys(files)) {
      expect(name.split("/")).not.toContain(".git");
      expect(name.split("/")).not.toContain("node_modules");
    }
  });

  it("skips a symlinked ignore file even if its buffer is open", async () => {
    disk.set("/p/gantry.yaml", encoder.encode(CONFIG + "lint:\n  retiredPaths: {old.md: new.md}\n"));
    disk.set("/p/.gitignore", encoder.encode("src/\n"));
    const h = host();
    h.overlay(".gitignore", "src/\n");
    const readDirectory = workspace.fs.readDirectory.bind(workspace.fs);
    const list = vi.spyOn(workspace.fs, "readDirectory").mockImplementation(async (dir) =>
      (await readDirectory(dir)).map(([name, type]) =>
        [name, name === ".gitignore" ? type | FileType.SymbolicLink : type]),
    );
    try {
      const selected = await h.readAll();
      expect(selected.paths).not.toContain(".gitignore");
      expect(selected.files["src/app.ts"]).toBe("not read");
    } finally {
      list.mockRestore();
    }
  });

  it("reads an unsaved buffer instead of the file, and the file again once it is cleared", async () => {
    const h = host();
    h.overlay("ledger/rulings/tabs.md", "---\nid: tabs\nnoun: Tabs\n---\n");
    expect((await h.readAll()).files["ledger/rulings/tabs.md"]).toBe("---\nid: tabs\nnoun: Tabs\n---\n");
    expect(h.overlaid()).toEqual(["ledger/rulings/tabs.md"]);
    h.overlay("ledger/rulings/tabs.md", null);
    expect((await h.readAll()).files["ledger/rulings/tabs.md"]).toBe("---\nid: tabs\n---\n");
    expect(h.overlaid()).toEqual([]);
  });

  it("lists a buffer whose file is not on disk, and an overlaid gantry.yaml rescopes", async () => {
    const h = host();
    h.overlay("ledger/rulings/new.md", "---\nid: new\n---\n");
    h.overlay("gantry.yaml", CONFIG.replace("content: ledger", "content: elsewhere"));
    const sel = await h.readAll();
    expect(sel.content).toBe("elsewhere");
    expect(Object.keys(sel.files)).not.toContain("ledger/rulings/tabs.md");
    h.overlay("gantry.yaml", null);
    expect((await h.readAll()).files["ledger/rulings/new.md"]).toBe("---\nid: new\n---\n");
  });

  describe("Airframe files", () => {
    const AIRFRAME_RULING = `---
id: tabs
noun: Tabs
status: ruled
apps: all
owner: system
cells:
  ios: "A bar, see @token:bar-h."
assertions:
  - {kind: ui-test, ref: TabsTests.testA, platform: ios}
---
Body.
`;
    const token = "design-system/base.tokens.json";
    const refFindings = async (files: Record<string, string>) =>
      (await core.lint(files)).diagnostics.filter((d) => d.rule === "ref-unresolved").map((d) => d.message);

    beforeEach(() => {
      disk.set("/p/ledger/rulings/tabs.md", encoder.encode(AIRFRAME_RULING));
      disk.set("/p/airframe.yaml", encoder.encode("version: 1\n"));
      disk.set(`/p/${token}`, encoder.encode('{"bar": {"w": {"$value": 1}}}'));
    });

    it("an unsaved token rename resolves a ref before saving", async () => {
      const h = host();
      expect(await refFindings((await h.readAll()).files)).toHaveLength(1);
      h.overlay(token, '{"bar": {"h": {"$value": 1}}}');
      expect(await refFindings((await h.readAll()).files)).toEqual([]);
      h.overlay(token, null);
      expect(await refFindings((await h.readAll()).files)).toHaveLength(1);
    });

    it("a token file that exists only as a buffer does not fail the read", async () => {
      disk.delete(`/p/${token}`);
      const h = host();
      h.overlay(token, '{"bar": {"h": {"$value": 1}}}');
      const sel = await h.readAll();
      expect(sel.files[token]).toBe('{"bar": {"h": {"$value": 1}}}');
      expect(await refFindings(sel.files)).toEqual([]);
    });
  });
});
