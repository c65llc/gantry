// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Which two frames the Compare view shows, from its query:
//   a=<frame>&b=<frame>             two frames by ID
//   label=<stem>&passes=<p1>,<p2>   one label across two passes
// A frame's label stem is its ID with its pass prefix removed (the default
// ID is <pass>-<platform>-<appearance>-<name>). Across passes a frame is
// matched on platform, appearance, app and stem. Two frames matching in
// one pass is ruled: the one with the lexically smallest ID is shown, and
// a note says there were more. Nothing here throws: a query that names
// nothing real resolves to an error naming the parameter, as plain text.

import type { Frame, Model } from "@c65llc/gantry-core";

import type { Query } from "../router.ts";

/** stemOf is a frame's ID without its pass prefix ("037-ios-light-home" in pass 037 is "ios-light-home"). */
export function stemOf(f: Pick<Frame, "id" | "pass">): string {
  // Go's defaultLabel lower-cases the label and makes each run of anything
  // but a-z and 0-9 one dash, so the pass is cut the same way to be found.
  const prefix = `${f.pass.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "")}-`;
  return prefix !== "-" && f.id.startsWith(prefix) && f.id.length > prefix.length ? f.id.slice(prefix.length) : f.id;
}

type Labelled = Pick<Frame, "id" | "pass" | "platform" | "appearance">;

/** The size a capture's label may end with, after the platform it is of ("home-web-narrow", "home-phone"). */
const FORM_FACTOR = /^(.+?)-(?:(?:web|ios|android|desktop)-)?(narrow|wide|phone|tablet|mobile|compact|expanded)$/;

/**
 * nameOf is a frame's label without the platform and appearance the default
 * label starts with, or the appearance it ends with.
 */
function nameOf(f: Labelled): string {
  let rest = stemOf(f);
  for (const part of [f.platform, f.appearance]) {
    if (part !== "" && rest.startsWith(`${part}-`) && rest.length > part.length + 1) rest = rest.slice(part.length + 1);
  }
  const tail = `-${f.appearance}`;
  return f.appearance !== "" && rest.endsWith(tail) && rest.length > tail.length ? rest.slice(0, -tail.length) : rest;
}

/**
 * screenOf is what a frame shows ("ios-light-home" on ios in light is
 * "home", and so is "home-web-narrow"), so that one screen's captures
 * group together whatever their platform, appearance or size.
 */
export function screenOf(f: Labelled): string {
  const name = nameOf(f);
  return FORM_FACTOR.exec(name)?.[1] ?? name;
}

/** formOf is the size a frame's label names ("narrow", "phone"), or "". */
export function formOf(f: Labelled): string {
  return FORM_FACTOR.exec(nameOf(f))?.[2] ?? "";
}

/** One screen's frames, in the order the manifest lists them. */
export interface ScreenGroup {
  screen: string;
  frames: Frame[];
}

/** groupByScreen groups frames by the screen they show, first seen first; first, if given, is the group put at the top. */
export function groupByScreen(frames: readonly Frame[], first?: string): ScreenGroup[] {
  const groups = new Map<string, Frame[]>();
  for (const f of frames) {
    const screen = screenOf(f);
    const group = groups.get(screen);
    if (group) group.push(f);
    else groups.set(screen, [f]);
  }
  const out = [...groups].map(([screen, members]) => ({ screen, frames: members }));
  return first === undefined ? out : [...out.filter((g) => g.screen === first), ...out.filter((g) => g.screen !== first)];
}

/** matchFrames is the frames whose ID, platform, appearance, app, pass or note holds every word of search. */
export function matchFrames(frames: readonly Frame[], search: string): Frame[] {
  const words = search.toLowerCase().split(/\s+/).filter(Boolean);
  return frames.filter((f) => {
    const text = [f.id, f.platform, f.appearance, f.app, f.pass, f.note].join(" ").toLowerCase();
    return words.every((w) => text.includes(w));
  });
}

/**
 * pixelDiffBlocked is why a and b cannot be compared pixel by pixel, or null
 * when they can: a diff of two platforms, appearances or sizes marks
 * everything. sizes are the frames' pixel sizes in words, null when unknown.
 */
export function pixelDiffBlocked(
  a: Pick<Frame, "platform" | "appearance">,
  b: Pick<Frame, "platform" | "appearance">,
  sizes: { a: string | null; b: string | null },
): string | null {
  if (a.platform !== b.platform) return `Pixel diff needs one platform; these are ${a.platform} and ${b.platform}.`;
  if (a.appearance !== b.appearance) return `Pixel diff needs one appearance; these are ${a.appearance || "none"} and ${b.appearance || "none"}.`;
  if (sizes.a !== null && sizes.b !== null && sizes.a !== sizes.b) return `Pixel diff needs one size; these are ${sizes.a} and ${sizes.b}.`;
  return null;
}

