// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Evidence frames as the views need them: where a frame's blob is (as
// internal/evidence.BlobPath puts it; test/unit/evidence.test.ts checks
// the two agree on a fixture the Go test writes), which passes a ruling's
// evidence strip steps through, and the words for a frame's size and for
// pulling it.

import type { Frame, Model, Pass, Ruling } from "@c65llc/gantry-core";

import { screenOf } from "./compare.ts";

/** extForMIME is a blob's extension for its MIME type, as internal/evidence.ExtForMIME. */
export function extForMIME(mime: string): string {
  switch (mime) {
    case "image/png":
      return "png";
    case "image/jpeg":
      return "jpg";
    case "image/gif":
      return "gif";
    case "image/webp":
      return "webp";
    case "video/mp4":
      return "mp4";
    case "application/json":
      return "json";
    default:
      return "bin";
  }
}

/** join is Go's path.Join for the relative slash paths blobPath builds: empty and "." parts drop out. */
function join(...parts: string[]): string {
  const out = parts
    .join("/")
    .split("/")
    .filter((p) => p !== "" && p !== ".");
  return out.length === 0 ? "." : out.join("/");
}

/** A frame's sha256 as the manifest must hold it: 64 lowercase hex digits. */
const SHA256 = /^[0-9a-f]{64}$/;

/**
 * blobPath is the project-relative path of a frame's blob under the
 * content directory content. A sha256 that is not 64 lowercase hex digits
 * throws: the path is built from it, and anything else (a "..", a "/")
 * could lead outside the blob store.
 */
export function blobPath(content: string, f: Pick<Frame, "sha256" | "mime"> & { kind?: string | undefined }): string {
  if (!SHA256.test(f.sha256)) throw new Error(`${JSON.stringify(f.sha256)} is not a SHA-256 hash`);
  // A clip stores WebM as .webm; a WebM frame keeps the .bin it always had.
  const ext = f.kind === "clip" && f.mime === "video/webm" ? "webm" : extForMIME(f.mime);
  return join(content, "evidence/blobs", f.sha256.slice(0, 2), `${f.sha256}.${ext}`);
}

/** byDate orders passes by date, then ID. */
function byDate(a: Pass, b: Pass): number {
  return a.date < b.date ? -1 : a.date > b.date ? 1 : a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
}

/**
 * evidencePasses is the passes a ruling's evidence comes from, oldest
 * first by date then ID: those whose rulings list it, and those holding a
 * frame one of its amendments cites as evidence. The last is the latest.
 */
export function evidencePasses(model: Model, ruling: Ruling): Pass[] {
  const cited = new Set(ruling.amendments.flatMap((a) => a.evidence));
  const framePasses = new Set(model.frames.filter((f) => cited.has(f.id)).map((f) => f.pass));
  return model.passes.filter((p) => p.rulings.includes(ruling.id) || framePasses.has(p.id)).sort(byDate);
}

/** dashed is a name as a frame's label writes it: "cart.main" as "cart-main". */
const dashed = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-");

/**
 * citesFrame says which frames show what ruling is about: those its
 * amendments cite as evidence, and those labelled with a screen it names,
 * as labels write it ("cart.main" is in "ios-light-cart-main"). A motion
 * trace also shows it when its label names a transition the ruling is on.
 */
export function citesFrame(ruling: Pick<Ruling, "amendments" | "refs" | "design" | "body"> & { motion?: string[] }): (f: Frame) => boolean {
  const evidence = new Set(ruling.amendments.flatMap((a) => a.evidence));
  const text = [...(ruling.refs ?? []), ...(ruling.design ?? []), ruling.body].join(" ");
  const screens = [...new Set([...text.matchAll(/@screen:([\w.-]*\w)/g)].map((m) => dashed(m[1] ?? "")))];
  const motion = (ruling.motion ?? []).map(dashed);
  const names = (f: Frame, wanted: readonly string[]) => wanted.some((name) => `-${dashed(screenOf(f))}-`.includes(`-${name}-`));
  return (f) => evidence.has(f.id) || names(f, screens) || (f.kind === "trace" && names(f, motion));
}

/** framesIn is the frames of pass, in manifest order. */
export function framesIn(model: Model, pass: string): Frame[] {
  return model.frames.filter((f) => f.pass === pass);
}

/** pullHint is the command that fetches a frame's blob. */
export function pullHint(f: Pick<Frame, "pass">): string {
  return f.pass ? `gantry evidence pull --pass ${f.pass}` : "gantry evidence pull";
}

/** formatBytes is a size in words: bytes under 1 KB, else KB or MB to one decimal. */
export function formatBytes(n: number): string {
  if (n < 1024) return n === 1 ? "1 byte" : `${n} bytes`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
