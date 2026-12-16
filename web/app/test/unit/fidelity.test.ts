// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { FidelityResult, FidelitySide, Files, GantryCore } from "@c65llc/gantry-core";
import { afterAll, describe, expect, it, vi } from "vitest";

import { compScore, scoreDetail, scoreOnce, scorePass, scoreText, toBase64 } from "../../src/model/fidelity.ts";
import { examples, readTree, realCore, scopedByHand } from "./real-core.ts";

// A 1×1 PNG: a comp and a capture of the same screen score 0.
const PIXEL = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNQcGj4DwADRAHgMqq/hAAAAABJRU5ErkJggg==";
const pixel = () => Uint8Array.from(atob(PIXEL), (c) => c.charCodeAt(0));

const side = (over: Partial<FidelitySide> = {}): FidelitySide => ({
  frame: "001-ios-home-phone",
  screen: "home",
  comp: "comps/home.png",
  perceptual: 0.0312,
  structural: 0.0421,
  limit: 0.15,
  verdict: "within",
  ...over,
});

const result = (over: Partial<FidelityResult> = {}): FidelityResult => ({ pass: "001", sides: [], unpaired: [], ...over });

/** A fake core: the first call names needs, the second returns done. */
function fakeCore(needs: string[], done: FidelityResult) {
  const fidelity = vi.fn(async (_files: Files, images: Record<string, string> | null) => (images === null ? result({ needs }) : done));
  return { fidelity } as unknown as Pick<GantryCore, "fidelity"> & { fidelity: typeof fidelity };
}

describe("toBase64", () => {
  it("encodes bytes, also past one chunk", () => {
    expect(toBase64(pixel())).toBe(PIXEL);
    const big = new Uint8Array(0x8000 * 2 + 5).map((_, i) => i % 251);
    expect(Uint8Array.from(atob(toBase64(big)), (c) => c.charCodeAt(0))).toEqual(big);
  });
});

describe("scorePass", () => {
  it("reads what core needs and passes back what the host has", async () => {
    const done = result({ sides: [side()] });
    const core = fakeCore(["comps/home.png", "comps/gone.png"], done);
    const readBlob = vi.fn(async (path: string) => (path === "comps/home.png" ? new Blob([pixel()]) : null));
    const files = { "gantry.yaml": "version: 1\n" };
    await expect(scorePass({ core, host: { readBlob } }, files, "001")).resolves.toBe(done);
    expect(core.fidelity.mock.calls).toEqual([
      [files, null, { pass: "001" }],
      [files, { "comps/home.png": PIXEL }, { pass: "001" }],
    ]);
  });

  it("rejects when a read fails", async () => {
    const core = fakeCore(["comps/home.png"], result());
    const readBlob = vi.fn(async () => {
      throw new Error("access refused");
    });
    await expect(scorePass({ core, host: { readBlob } }, {}, "001")).rejects.toThrow("access refused");
  });
});

describe("scoreOnce", () => {
  it("runs once per files and pass, and forgets a failed run", async () => {
    const core = fakeCore([], result());
    const host = { readBlob: vi.fn(async () => null) };
    const files: Files = {};
    const a = scoreOnce({ core, host }, files, "001");
    expect(scoreOnce({ core, host }, files, "001")).toBe(a);
    await a;
    expect(core.fidelity).toHaveBeenCalledTimes(2);
    void scoreOnce({ core, host }, files, "002");
    void scoreOnce({ core, host }, {}, "001");
    await vi.waitFor(() => expect(core.fidelity).toHaveBeenCalledTimes(6));

    const failing = { fidelity: vi.fn(async () => Promise.reject(new Error("no"))) } as unknown as Pick<GantryCore, "fidelity">;
    const other: Files = {};
    await expect(scoreOnce({ core: failing, host }, other, "001")).rejects.toThrow("no");
    await expect(scoreOnce({ core: failing, host }, other, "001")).rejects.toThrow("no");
    expect(failing.fidelity).toHaveBeenCalledTimes(2);
  });
});

describe("compScore and its words", () => {
  it("finds the frame's side, its reason, or nothing", () => {
    const r = result({ sides: [side()], unpaired: [{ frame: "001-ios-map-phone", screen: "map", reason: "map has no comp for phone" }] });
    expect(compScore(r, "001-ios-home-phone")).toEqual({ side: side() });
    expect(compScore(r, "001-ios-map-phone")).toEqual({ unpaired: r.unpaired[0] });
    expect(compScore(r, "loose")).toBeNull();
  });

  it("says the larger score, the verdict and the threshold", () => {
    expect(scoreText(side())).toBe("Comp drift 0.042, within the threshold 0.15");
    expect(scoreText(side({ verdict: "over", perceptual: 0.4 }))).toBe("Comp drift 0.400, over the threshold 0.15");
    expect(scoreText(side({ verdict: "accepted" }))).toBe("Comp drift 0.042, over the threshold, accepted by an amendment 0.15");
    expect(scoreDetail(side())).toBe("Perceptual 0.031, structural 0.042, against comps/home.png");
  });
});

describe("scorePass on the real core", () => {
  const core = realCore();
  afterAll(() => core.close());

  it("scores a capture against its comp from blobs the app holds only the heads of", async () => {
    const all = readTree(`${examples}/reference-slice`);
    const enc = new TextEncoder();
    all.set("starboard.yaml", enc.encode("version: 1\n"));
    all.set("docs/flows/screens.yaml", enc.encode("screens:\n  home:\n    comp: comps/home.png\n"));
    all.set("comps/home.png", pixel());
    let files = await scopedByHand(core, all);
    const cap = await core.capture(
      files,
      [{ name: "shot.png", data: PIXEL }],
      { platform: "ios", appearance: "light", pass: "037", device: "phone", app: "edit", label: "037-ios-home-phone", note: "" },
      { commit: "", dirty: false },
    );
    for (const [path, text] of Object.entries(cap.files)) all.set(path, enc.encode(text));
    for (const [path, data] of Object.entries(cap.blobs)) all.set(path, Uint8Array.from(atob(data), (c) => c.charCodeAt(0)));
    files = await scopedByHand(core, all);
    const host = { readBlob: async (path: string) => (all.has(path) ? new Blob([new Uint8Array(all.get(path) as Uint8Array)]) : null) };
    const scored = await scorePass({ core, host }, files, "037");
    expect(compScore(scored, "037-ios-home-phone")).toEqual({
      side: { frame: "037-ios-home-phone", screen: "home", comp: "comps/home.png", perceptual: 0, structural: 0, limit: 0.15, verdict: "within" },
    });
    expect(scored.report?.findings).toEqual([]);
  }, 60_000);
});
