// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What a motion trace measured, beside what its tokens ask for. A trace is
// the JSON the motion helper writes (internal/motion reads the same file);
// the token's values are read from the project's own Airframe token files,
// with aliases followed. `gantry motion` is the gate that judges a trace,
// curve and accepted drift included; this says only how a duration and a
// delay sit against the gate's tolerance.

import type { Files } from "@c65llc/gantry-core";

/** One measured animation. Times are milliseconds. */
export interface TracedAnimation {
  target: string;
  token: string;
  property: string;
  duration: number;
  delay: number;
}

export interface Trace {
  isReduced: boolean;
  animations: TracedAnimation[];
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const text = (v: unknown): string => (typeof v === "string" ? v : "");

/** parseTrace reads a trace's JSON, or null when it is not one this app knows. */
export function parseTrace(json: string): Trace | null {
  let doc: unknown;
  try {
    doc = JSON.parse(json);
  } catch {
    return null;
  }
  if (!isRecord(doc) || doc["version"] !== 1 || !Array.isArray(doc["animations"])) return null;
  const animations = doc["animations"].filter(isRecord).flatMap((a) =>
    typeof a["duration"] === "number" && typeof a["delay"] === "number"
      ? [{ target: text(a["target"]), token: text(a["token"]), property: text(a["property"]), duration: a["duration"], delay: a["delay"] }]
      : [],
  );
  return { isReduced: doc["reducedMotion"] === true, animations };
}

const AIRFRAME = "com.c65llc.airframe";
const REDUCED = "motion:reduced";

type Values = Map<string, unknown>;

/** collect adds every token under node to out, by its dotted name. */
function collect(node: Record<string, unknown>, path: string[], out: Values): void {
  if (Object.hasOwn(node, "$value")) out.set(path.join("."), node["$value"]);
  for (const [key, child] of Object.entries(node)) {
    if (!key.startsWith("$") && isRecord(child)) collect(child, [...path, key], out);
  }
}

/** The project's token values: the base ones, and those reduced motion replaces. */
export interface TokenValues {
  base: Values;
  reduced: Values;
}

/** tokenValues reads the values of every Airframe token file in files; a file that is not JSON is passed over. */
export function tokenValues(files: Files): TokenValues {
  const out: TokenValues = { base: new Map(), reduced: new Map() };
  for (const [path, body] of Object.entries(files)) {
    if (!path.endsWith(".tokens.json")) continue;
    let doc: unknown;
    try {
      doc = JSON.parse(body);
    } catch {
      continue;
    }
    if (!isRecord(doc)) continue;
    const extensions = isRecord(doc["$extensions"]) ? doc["$extensions"][AIRFRAME] : undefined;
    const mode = isRecord(extensions) ? extensions["mode"] : undefined;
    if (mode === undefined) collect(doc, [], out.base);
    else if (mode === REDUCED) collect(doc, [], out.reduced);
  }
  return out;
}

const MAX_ALIASES = 16;

function resolve(values: TokenValues, isReduced: boolean, value: unknown): unknown {
  let at = value;
  for (let i = 0; i < MAX_ALIASES; i++) {
    const alias = typeof at === "string" ? /^\{([^{}]+)\}$/.exec(at)?.[1] : undefined;
    if (alias === undefined) return at;
    at = lookup(values, isReduced, alias);
  }
  return undefined;
}

function lookup(values: TokenValues, isReduced: boolean, name: string): unknown {
  return isReduced && values.reduced.has(name) ? values.reduced.get(name) : values.base.get(name);
}

/** millis is a DTCG duration in milliseconds, or null for anything else. */
function millis(value: unknown): number | null {
  if (!isRecord(value) || typeof value["value"] !== "number") return null;
  if (value["unit"] === "ms") return value["value"];
  return value["unit"] === "s" ? value["value"] * 1000 : null;
}

/** What a transition token asks for, in milliseconds. */
export interface TokenTiming {
  duration: number;
  delay: number;
}

/**
 * published is the dotted path of the token Airframe publishes as name: it
 * joins a token's groups with "-", so sheet.enter in a file is sheet-enter
 * in a trace. A dotted name is taken as it is.
 */
function published(values: TokenValues, name: string): string {
  if (values.base.has(name) || values.reduced.has(name)) return name;
  for (const tokens of [values.base, values.reduced]) {
    for (const path of tokens.keys()) if (path.replaceAll(".", "-") === name) return path;
  }
  return name;
}

/** timingOf is what the transition token name asks for, or null when the project's files do not say. */
export function timingOf(values: TokenValues, name: string, isReduced: boolean): TokenTiming | null {
  const value = resolve(values, isReduced, lookup(values, isReduced, published(values, name)));
  if (!isRecord(value)) return null;
  const duration = millis(resolve(values, isReduced, value["duration"]));
  const delay = millis(resolve(values, isReduced, value["delay"]));
  return duration === null || delay === null ? null : { duration, delay };
}

/** How far a duration or a delay may be from its token, in milliseconds: a frame at 60 Hz, as `gantry motion` allows. */
export const TIME_TOLERANCE_MS = 16;

/** isWithin says whether a measured timing holds to what was asked, within the tolerance. */
export function isWithin(measured: TokenTiming, asked: TokenTiming): boolean {
  return Math.abs(measured.duration - asked.duration) <= TIME_TOLERANCE_MS && Math.abs(measured.delay - asked.delay) <= TIME_TOLERANCE_MS;
}

/** One animation of two traces: null where a trace does not have it. */
export interface ComparedAnimation {
  target: string;
  property: string;
  token: string;
  a: TokenTiming | null;
  b: TokenTiming | null;
}

/**
 * compareTraces pairs the animations of two traces by element, property and
 * token. An element can run the same one more than once, so the first in
 * one trace is paired with the first in the other, and so on.
 */
export function compareTraces(a: Trace, b: Trace): ComparedAnimation[] {
  const rows = new Map<string, ComparedAnimation>();
  for (const side of ["a", "b"] as const) {
    const seen = new Map<string, number>();
    for (const animation of (side === "a" ? a : b).animations) {
      const { target, property, token, duration, delay } = animation;
      const name = JSON.stringify([target, property, token]);
      const nth = seen.get(name) ?? 0;
      seen.set(name, nth + 1);
      const key = `${name}${nth}`;
      const row = rows.get(key) ?? { target, property, token, a: null, b: null };
      rows.set(key, { ...row, [side]: { duration, delay } });
    }
  }
  return [...rows.values()];
}

/** One line of a trace's summary: a token's animations that took the same time, and what the token asks for. */
export interface TraceLine {
  token: string;
  measured: TokenTiming;
  asked: TokenTiming | null;
}

/** summarize is a trace in as few lines as say it: one for each token and timing, those that drift first. */
export function summarize(trace: Trace, values: TokenValues): TraceLine[] {
  const lines = new Map<string, TraceLine>();
  for (const { token, duration, delay } of trace.animations) {
    const key = JSON.stringify([token, duration, delay]);
    if (!lines.has(key)) lines.set(key, { token, measured: { duration, delay }, asked: token === "" ? null : timingOf(values, token, trace.isReduced) });
  }
  const drifts = (line: TraceLine) => line.asked !== null && !isWithin(line.measured, line.asked);
  const all = [...lines.values()];
  return [...all.filter(drifts), ...all.filter((line) => !drifts(line))];
}
