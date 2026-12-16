// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Scoring a pass's captures against their Starboard comps, as `gantry
// fidelity` does, for the Compare view. The project's text is in the
// app's files but its images are not, so core.fidelity is asked twice:
// first for the files it needs (comps and capture blobs), which the host
// reads, then with them. Nothing is written: no side-by-sides, frames or
// defects. One run per pass is kept for each set of files, so both sides
// of a comparison and a re-render share it; new files score afresh.

import type { FidelityResult, FidelitySide, FidelityUnpaired, Files, GantryCore } from "@c65llc/gantry-core";

import type { Host } from "../host/host.ts";

/** What scoring needs: core's fidelity call and the host's blob reads. */
export interface Scorer {
  core: Pick<GantryCore, "fidelity">;
  host: Pick<Host, "readBlob">;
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
export async function scorePass({ core, host }: Scorer, files: Files, pass: string): Promise<FidelityResult> {
  const first = await core.fidelity(files, null, { pass });
  const images: Record<string, string> = {};
  for (const path of first.needs ?? []) {
    const blob = await host.readBlob(path);
    if (blob) images[path] = toBase64(new Uint8Array(await blob.arrayBuffer()));
  }
  return core.fidelity(files, images, { pass });
}

const runs = new WeakMap<Files, Map<string, Promise<FidelityResult>>>();

/** scoreOnce is scorePass, run once for each files and pass; a run that fails is forgotten so it can be retried. */
export function scoreOnce(scorer: Scorer, files: Files, pass: string): Promise<FidelityResult> {
  let byPass = runs.get(files);
  if (!byPass) runs.set(files, (byPass = new Map()));
  const known = byPass.get(pass);
  if (known) return known;
  const run = scorePass(scorer, files, pass);
  byPass.set(pass, run);
  run.catch(() => byPass.delete(pass));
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
