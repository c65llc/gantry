// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Every field of the result types in src/types.ts, as data, for the Go to
// TypeScript drift test in core.test.ts. Each list is a Record over the
// type's keys, so tsc fails when a field is added to or removed from a type
// without this file; the test fails when Go marshals a field the type lacks.

import type {
  Amendment,
  Assertion,
  CaptureResult,
  Cell,
  ClassOwes,
  Defect,
  Diagnostic,
  EditResult,
  Exemption,
  Extends,
  Fix,
  Frame,
  FigmaProvenance,
  GenerateResult,
  LintResult,
  Model,
  ModelConfig,
  Owe,
  Pass,
  Primer,
  PrimerLine,
  PrimerRef,
  Ref,
  Replacement,
  Replaces,
  RuleInfo,
  Ruling,
  ScopeResult,
  TallyRow,
  TestSymbol,
} from "../src/types.ts";

/** fields lists T's keys; `true` marks a field Go always sends, `false` one it may omit (omitempty). */
type Fields<T> = Record<keyof T, boolean>;

export const MODEL: Fields<Model> = {
  config: true,
  rulings: true,
  defects: true,
  passes: true,
  primers: true,
  frames: true,
  citedBy: true,
  loadErrors: true,
  references: true,
};

export const MODEL_CONFIG: Fields<ModelConfig> = {
  content: true,
  platforms: true,
  platformLabels: false,
  core: true,
  apps: true,
  appearances: true,
  severities: true,
  classes: true,
  classOwes: true,
  owners: true,
  requiredRulingFields: true,
  defectPrefix: true,
  gates: true,
  testGlobs: true,
  penpotBaseUrl: false,
  extends: false,
};

export const EXTENDS: Fields<Extends> = { name: true, repo: true, commit: true, path: true };

export const EXEMPTION: Fields<Exemption> = { platforms: true, reason: true };

export const CLASS_OWES: Fields<ClassOwes> = { anyOf: true, allOf: true, assertionKinds: true };

export const RULING: Fields<Ruling> = {
  id: true,
  noun: true,
  status: true,
  supersededBy: true,
  owner: true,
  apps: true,
  cells: true,
  fields: true,
  assertions: true,
  refs: true,
  design: true,
  motion: true,
  amendments: true,
  body: true,
  file: true,
  base: true,
  source: true,
  exempt: false,
};

export const ASSERTION: Fields<Assertion> = { kind: true, ref: true, platform: true };

export const CELL: Fields<Cell> = { default: true, apps: true };

export const REPLACES: Fields<Replaces> = { ruling: true, pass: true, section: true, none: true };

export const AMENDMENT: Fields<Amendment> = {
  date: true,
  pass: true,
  by: true,
  summary: true,
  change: true,
  replaces: true,
  assertions: true,
  evidence: true,
};

export const PRIMER_REF: Fields<PrimerRef> = { platform: true, line: true };

export const OWE: Fields<Owe> = {
  kind: true,
  assertion: false,
  primer: false,
  gate: false,
  amendment: false,
};

export const DEFECT: Fields<Defect> = {
  id: true,
  title: true,
  platforms: true,
  apps: true,
  rulings: true,
  severity: true,
  class: true,
  status: true,
  source: false,
  legacyDuplicateOf: true,
  wontfixReason: true,
  frames: true,
  issue: true,
  owes: true,
  body: true,
  file: true,
};

export const PASS: Fields<Pass> = {
  id: true,
  title: true,
  date: true,
  status: true,
  apps: true,
  platforms: true,
  appearances: true,
  rulings: true,
  defects: true,
  body: true,
  file: true,
};

export const PRIMER: Fields<Primer> = { platform: true, lines: true, body: true, file: true };

export const PRIMER_LINE: Fields<PrimerLine> = {
  id: true,
  wrong: true,
  right: true,
  reference: true,
  why: true,
  defect: true,
};

export const FRAME: Fields<Frame> = {
  id: true,
  sha256: true,
  mime: true,
  kind: true,
  platform: true,
  device: true,
  appearance: true,
  app: true,
  pass: true,
  commit: true,
  note: true,
  bytes: true,
  width: true,
  height: true,
  dirty: true,
  state: true,
  source: false,
  figma: false,
};

export const FIGMA_PROVENANCE: Fields<FigmaProvenance> = { file: true, node: true, version: true, scale: false };

export const LINT: Fields<LintResult> = {
  diagnostics: true,
  tally: true,
  errors: true,
  warnings: true,
  infos: true,
  passed: true,
  tests: true,
};

export const DIAGNOSTIC: Fields<Diagnostic> = {
  rule: true,
  severity: true,
  file: true,
  path: true,
  line: false,
  message: true,
  fix: false,
  docs: true,
};

export const FIX: Fields<Fix> = { description: true, replace: false };

export const REPLACEMENT: Fields<Replacement> = { file: true, path: true, value: true };

export const TALLY_ROW: Fields<TallyRow> = {
  rung: true,
  rule: true,
  examined: true,
  findings: true,
  baselined: false,
  skipped: true,
  note: false,
};

export const GENERATE: Fields<GenerateResult> = { write: true, remove: true };

export const SCOPE: Fields<ScopeResult> = { content: true, read: true, heads: true, ignore: false };

export const EDIT: Fields<EditResult> = { files: true, created: true, diagnostics: true };

export const RULE_INFO: Fields<RuleInfo> = {
  id: true,
  rung: true,
  kind: true,
  default: true,
  summary: true,
  docs: true,
  cli: false,
};

export const CAPTURE: Fields<CaptureResult> = { files: true, blobs: true, frames: true, warnings: true };

export const REF: Fields<Ref> = { kind: true, id: true, state: true, fragment: true, offset: true, length: true };

export const TEST_SYMBOL: Fields<TestSymbol> = { name: true, bare: true, line: true };

/**
 * keysMatch reports how value's keys differ from fields: the keys Go sent
 * that the type lacks, and the always-sent keys missing. Both empty is a match.
 */
export function keysMatch(value: object, fields: Record<string, boolean>): { unknown: string[]; missing: string[] } {
  const got = Object.keys(value);
  return {
    unknown: got.filter((k) => !(k in fields)).sort(),
    missing: Object.keys(fields)
      .filter((k) => fields[k] && !got.includes(k))
      .sort(),
  };
}
