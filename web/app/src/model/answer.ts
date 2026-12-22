// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The answer form's model: what is typed for a proposed ruling, the one
// answer op it builds, and what the ruling still lacks before it can be
// marked as ruled. Core checks the same list (internal/scaffold's
// AnswerRuling); here it says what is missing while the form is filled in.

import type { EditOp, ModelConfig, Ruling } from "@c65llc/gantry-core";

import { isMissing, parseAssertion } from "./assertions.ts";
import type { KnownTests } from "./assertions.ts";
import { amendOp, emptyDraft } from "./amend.ts";
import type { AmendDraft } from "./amend.ts";

/** What the form holds; an absent field keeps what the ruling has. */
export interface AnswerDraft extends Pick<AmendDraft, "body" | "cells"> {
  owner?: string;
  by?: string;
  /** The project's own ruling fields, by name, as text. */
  fields?: Record<string, string>;
  /** Assertions to add, each kind:platform:symbol. */
  assertions?: readonly string[];
}

/** The required fields that have controls of their own. */
const FIXED_FIELDS: ReadonlySet<string> = new Set(["owner", "cells", "assertion", "assertions"]);

/** answerFields are the ruling fields gantry.yaml requires that the form asks for by name; the noun only of a ruling without one. */
export function answerFields(config: Pick<ModelConfig, "requiredRulingFields">, ruling: Pick<Ruling, "noun">): string[] {
  return config.requiredRulingFields.filter((name) => !FIXED_FIELDS.has(name) && (name !== "noun" || ruling.noun.trim() === ""));
}

/** fieldText is the value a ruling has for a field, as the form shows and core reads it: one-line YAML. */
export function fieldText(ruling: Ruling, name: string): string {
  if (name === "noun") return ruling.noun;
  if (name === "design") return ruling.design?.length ? JSON.stringify(ruling.design) : "";
  const value = Object.hasOwn(ruling.fields, name) ? ruling.fields[name] : undefined;
  if (value === undefined || value === null) return "";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

/** answerOp is the answer op for draft on ruling, dated date; settle marks it as ruled. */
export function answerOp(ruling: Ruling, draft: AnswerDraft, date: string, settle: boolean): EditOp {
  // The body and cells are compared with the ruling exactly as an amendment's are.
  const { body, cells } = amendOp(ruling.id, { ...emptyDraft(), ...content(draft) }, date, ruling);
  const op: EditOp = { op: "answer", ruling: ruling.id };
  if (draft.owner !== undefined && draft.owner !== ruling.owner) op.owner = draft.owner;
  if (body !== undefined) op.body = body;
  if (cells !== undefined) op.cells = cells;
  const fields = Object.entries(draft.fields ?? {}).filter(([name, text]) => text.trim() !== fieldText(ruling, name));
  if (fields.length > 0) op.fields = Object.fromEntries(fields);
  if (draft.assertions !== undefined && draft.assertions.length > 0) op.assertions = [...draft.assertions];
  if (settle) {
    op.status = "ruled";
    op.date = date;
    const by = draft.by?.trim() ?? "";
    if (by !== "") op.by = by;
  }
  return op;
}

function content(draft: AnswerDraft): Pick<AmendDraft, "body" | "cells"> {
  return {
    ...(draft.body === undefined ? {} : { body: draft.body }),
    ...(draft.cells === undefined ? {} : { cells: draft.cells }),
  };
}

/**
 * unsavedAnswer is what current still has to write once submitted is saved.
 * Every field but the assertions says what the ruling should hold, so writing
 * it again changes nothing; assertions are added, so those saved are dropped.
 */
export function unsavedAnswer(current: AnswerDraft, submitted: AnswerDraft): AnswerDraft {
  if (current.assertions === undefined) return current;
  const saved = new Set(submitted.assertions);
  return { ...current, assertions: current.assertions.filter((line) => !saved.has(line)) };
}

/** changesAnswer reports whether saving draft would write anything. */
export function changesAnswer(ruling: Ruling, draft: AnswerDraft): boolean {
  const op = answerOp(ruling, draft, "", false);
  return op.owner !== undefined || op.body !== undefined || op.cells !== undefined || op.fields !== undefined || op.assertions !== undefined;
}

/**
 * unheldPlatforms is the platforms the ruling, with draft applied, has a
 * rule for that no test, check or function that exists holds.
 */
export function unheldPlatforms(
  config: Pick<ModelConfig, "platforms" | "gates">,
  tests: KnownTests,
  ruling: Ruling,
  draft: AnswerDraft,
): string[] {
  const assertions = [...ruling.assertions, ...(draft.assertions ?? []).map(parseAssertion).filter((a) => a !== null)];
  return config.platforms.filter((platform) => {
    const update = draft.cells && Object.hasOwn(draft.cells, platform) ? draft.cells[platform] : undefined;
    const current = Object.hasOwn(ruling.cells, platform) ? ruling.cells[platform] : undefined;
    const rule = (update?.default ?? current?.default ?? "").trim();
    return rule !== "" && !rule.startsWith("n/a") && !assertions.some((a) => a.platform === platform && !isMissing(config, tests, a));
  });
}

/** missingAnswer lists what the ruling, with draft applied, lacks to be marked as ruled. */
export function missingAnswer(
  config: Pick<ModelConfig, "platforms" | "requiredRulingFields">,
  ruling: Ruling,
  draft: AnswerDraft,
): string[] {
  const missing: string[] = [];
  if ((draft.body ?? ruling.body).trim() === "") missing.push("an answer");
  for (const platform of config.platforms) {
    const update = draft.cells && Object.hasOwn(draft.cells, platform) ? draft.cells[platform] : undefined;
    const current = Object.hasOwn(ruling.cells, platform) ? ruling.cells[platform] : undefined;
    if ((update?.default ?? current?.default ?? "").trim() === "") missing.push(`a rule for ${platform}`);
  }
  if (config.requiredRulingFields.includes("owner") && (draft.owner ?? ruling.owner).trim() === "") missing.push("an owner");
  for (const name of answerFields(config, ruling)) {
    if ((draft.fields?.[name] ?? fieldText(ruling, name)).trim() === "") missing.push(`a value for ${name}`);
  }
  if (ruling.assertions.length + (draft.assertions?.length ?? 0) === 0) missing.push("an assertion: the test, gate check or function that holds it");
  return missing;
}
