// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The amend form's model: the draft it holds, the one core.EditOp it
// builds (in `gantry amend`'s grammar, dated from the browser's clock),
// the choices for what an amendment replaces, and whether the open host
// can take the change.

import type { CellUpdate, EditOp, Ruling } from "@c65llc/gantry-core";

import type { Host } from "../host/host.ts";

/** What the form holds; assertions are one kind:platform:symbol per line. */
export interface AmendDraft {
  summary: string;
  replaces: string;
  change: string;
  by: string;
  pass: string;
  assertions: string;
  evidence: string[];
  /** Optional current-answer replacement; an empty string clears the answer. */
  body?: string;
  /** Draft platform patches; null app answers request inheritance. */
  cells?: Record<string, CellUpdate>;
}

export function emptyDraft(): AmendDraft {
  return { summary: "", replaces: "", change: "", by: "", pass: "", assertions: "", evidence: [] };
}

/** localDate is d's calendar day in the browser's zone, as YYYY-MM-DD. */
export function localDate(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/**
 * amendOp is the amend op for draft on ruling, dated date. Text is
 * trimmed, and what is empty is left out, as the CLI leaves out a flag
 * not given. Current-answer text preserves whitespace; passing current omits
 * unchanged content and app resets that already inherit. No input is mutated.
 */
export function amendOp(ruling: string, draft: AmendDraft, date: string, current?: Ruling): EditOp {
  const op: EditOp = { op: "amend", ruling };
  const set = (key: "summary" | "replaces" | "change" | "by" | "pass", value: string) => {
    const v = value.trim();
    if (v !== "") op[key] = v;
  };
  set("summary", draft.summary);
  set("replaces", draft.replaces);
  set("change", draft.change);
  set("by", draft.by);
  set("pass", draft.pass);
  const assertions = draft.assertions
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
  if (assertions.length > 0) op.assertions = assertions;
  if (draft.evidence.length > 0) op.evidence = [...draft.evidence];
  if (draft.body !== undefined && draft.body !== current?.body) op.body = draft.body;
  const cells = Object.fromEntries(Object.entries(draft.cells ?? {}).flatMap(([platform, update]) => {
    const original = current && Object.hasOwn(current.cells, platform) ? current.cells[platform] : undefined;
    const changed: CellUpdate = {};
    if (update.default !== undefined && update.default !== original?.default) changed.default = update.default;
    const apps = Object.fromEntries(Object.entries(update.apps ?? {}).filter(([app, value]) => {
      const previous = original && Object.hasOwn(original.apps, app) ? original.apps[app] : undefined;
      // Without an original snapshot, core must receive the explicit reset.
      return value === null ? current === undefined || previous !== undefined : value !== previous;
    }));
    if (Object.keys(apps).length > 0) changed.apps = apps;
    return Object.keys(changed).length > 0 ? [[platform, changed]] : [];
  }));
  if (Object.keys(cells).length > 0) op.cells = cells;
  op.date = date;
  return op;
}

/**
 * sections is the headings of a Markdown body, outside fenced code, that
 * can name a section in `replaces` (the grammar splits on ":", so a
 * heading holding one cannot), each once.
 */
export function sections(body: string): string[] {
  const out: string[] = [];
  let fence: string | null = null;
  for (const line of body.split("\n")) {
    const f = /^ {0,3}(`{3,}|~{3,})/.exec(line);
    if (f) {
      const mark = (f[1] as string).slice(0, 3);
      if (fence === null) fence = mark;
      else if (mark === fence) fence = null;
      continue;
    }
    if (fence !== null) continue;
    const h = /^ {0,3}#{1,6}\s+(.*?)\s*#*\s*$/.exec(line);
    const text = h?.[1]?.trim();
    if (text && !text.includes(":") && !out.includes(text)) out.push(text);
  }
  return out;
}

/** One choice of what an amendment replaces: its replaces value, and its label. */
export interface ReplacesOption {
  value: string;
  label: string;
}

/**
 * replacesOptions is what an amendment to r can say it replaces, the usual
 * one first: the current answer, which is the ruling as of the newest pass
 * an amendment names, or else the newest its evidence comes from
 * (evidencePasses, oldest first); one section of it; the ruling as of each
 * earlier pass; and nothing. A ruling with no pass on record has no earlier
 * answer that can be named, so an amendment to it replaces "none".
 */
export function replacesOptions(r: Ruling, evidencePasses: readonly string[] = []): ReplacesOption[] {
  const usable = (p: string) => p !== "" && !p.includes(":");
  const amended = [...new Set(r.amendments.map((a) => a.pass).filter(usable))].reverse();
  const passes = [...new Set([...amended, ...[...evidencePasses].reverse().filter(usable)])];
  const [newest] = passes;
  if (newest === undefined) return [{ value: "none", label: "The current answer (no pass on record to name)" }];
  const heads = sections(r.body);
  const out: ReplacesOption[] = [{ value: `${r.id}:${newest}`, label: `The current answer, as of pass ${newest}` }];
  passes.forEach((p, i) => {
    if (i > 0) out.push({ value: `${r.id}:${p}`, label: `The whole ruling, as of pass ${p}` });
    if (amended.includes(p)) for (const s of heads) out.push({ value: `${r.id}:${p}:${s}`, label: `Section “${s}”, as of pass ${p}` });
  });
  return [...out, { value: "none", label: "Nothing (a new rule)" }];
}

/**
 * saveMode is what Save does on host: write the files, queue the change
 * for download (a view-only folder), or nothing (a host that can neither),
 * when Save is disabled.
 */
export function saveMode(host: Pick<Host, "canWrite" | "pending"> | null): "write" | "queue" | "none" {
  if (!host) return "none";
  if (host.canWrite) return "write";
  return host.pending ? "queue" : "none";
}
