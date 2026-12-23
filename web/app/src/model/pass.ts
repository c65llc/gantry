// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The pass view's model: a pass's frames grouped by platform, then
// appearance, then app; the rulings a frame can disagree with, the pass's
// own first; the defect a frame's disagreement pre-fills; the new-pass op
// the form builds (in `gantry new pass`'s grammar, dated from the
// browser's clock); and the command that adds evidence, which the app
// leaves to the CLI (it needs hashing, LFS and a commit stamp).

import type { Frame, EditOp, Model, Pass, Ruling } from "@c65llc/gantry-core";

import type { NewDefectDraft } from "./defects.ts";
import { emptyNewDefect } from "./defects.ts";

/** One app's frames within an appearance; app is "" for frames of no app. */
export interface AppGroup {
  app: string;
  frames: Frame[];
}

export interface AppearanceGroup {
  appearance: string;
  apps: AppGroup[];
}

export interface PlatformGroup {
  platform: string;
  source?: "figma";
  appearances: AppearanceGroup[];
}

/** inOrder is the values of keys: those in known, in its order, then the rest by name; "" always last. */
function inOrder(keys: readonly string[], known: readonly string[]): string[] {
  const uniq = [...new Set(keys)];
  const first = known.filter((k) => uniq.includes(k) && k !== "");
  const rest = uniq.filter((k) => !first.includes(k) && k !== "").sort();
  return [...first, ...rest, ...(uniq.includes("") ? [""] : [])];
}

/**
 * groupFrames groups frames by platform (the project's order, then any
 * other by name), then appearance (the project's, then the rest), then
 * app (by name, frames of no app last). Frames keep manifest order within
 * a group. Only groups that hold a frame are returned.
 */
export function groupFrames(
  frames: readonly Frame[],
  config: { platforms: readonly string[]; appearances: readonly string[] },
): PlatformGroup[] {
  const appearances = (items: readonly Frame[]) => inOrder(items.map((f) => f.appearance), config.appearances).map((appearance) => {
    const same = items.filter((f) => f.appearance === appearance);
    return {
      appearance,
      apps: inOrder(same.map((f) => f.app), []).map((app) => ({ app, frames: same.filter((f) => f.app === app) })),
    };
  });
  const captures = frames.filter((f) => f.source !== "figma");
  const designs = frames.filter((f) => f.source === "figma");
  const groups: PlatformGroup[] = inOrder(captures.map((f) => f.platform), config.platforms).map((platform) => ({
    platform,
    appearances: appearances(captures.filter((f) => f.platform === platform)),
  }));
  if (designs.length > 0) groups.push({ platform: "", source: "figma", appearances: appearances(designs) });
  return groups;
}

/** One entry of the ruling picker. */
export interface RulingPick {
  ruling: Ruling;
  /** Whether the pass itself lists the ruling. */
  ofPass: boolean;
}

const byId = (a: Ruling, b: Ruling) => a.id.localeCompare(b.id);

/**
 * rulingPicks is the rulings a frame may disagree with: the pass's own
 * first (any status), then the other active rulings (not superseded or
 * retired), each group alphabetical by ID.
 */
export function rulingPicks(model: Model, pass: Pass): RulingPick[] {
  const own = model.rulings.filter((r) => pass.rulings.includes(r.id)).sort(byId);
  const rest = model.rulings
    .filter((r) => !pass.rulings.includes(r.id) && r.status !== "superseded" && r.status !== "retired")
    .sort(byId);
  return [...own.map((ruling) => ({ ruling, ofPass: true })), ...rest.map((ruling) => ({ ruling, ofPass: false }))];
}

/** defectTitle is the title stub "<ruling noun> on <platform> (<appearance>)". */
export function defectTitle(ruling: Pick<Ruling, "noun" | "id">, frame: Pick<Frame, "platform" | "appearance" | "source">): string {
  const noun = ruling.noun || ruling.id;
  const location = frame.source === "figma" ? "in Figma design" : `on ${frame.platform}`;
  return frame.appearance ? `${noun} ${location} (${frame.appearance})` : `${noun} ${location}`;
}

