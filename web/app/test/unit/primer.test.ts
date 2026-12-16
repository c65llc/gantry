// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { describe, expect, it } from "vitest";

import { confinesToContent, outsideContent, renamePrimerLineOp } from "../../src/model/primer.ts";

describe("outsideContent", () => {
  it("lists the paths not under the content directory", () => {
    const paths = ["docs/design/primers/ios.md", "docs/design/generated/primers.md", "src/framing.go", "docs/designs/x.md"];
    expect(outsideContent(paths, "docs/design")).toEqual(["src/framing.go", "docs/designs/x.md"]);
    expect(outsideContent(paths, "docs/design/")).toEqual(["src/framing.go", "docs/designs/x.md"]);
  });

  it("finds nothing outside a content directory that is the project", () => {
    expect(outsideContent(["src/framing.go"], ".")).toEqual([]);
    expect(outsideContent(["src/framing.go"], "")).toEqual([]);
  });
});

describe("confinesToContent", () => {
  it("is true for the desktop app and the editor panel only", () => {
    expect(confinesToContent({ kind: "tauri" })).toBe(true);
    expect(confinesToContent({ kind: "vscode" })).toBe(true);
    expect(confinesToContent({ kind: "fsaccess" })).toBe(false);
    expect(confinesToContent({ kind: "readonly" })).toBe(false);
    expect(confinesToContent(null)).toBe(false);
  });
});

describe("renamePrimerLineOp", () => {
  it("reads a primer line's address, and refuses anything else", () => {
    expect(renamePrimerLineOp("primer:ios:old", " new ")).toEqual({ op: "rename-primer-line", platform: "ios", id: "old", newId: "new" });
    expect(renamePrimerLineOp("ruling:x", "new")).toBeNull();
  });
});
