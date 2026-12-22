// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's evidence helpers: blobPath against what internal/evidence's
// BlobPath gives (test/fixtures/blob-paths.json, written by its Go test),
// and which passes a ruling's evidence strip steps through.

import { readFileSync } from "node:fs";

import type { Frame, Model, Pass, Ruling } from "@c65llc/gantry-core";
import { describe, expect, it } from "vitest";

import { blobPath, citesFrame, evidencePasses, formatBytes, framesIn, pullHint } from "../../src/model/evidence.ts";

interface Case {
  content: string;
  sha256: string;
  mime: string;
  kind?: string;
  path: string;
}

const cases = JSON.parse(readFileSync(new URL("../fixtures/blob-paths.json", import.meta.url), "utf8")) as Case[];

const isHash = (sha: string) => /^[0-9a-f]{64}$/.test(sha);
const valid = cases.filter((c) => isHash(c.sha256));
const invalid = cases.filter((c) => !isHash(c.sha256));

describe("blobPath", () => {
  it.each(valid)("is BlobPath's answer for $content, $mime, sha $sha256", (c) => {
    expect(blobPath(c.content, { sha256: c.sha256, mime: c.mime, kind: c.kind })).toBe(c.path);
  });

  it.each(invalid)("refuses sha $sha256, which is not a hash", (c) => {
    expect(() => blobPath(c.content, { sha256: c.sha256, mime: c.mime, kind: c.kind })).toThrow(/is not a SHA-256 hash/);
  });

  it("has cases of both kinds, one of which BlobPath would take outside the blob store", () => {
    expect(valid.length).toBeGreaterThan(5);
    expect(invalid.some((c) => !c.path.includes("evidence/blobs/"))).toBe(true);
  });

  it("covers every extension BlobPath names", () => {
    expect(new Set(valid.map((c) => c.path.split(".").pop()))).toEqual(new Set(["png", "jpg", "gif", "webp", "mp4", "json", "webm", "bin"]));
  });
});

const pass = (id: string, date: string, rulings: string[] = []): Pass =>
  ({ id, date, rulings, title: id, defects: [] }) as unknown as Pass;
const frame = (id: string, p: string): Frame => ({ id, pass: p }) as unknown as Frame;
const ruling = (id: string, evidence: string[][] = []): Ruling =>
  ({ id, amendments: evidence.map((e) => ({ evidence: e })) }) as unknown as Ruling;

function model(passes: Pass[], frames: Frame[]): Model {
  return { passes, frames } as unknown as Model;
}

describe("evidencePasses", () => {
  it("is the passes listing the ruling, or holding a frame its amendments cite, oldest first by date then ID", () => {
    const m = model(
      [
        pass("040", "2026-10-01", ["tabs"]),
        pass("037", "2026-09-15", ["tabs"]),
        pass("039b", "2026-09-20"),
        pass("039a", "2026-09-20"),
        pass("041", "2026-10-02", ["other"]),
      ],
      [frame("f1", "039b"), frame("f2", "039a"), frame("f3", "041")],
    );
    expect(evidencePasses(m, ruling("tabs", [["f1"], ["f2", "gone"]])).map((p) => p.id)).toEqual([
      "037",
      "039a",
      "039b",
      "040",
    ]);
  });

  it("is empty when nothing cites the ruling", () => {
    expect(evidencePasses(model([pass("1", "2026-01-01", ["x"])], []), ruling("tabs"))).toEqual([]);
  });
});

describe("framesIn", () => {
  it("is the frames of one pass", () => {
    const m = model([], [frame("a", "1"), frame("b", "2"), frame("c", "1")]);
    expect(framesIn(m, "1").map((f) => f.id)).toEqual(["a", "c"]);
  });
});

describe("pullHint and formatBytes", () => {
  it("names the pass to pull, or none", () => {
    expect(pullHint(frame("a", "037"))).toBe("gantry evidence pull --pass 037");
    expect(pullHint(frame("a", ""))).toBe("gantry evidence pull");
  });

  it("gives sizes in bytes, KB and MB", () => {
    expect(formatBytes(99)).toBe("99 bytes");
    expect(formatBytes(1)).toBe("1 byte");
    expect(formatBytes(3000)).toBe("2.9 KB");
    expect(formatBytes(5 * 1024 * 1024)).toBe("5.0 MB");
  });
});

describe("citesFrame", () => {
  const shot = (id: string) => ({ id, pass: "001", platform: "ios", appearance: "light" }) as Frame;
  const ruling = { amendments: [{ evidence: ["cited"] }], refs: ["@screen:cart.main"], body: "Opens @screen:pay.review#total." } as unknown as Ruling;

  it("finds what an amendment cites and the screens the ruling names, and nothing else", () => {
    const cites = citesFrame(ruling);
    const ids = ["cited", "001-ios-light-cart-main", "001-ios-light-pay-review-error", "001-ios-light-cart-mainframe", "001-ios-light-home"];
    expect(ids.filter((id) => cites(shot(id)))).toEqual(ids.slice(0, 3));
  });
});
