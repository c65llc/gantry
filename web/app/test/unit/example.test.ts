// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// "Try the example" opens examples/reference-slice as bundled at build
// time: every file of it, dotfiles included (core reads .gitattributes to
// check the evidence store), and it lints as the CLI lints the folder:
// clean, its history rules skipped.

import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { EXAMPLE_NAME, exampleFiles } from "../../src/example.ts";
import { createMemoryHost } from "../../src/host/memory.ts";
import { examples, readTree, realCore } from "./real-core.ts";

describe("the bundled example", () => {
  it("is examples/reference-slice, every file of it", () => {
    const disk = readTree(join(examples, "reference-slice"));
    const decoder = new TextDecoder();
    expect(EXAMPLE_NAME).toBe("reference-slice");
    expect(exampleFiles).toEqual(Object.fromEntries([...disk].map(([p, b]) => [p, decoder.decode(b)])));
    expect(Object.keys(exampleFiles)).toContain(".gitattributes");
  });

  it("opens in a memory host and lints clean through the real core", async () => {
    const core = realCore();
    try {
      const host = createMemoryHost(exampleFiles, { name: EXAMPLE_NAME, scope: (f) => core.scope(f) });
      const lint = await core.lint(await host.readAll());
      expect(lint.diagnostics).toEqual([]);
      expect(lint.passed).toBe(true);
    } finally {
      core.close();
    }
  });
});