/** disagreement is the new-defect draft for a frame that disagrees with ruling. */
export function disagreement(frame: Frame, ruling: Ruling): NewDefectDraft {
  return {
    ...emptyNewDefect(),
    title: defectTitle(ruling, frame),
    rulings: [ruling.id],
    platforms: frame.source === "figma" || !frame.platform ? [] : [frame.platform],
    apps: frame.app ? [frame.app] : [],
    frames: [frame.id],
  };
}

/** newPassOp is the new-pass op for a slug and title, dated date (YYYY-MM-DD). */
export function newPassOp(slug: string, title: string, date: string): EditOp {
  return { op: "new-pass", slug: slug.trim(), title: title.trim(), date };
}

/** What the form that fills in a pass holds. */
export interface PassDraft {
  title: string;
  date: string;
  status: string;
  body: string;
  apps: string[];
  platforms: string[];
  appearances: string[];
  rulings: string[];
  defects: string[];
}

/** draftOfPass is what the form holds for a pass as it is. */
export function draftOfPass(p: Pass): PassDraft {
  return {
    title: p.title, date: p.date, status: p.status, body: p.body.trim(), apps: [...p.apps], platforms: [...p.platforms],
    appearances: [...p.appearances], rulings: [...p.rulings], defects: [...p.defects],
  };
}

/** changesPass reports whether draft differs from the pass; the order a list was picked in is no change. */
export function changesPass(p: Pass, draft: PassDraft): boolean {
  const flat = (d: PassDraft) => JSON.stringify(Object.values(d).map((v: string | string[]) => (Array.isArray(v) ? [...v].sort() : v.trim())));
  return flat(draftOfPass(p)) !== flat(draft);
}

/** editPassOp is the edit-pass op for a form's draft; an account left as it was is not sent, so its file keeps it as written. */
export function editPassOp(p: Pass, draft: PassDraft): EditOp {
  const { title, date, status, body, ...lists } = draft;
  const op: EditOp = { op: "edit-pass", pass: p.id, title: title.trim(), date, status: status === "landed" ? "landed" : "open", ...lists };
  if (body.trim() !== p.body.trim()) op.body = body.trim();
  return op;
}

/** newRulingOp is the new-ruling op for an ID and a noun, as `gantry new ruling --noun N <id>` takes them. */
export function newRulingOp(id: string, noun: string): EditOp {
  const op: EditOp = { op: "new-ruling", id: id.trim() };
  if (noun.trim() !== "") op.noun = noun.trim();
  return op;
}

/** The file evidenceAddCommand names, for the reader to put their own in place of. */
export const EXAMPLE_CAPTURE = "screenshot.png";

/**
 * evidenceAddCommand is a whole command that adds a frame to a pass, for the
 * first platform and appearance the pass looks at, else the project's.
 */
export function evidenceAddCommand(
  pass: Pick<Pass, "id" | "platforms" | "appearances">,
  config: { platforms: readonly string[]; appearances: readonly string[] },
): string {
  const platform = pass.platforms[0] ?? config.platforms[0] ?? "web";
  const appearance = pass.appearances[0] ?? config.appearances[0] ?? "light";
  return `gantry evidence add --pass ${pass.id} --platform ${platform} --appearance ${appearance} ${EXAMPLE_CAPTURE}`;
}

/**
 * passRulings is the rulings a pass is about: those it lists, then those
 * amended in it, which it need not list.
 */
export function passRulings(model: Model, pass: Pass): string[] {
  const amended = model.rulings.filter((r) => r.amendments.some((a) => a.pass === pass.id)).map((r) => r.id);
  return [...new Set([...pass.rulings, ...amended])];
}

/** passScope is the platforms, appearances and apps a pass covers: those it lists, then those its frames show. */
export function passScope(model: Model, pass: Pass): { platforms: string[]; appearances: string[]; apps: string[] } {
  const frames = model.frames.filter((f) => f.pass === pass.id);
  const both = (listed: readonly string[], shown: readonly string[]) => [...new Set([...listed, ...shown.filter((v) => v !== "")])];
  return {
    platforms: both(pass.platforms, frames.map((f) => f.platform)),
    appearances: both(pass.appearances, frames.map((f) => f.appearance)),
    apps: both(pass.apps, frames.map((f) => f.app)),
  };
}
