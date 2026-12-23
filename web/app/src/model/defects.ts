// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The defects board's model: its columns (one per status, in the defect
// schema's order), its filters and the URL query that holds them, the
// new-defect op the filing form builds (in `gantry new defect`'s grammar),
// owes in `gantry close --owes` grammar, and what a close still owes, as
// lint's defect-closed-owing reads a class's owes.

import type { ClassOwes, Defect, EditOp, Owe } from "@c65llc/gantry-core";

import type { Query } from "../router.ts";

/** A defect's statuses, in the order internal/schema/defect.schema.json lists them. */
export const STATUSES = ["open", "fixed", "closed", "wontfix"] as const;

/** The statuses a defect is done in: it is not offered for closing. */
export const DONE: ReadonlySet<string> = new Set(["closed", "wontfix"]);

/**
 * The findings that refuse a close: the close does not pay what the class
 * owes (defect-closed-owing), or an owe names nothing that exists
 * (owes-unresolved). The app's close dialog and the editor's command both
 * refuse on them.
 */
export const BLOCKING_RULES: ReadonlySet<string> = new Set(["defect-closed-owing", "owes-unresolved"]);

export interface Column {
  status: string;
  defects: Defect[];
}

/**
 * columns groups defects by status: one column per status in STATUSES,
 * each kept even when empty, then one for each other status a defect has
 * (a record schema lint rejects, still shown rather than hidden), by name.
 */
export function columns(defects: readonly Defect[]): Column[] {
  const known = new Set<string>(STATUSES);
  const others = [...new Set(defects.map((d) => d.status).filter((s) => !known.has(s)))].sort();
  return [...STATUSES, ...others].map((status) => ({ status, defects: defects.filter((d) => d.status === status) }));
}

/** The board's filters; "" is any. */
export interface DefectFilter {
  platform: string;
  class: string;
  severity: string;
}

/**
 * filterDefects is the defects the filters leave: those on the platform
 * (a defect that names no platform is on none), of the class and of the
 * severity.
 */
export function filterDefects(defects: readonly Defect[], f: DefectFilter): Defect[] {
  return defects.filter(
    (d) =>
      (f.platform === "" || d.platforms.includes(f.platform)) &&
      (f.class === "" || d.class === f.class) &&
      (f.severity === "" || d.severity === f.severity),
  );
}

/** filterOfQuery is the filters #/defects?… holds; other names are ignored. */
export function filterOfQuery(q: Query | undefined): DefectFilter {
  return { platform: q?.["platform"] ?? "", class: q?.["class"] ?? "", severity: q?.["severity"] ?? "" };
}

/** queryOfFilter is the query that holds f: only the filters set. */
export function queryOfFilter(f: DefectFilter): Record<string, string> {
  return Object.fromEntries(Object.entries(f).filter(([, v]) => v !== ""));
}

/** What the filing form holds. */
export interface NewDefectDraft {
  title: string;
  /** What is wrong, as Markdown. */
  body: string;
  class: string;
  severity: string;
  rulings: string[];
  platforms: string[];
  apps: string[];
  frames: string[];
}

export function emptyNewDefect(): NewDefectDraft {
  return { title: "", body: "", class: "", severity: "", rulings: [], platforms: [], apps: [], frames: [] };
}

/**
 * newDefectOp is the new-defect op for draft. The title is trimmed, and
 * what is empty is left out, as the CLI leaves out a flag not given.
 */
export function newDefectOp(draft: Omit<NewDefectDraft, "body"> & { body?: string }): EditOp {
  const op: EditOp = { op: "new-defect", title: draft.title.trim() };
  const body = draft.body?.trim() ?? "";
  if (body !== "") op.body = body;
  if (draft.class !== "") op.class = draft.class;
  if (draft.severity !== "") op.severity = draft.severity;
  for (const key of ["rulings", "platforms", "apps", "frames"] as const) {
    if (draft[key].length > 0) op[key] = [...draft[key]];
  }
  return op;
}

/** draftOfDefect is what the form holds for a defect that exists. */
export function draftOfDefect(d: Defect): NewDefectDraft {
  return {
    title: d.title,
    body: d.body.trim(),
    class: d.class,
    severity: d.severity,
    rulings: [...d.rulings],
    platforms: [...d.platforms],
    apps: [...d.apps],
    frames: [...d.frames],
  };
}

/**
 * editDefectOp is the edit-defect op that makes d what draft holds. The op
 * replaces every field it names, so each is sent; the account is sent only
 * when it changed, which leaves the file's own spacing alone.
 */
export function editDefectOp(d: Defect, draft: NewDefectDraft & { status?: "open" | "fixed" | "wontfix"; why?: string }): EditOp {
  const op: EditOp = { ...newDefectOp({ ...draft, body: "" }), op: "edit-defect", defect: d.id };
  if (draft.body.trim() !== d.body.trim()) op.body = draft.body.trim();
  if (draft.status !== undefined) op.status = draft.status;
  if (draft.why !== undefined) op.why = draft.why.trim();
  return op;
}

/** changesDefect reports whether draft says anything d does not. */
export function changesDefect(d: Defect, draft: NewDefectDraft): boolean {
  const was = draftOfDefect(d);
  return JSON.stringify({ ...draft, title: draft.title.trim(), body: draft.body.trim() }) !== JSON.stringify(was);
}

/** statusLabel is a status in words, as the board's columns and the Inspector name it. */
export function statusLabel(status: string): string {
  return status === "wontfix" ? "Won't fix" : status.charAt(0).toUpperCase() + status.slice(1);
}

