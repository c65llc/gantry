// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The references a record's text makes to other records, found as Go's
// internal/refs finds them in prose: "@<kind>:<id>" with an optional
// "~<state>" (a Starboard screen state) and "#<fragment>", and a bare defect ID (the defect prefix, digits, and an
// optional letter b to z). It is for one-line text (a title, a summary, a
// frame's note), so it masks no code spans; Markdown bodies are Task 3's.
// test/unit/refs.test.ts keeps the patterns equal to internal/refs.

import type { Model } from "@c65llc/gantry-core";

import { hrefFor } from "./router.ts";

/** The record kinds a typed reference may name, as internal/refs lists them. */
const RECORD_KINDS = ["ruling", "defect", "pass", "evidence", "screen", "widget", "component", "token"] as const;
export const REF_KINDS = [...RECORD_KINDS, "figma"] as const;

export type RefKind = (typeof REF_KINDS)[number];

/** An ID or fragment: it starts and ends with a letter, digit or underscore. */
export const NAME = "[A-Za-z0-9_](?:[A-Za-z0-9._-]*[A-Za-z0-9_])?";

/** A Starboard state name: lowercase words joined by hyphens. */
export const STATE = "[a-z0-9]+(?:-[a-z0-9]+)*";

const TYPED = new RegExp(`@(${RECORD_KINDS.join("|")}):(${NAME})(?:~(${STATE}))?(?:#(${NAME}))?|@figma:([^\\s,;()\\[\\]<>"'@\\x60]*)`, "g");

/** One reference: its kind and ID, and where it sits in the text. */
export interface Ref {
  kind: RefKind;
  id: string;
  /** The screen state it names, as in @screen:cart.main~empty. */
  state?: string;
  fragment?: string;
  /** The reference as written. */
  text: string;
  from: number;
  to: number;
}

function escape(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function wordChar(c: string | undefined): boolean {
  return c !== undefined && /[A-Za-z0-9]/.test(c);
}

/** findRefs lists text's references in order; a bare defect ID counts only when defectPrefix is set. */
export function findRefs(text: string, defectPrefix: string): Ref[] {
  const out: Ref[] = [];
  for (const m of text.matchAll(TYPED)) {
    const at = m.index;
    if (m[5] !== undefined) {
      const id = m[5].replace(/[.?!]+$/, "");
      const citation = `@figma:${id}`;
      out.push({ kind: "figma", id, text: citation, from: at, to: at + citation.length });
      continue;
    }
    out.push({
      kind: m[1] as RefKind,
      id: m[2] as string,
      ...(m[3] ? { state: m[3] } : {}),
      ...(m[4] ? { fragment: m[4] } : {}),
      text: m[0],
      from: at,
      to: at + m[0].length,
    });
  }
  if (defectPrefix !== "") {
    const bare = new RegExp(`${escape(defectPrefix)}[0-9]+[b-z]?`, "g");
    for (const m of text.matchAll(bare)) {
      const from = m.index;
      const to = from + m[0].length;
      if (wordChar(text[from - 1]) || wordChar(text[to]) || out.some((r) => from >= r.from && from < r.to)) continue;
      out.push({ kind: "defect", id: m[0], text: m[0], from, to });
    }
  }
  return out.sort((a, b) => a.from - b.from);
}

/** A piece of text: plain, or one reference. */
export type Piece = { text: string } | { ref: Ref };

/** splitRefs cuts text around its references; everything else stays text. */
export function splitRefs(text: string, defectPrefix: string): Piece[] {
  const out: Piece[] = [];
  let at = 0;
  for (const ref of findRefs(text, defectPrefix)) {
    if (ref.from > at) out.push({ text: text.slice(at, ref.from) });
    out.push({ ref });
    at = ref.to;
  }
  if (at < text.length) out.push({ text: text.slice(at) });
  return out;
}

/**
 * refHref is where a reference to kind:id leads in the app, or null when
 * the project holds no such record or the app has no page for its kind.
 * A frame ("evidence" in prose, "frame" in citedBy) leads to Compare with it as a;
 * a defect leads to its card on the board.
 */
export function refHref(kind: string, id: string, model: Model | null): string | null {
  if (!model) return null;
  switch (kind) {
    case "ruling":
      return model.rulings.some((r) => r.id === id) ? hrefFor({ name: "ruling", id }) : null;
    case "pass":
      return model.passes.some((p) => p.id === id) ? hrefFor({ name: "pass", id }) : null;
    case "defect":
      return model.defects.some((d) => d.id === id) ? hrefFor({ name: "defects", query: { focus: id } }) : null;
    case "evidence":
    case "frame":
      return model.frames.some((f) => f.id === id) ? hrefFor({ name: "compare", query: { a: id } }) : null;
    default:
      return null;
  }
}

type SuiteReference =
  | { app: "starboard"; kind: "screen" | "region"; id: string }
  | { app: "airframe"; kind: "token" | "component"; id: string };

const SUITE_ID = new RegExp(`^(${NAME})(?:#(${NAME}))?$`);

/** Maps a typed sibling reference to its catalog identity. */
export function suiteReference(kind: string, idWithFragment: string, fragment?: string): SuiteReference | null {
  if (kind !== "screen" && kind !== "token" && kind !== "component") return null;
  const identity = fragment ? `${idWithFragment}#${fragment}` : idWithFragment;
  const match = SUITE_ID.exec(identity);
  const id = match?.[1];
  if (!match || !id) return null;
  if (kind === "screen") {
    return { app: "starboard", kind: match[2] ? "region" : "screen", id: identity };
  }
  return { app: "airframe", kind, id };
}