/** sameSlot matches the same capture or design node across passes, including its appearance and label. */
function sameSlot(a: Frame, b: Frame): boolean {
  const sameContext = a.appearance === b.appearance && stemOf(a) === stemOf(b);
  if (a.source === "figma" || b.source === "figma") {
    return sameContext && a.source === "figma" && b.source === "figma" && a.figma !== undefined && b.figma !== undefined &&
      a.figma.file === b.figma.file && a.figma.node === b.figma.node;
  }
  return sameContext && a.platform === b.platform && a.app === b.app;
}

const byId = (a: Frame, b: Frame) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

/** A match among frames: the one shown, and how many others matched (shown with a note). */
export interface Match {
  frame: Frame;
  others: number;
}

function pickOf(matches: Frame[]): Match | null {
  const sorted = [...matches].sort(byId);
  const [frame] = sorted;
  return frame ? { frame, others: sorted.length - 1 } : null;
}

/** counterpart is the frame of pass matching f, or null when that pass has none. */
export function counterpart(model: Model, f: Frame, pass: string): Match | null {
  return pickOf(model.frames.filter((g) => g.pass === pass && g.id !== f.id && sameSlot(f, g)));
}

/** How a Compare view is set: two frames to show (either may be missing), notes, or an error. */
export interface Resolved {
  a: Frame | null;
  b: Frame | null;
  /** Said under the heading: what was matched and any ruling made. */
  notes: string[];
  /** Why nothing can be shown, naming the parameter at fault. */
  error: string | null;
}

/** shown is a query value cut to a length fit for a message; it stays text. */
function shown(v: string): string {
  return JSON.stringify(v.length > 80 ? `${v.slice(0, 80)}…` : v);
}

const fail = (error: string): Resolved => ({ a: null, b: null, notes: [], error });

function frameParam(model: Model, name: string, id: string): Frame | string {
  return model.frames.find((f) => f.id === id) ?? `The ${name} parameter names the frame ${shown(id)}, which this project does not have.`;
}

/** resolveCompare reads a Compare query against model. */
export function resolveCompare(model: Model, query: Query | undefined): Resolved {
  const q = query ?? {};
  if (q["label"] !== undefined || q["passes"] !== undefined) return resolveLabel(model, q["label"], q["passes"]);
  const out: Resolved = { a: null, b: null, notes: [], error: null };
  for (const name of ["a", "b"] as const) {
    const id = q[name];
    if (id === undefined) continue;
    const f = frameParam(model, name, id);
    if (typeof f === "string") return fail(f);
    out[name] = f;
  }
  return out;
}

function resolveLabel(model: Model, label: string | undefined, passes: string | undefined): Resolved {
  if (label === undefined) return fail("The label parameter is missing: passes needs a frame label to compare.");
  if (passes === undefined) return fail("The passes parameter is missing: label needs two pass IDs, as passes=first,second.");
  const ids = passes.split(",");
  const [p1, p2] = ids;
  if (ids.length !== 2 || p1 === undefined || p2 === undefined || p1 === "" || p2 === "") {
    return fail(`The passes parameter ${shown(passes)} is not two pass IDs separated by a comma.`);
  }
  for (const id of [p1, p2]) {
    if (!model.passes.some((p) => p.id === id)) return fail(`The passes parameter names the pass ${shown(id)}, which this project does not have.`);
  }
  const first = pickOf(model.frames.filter((f) => f.pass === p1 && stemOf(f) === label));
  if (!first) return fail(`No frame in pass ${shown(p1)} has the label ${shown(label)}.`);
  const second = counterpart(model, first.frame, p2);
  if (!second) {
    return {
      a: first.frame,
      b: null,
      notes: [],
      error: `Pass ${shown(p2)} has no frame matching ${shown(first.frame.id)} (${first.frame.platform}, ${first.frame.appearance || "no appearance"}, label ${shown(label)}).`,
    };
  }
  const notes: string[] = [];
  if (first.others > 0) notes.push(`${first.others + 1} frames in pass ${p1} have the label ${label}; showing ${first.frame.id}, the smallest ID.`);
  if (second.others > 0) notes.push(`${second.others + 1} frames in pass ${p2} match; showing ${second.frame.id}, the smallest ID.`);
  return { a: first.frame, b: second.frame, notes, error: null };
}

/** compareQuery is the query that compares a with the same capture in pass, or null when pass has none. */
export function compareWith(model: Model, f: Frame, pass: string): Query | null {
  const match = counterpart(model, f, pass);
  return match ? { a: match.frame.id, b: f.id } : null;
}