/** summaryOf is the first paragraph of a defect's account, for its card, without its code marks; "" when none was written. */
export function summaryOf(d: Pick<Defect, "body">): string {
  return (d.body.trim().split(/\n\s*\n/)[0] ?? "").replace(/`/g, "").replace(/\s+/g, " ");
}

/** The kinds of owe, in `gantry close --owes` grammar. */
export const OWE_KINDS = ["assertion", "primer", "gate", "amendment"] as const;
export type OweKind = (typeof OWE_KINDS)[number];

/**
 * acceptedKinds is the kinds of proof that count towards closing a defect of
 * a class, those it needs first; every kind for a class that asks for none
 * in particular. A gate stands in for a UI test, as lint has it
 * (satisfiesKinds, internal/lint).
 */
export function acceptedKinds(classOwes: ClassOwes | undefined): OweKind[] {
  const c = classOwes ?? { anyOf: [], allOf: [], assertionKinds: [] };
  const named = [...c.allOf, ...c.anyOf, ...(c.assertionKinds.length > 0 ? ["assertion"] : []), ...(c.assertionKinds.includes("ui-test") ? ["gate"] : [])];
  const accepted = [...new Set(named)].filter((k): k is OweKind => (OWE_KINDS as readonly string[]).includes(k));
  return accepted.length > 0 ? accepted : [...OWE_KINDS];
}

/** The assertion kinds the CLI's grammar takes (internal/scaffold). */
export const ASSERTION_KINDS = ["ui-test", "unit-test", "gate-check", "geometry-fn"] as const;

/** One owe as the close dialog's pickers hold it. */
export type OwePick =
  | { kind: "assertion"; assertionKind: string; platform: string; symbol: string }
  | { kind: "primer"; platform: string; line: string }
  | { kind: "gate"; gate: string; check: string }
  | { kind: "amendment"; ruling: string; date: string };

/** oweString is pick in the CLI's grammar, or null while a part of it is empty. */
export function oweString(pick: OwePick): string | null {
  const parts = (...ps: string[]) => {
    const t = ps.map((p) => p.trim());
    return t.every((p) => p !== "") ? t : null;
  };
  switch (pick.kind) {
    case "assertion": {
      const p = parts(pick.assertionKind, pick.platform, pick.symbol);
      return p && `assertion:${p.join(":")}`;
    }
    case "primer": {
      const p = parts(pick.platform, pick.line);
      return p && `primer:${p.join(":")}`;
    }
    case "gate": {
      const p = parts(pick.gate, pick.check);
      return p && `gate:${p.join("#")}`;
    }
    case "amendment": {
      const p = parts(pick.ruling, pick.date);
      return p && `amendment:${p.join("@")}`;
    }
  }
}

/** oweOf is a defect's owe in the CLI's grammar, or null for a kind the grammar has not. */
export function oweOf(o: Owe): string | null {
  switch (o.kind) {
    case "assertion":
      return o.assertion ? `assertion:${o.assertion.kind}:${o.assertion.platform}:${o.assertion.ref}` : null;
    case "primer":
      return o.primer ? `primer:${o.primer.platform}:${o.primer.line}` : null;
    case "gate":
      return o.gate ? `gate:${o.gate}` : null;
    case "amendment":
      return o.amendment ? `amendment:${o.amendment}` : null;
    default:
      return null;
  }
}

/** or joins words as "a", "a or b", "a, b or c". */
function or(words: readonly string[]): string {
  return words.length < 2 ? words.join("") : `${words.slice(0, -1).join(", ")} or ${words[words.length - 1]}`;
}

function article(word: string): string {
  return /^[aeiou]/.test(word) ? `an ${word}` : `a ${word}`;
}

const PROOF_NAMES: Readonly<Record<string, string>> = {
  assertion: "test",
  primer: "primer line",
  gate: "gate check",
  amendment: "ruling amendment",
};

function proofName(kind: string): string {
  return PROOF_NAMES[kind] ?? kind;
}

/**
 * stillOwed is what closing a defect of a class with owes (CLI grammar)
 * still lacks, in words, as defect-closed-owing judges it; empty when the
 * owes are enough. A class with no owes, or one gantry.yaml does not
 * know (classOwes undefined), owes only that some owe is given.
 */
export function stillOwed(
  classOwes: ClassOwes | undefined,
  owes: readonly string[],
  format: "sentence-fragment" | "checklist" = "sentence-fragment",
): string[] {
  const checklist = format === "checklist";
  const kinds = owes.map((o) => o.slice(0, Math.max(0, o.indexOf(":"))));
  const c = classOwes ?? { anyOf: [], allOf: [], assertionKinds: [] };
  const out: string[] = [];
  if (c.anyOf.length > 0 && !c.anyOf.some((k) => kinds.includes(k))) {
    if (checklist) {
      const names = c.anyOf.map(proofName);
      const first = names[0] ?? "";
      out.push(names.length === 1 ? `This class needs ${article(first)}.` : `This class needs one of these: ${or(names)}.`);
    } else out.push(`one owe of kind ${or(c.anyOf)}`);
  }
  for (const kind of c.allOf) {
    if (!kinds.includes(kind)) out.push(checklist ? `This class needs ${article(proofName(kind))}.` : `${article(kind)} owe`);
  }
  if (c.assertionKinds.length > 0) {
    const ok = owes.some((o) => {
      if (o.startsWith("gate:")) return c.assertionKinds.includes("ui-test");
      return o.startsWith("assertion:") && c.assertionKinds.includes(o.split(":")[1] ?? "");
    });
    if (!ok) out.push(checklist ? `This class needs a test of kind ${or(c.assertionKinds)}.` : `an assertion of kind ${or(c.assertionKinds)}`);
  }
  if (out.length === 0 && owes.length === 0) {
    out.push(checklist
      ? "Add a gate check, a primer line, a test or a ruling amendment."
      : "one owe of any kind: a gate check, a primer line, an assertion or a ruling amendment");
  }
  return out;
}
