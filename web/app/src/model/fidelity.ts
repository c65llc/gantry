// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Scoring a pass's captures against their Starboard comps, as `gantry
// fidelity` does, for the Compare view. The project's text is in the
// app's files but its images are not, so core.fidelity is asked twice:
// first for the files it needs (comps and capture blobs), which the host
// reads, then with them. Nothing is written: no side-by-sides, frames or
// defects. A run is kept for each set of files, pass and the stamps of the
// images it read, so both sides of a comparison share it, and a comp or
// capture replaced on disk (which leaves the text files as they were)
// scores afresh the next time Compare asks.

import type { FidelityResult, FidelitySide, FidelityUnpaired, Files, GantryCore } from "@c65llc/gantry-core";

import type { Host } from "../host/host.ts";

/** What scoring needs: core's fidelity call and the host's blob reads. */
export interface Scorer {
  core: Pick<GantryCore, "fidelity">;
  host: Pick<Host, "readBlob" | "stat">;
}

/** A frame's score against its comp: scored, not scored (and why), or not a capture of a comp. */
export type CompScore = { side: FidelitySide } | { unpaired: FidelityUnpaired } | null;

/** base64 of bytes, in chunks small enough for String.fromCharCode's argument list. */
export function toBase64(bytes: Uint8Array): string {
  let text = "";
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

/**
 * scorePass scores pass's captures: the needed files the host has are
 * read and passed back; one it does not have (readBlob null) is left out,
 * which core takes as absent, as the CLI would. A read that fails rejects.
 */
export async function scorePass(scorer: Scorer, files: Files, pass: string): Promise<FidelityResult> {
  return scoreNeeds(scorer, files, pass, (await scorer.core.fidelity(files, null, { pass })).needs ?? []);
}

async function scoreNeeds({ core, host }: Scorer, files: Files, pass: string, needs: readonly string[]): Promise<FidelityResult> {
  const images: Record<string, string> = {};
  for (const path of needs) {
    const blob = await host.readBlob(path);
    if (blob) images[path] = toBase64(new Uint8Array(await blob.arrayBuffer()));
  }
  return core.fidelity(files, images, { pass });
}

const runs = new WeakMap<Files, Map<string, Promise<FidelityResult>>>();

/**
 * scoreOnce is scorePass, run once for each files, pass and the stamps
 * (modified time and size) of the images it needs, so an image changed on
 * disk is read again. A run that fails is forgotten so it can be retried.
 */
export async function scoreOnce(scorer: Scorer, files: Files, pass: string): Promise<FidelityResult> {
  const needs = (await scorer.core.fidelity(files, null, { pass })).needs ?? [];
  const stamps = await Promise.all(needs.map(async (p) => {
    const s = await scorer.host.stat(p);
    return s ? `${p}\u0000${s.mtime}\u0000${s.size}` : `${p}\u0000-`;
  }));
  const key = [pass, ...stamps].join("\u0001");
  let known = runs.get(files);
  if (!known) runs.set(files, (known = new Map()));
  const byKey = known;
  const cached = byKey.get(key);
  if (cached) return cached;
  const run = scoreNeeds(scorer, files, pass, needs);
  byKey.set(key, run);
  run.catch(() => byKey.delete(key));
  return run;
}

/** compScore is what result says of frame: its side, why it was not scored, or null when it is no capture of a comp. */
export function compScore(result: FidelityResult, frame: string): CompScore {
  const side = result.sides.find((s) => s.frame === frame);
  if (side) return { side };
  const unpaired = result.unpaired.find((u) => u.frame === frame);
  return unpaired ? { unpaired } : null;
}

const VERDICT: Record<FidelitySide["verdict"], string> = {
  within: "within the threshold",
  accepted: "over the threshold, accepted by an amendment",
  over: "over the threshold",
};

/** scoreText is a side in a sentence: its drift (the larger score), its verdict and threshold. */
export function scoreText(side: FidelitySide): string {
  const drift = Math.max(side.perceptual, side.structural);
  return `Comp drift ${drift.toFixed(3)}, ${VERDICT[side.verdict]} ${side.limit.toFixed(2)}`;
}

/** scoreDetail is the side's two scores and the comp it was held to. */
export function scoreDetail(side: FidelitySide): string {
  return `Perceptual ${side.perceptual.toFixed(3)}, structural ${side.structural.toFixed(3)}, against ${side.comp}`;
}
