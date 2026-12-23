// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The values core takes and returns, field for field as the Go package
// github.com/c65llc/gantry/core marshals them (its JSON tags are the
// source of truth; keep this file in step with core/*.go and
// internal/diag). Lists and maps are never null; a field Go tags
// omitempty is optional here.

/** A project: file contents keyed by project-relative slash path. */
export type Files = Record<string, string>;

/** How serious a finding is. "off" never appears in results. */
export type Severity = "error" | "warn" | "info" | "off";

/** The rungs of the verification ladder, in the order the tally lists them. */
export type Rung = "schema" | "refs" | "assertions" | "owes" | "history" | "gates" | "evidence";

/** internal/diag.Replacement: sets the value at path inside file. */
export interface Replacement {
  file: string;
  path: string;
  value: string;
}

/** internal/diag.Fix: how to clear a finding. */
export interface Fix {
  description: string;
  /** Present when the fix is a safe automatic replacement. */
  replace?: Replacement;
}

/** internal/diag.Diagnostic: one finding. */
export interface Diagnostic {
  rule: string;
  severity: Severity;
  /** Project-relative, with "/". */
  file: string;
  /** Where in the file, in dotted, indexed form, or "". */
  path: string;
  /** 1-based; absent when unknown. */
  line?: number;
  message: string;
  fix?: Fix;
  /** The rule's documentation page, https://gantry.uijig.com/rules/<rule>/. Lint always sets it. */
  docs: string;
}

/**
 * internal/diag.TallyRow: what one rule examined and found, so a rule that
 * checked nothing is visible. skipped is why the rule did not run, or "".
 */
export interface TallyRow {
  rung: Rung;
  rule: string;
  examined: number;
  findings: number;
  /** The findings the lint baseline suppressed; absent when none. */
  baselined?: number;
  skipped: string;
  /** How a rule that ran ran, when not the usual way (assertion-unresolved in a base: true project checks shape only); absent when none. */
  note?: string;
}

/**
 * core.LintOptions. strict also fails on warnings. base is the project at
 * the ref the history rules compare with, as `gantry lint --base` reads it:
 * absent skips those rules, and files with no gantry.yaml that loads are an
 * empty base (base-empty). ancestor is the merge-base of the base and HEAD;
 * absent makes the base the fork point.
 */
export interface LintOptions {
  strict?: boolean;
  base?: Files;
  ancestor?: Files;
  /** Paths listed by the host, including files whose contents were not read. */
  paths?: readonly string[];
}

/**
 * core.LintResult: the sorted findings, the tally, the count of each
 * severity, and passed, the CLI's exit status: no errors and, when
 * strict, no warnings.
 */
export interface LintResult {
  diagnostics: Diagnostic[];
  tally: TallyRow[];
  errors: number;
  warnings: number;
  infos: number;
  passed: boolean;
  /**
   * The names an assertion on each platform (and core) resolves to, sorted:
   * scoped and bare. Core always sends it; a lint read from the CLI does not.
   */
  tests?: Record<string, string[]>;
}

/** core.GenerateResult: the generated files to write, and the orphans under the generated directory to remove. */
export interface GenerateResult {
  write: Record<string, string>;
  remove: string[];
}

/**
 * core.ScopeResult: which of a folder's files the project uses. content is
 * the content directory; read is every file the host must read in full,
 * sorted; heads is the blob of every evidence frame present, sorted, of
 * which the host reads only the first 1024 bytes.
 */
export interface ScopeResult {
  content: string;
  read: string[];
  heads: string[];
  /** Repository ignore files needed to scope an implicit retired-path scan. */
  ignore?: string[];
}

/** A record reference, "<kind>:<id>", that citedBy is keyed by. */
export type CitedRef = `ruling:${string}` | `defect:${string}` | `pass:${string}`;

/** A citing record, "<kind>:<id>": any record kind. */
export type RecordRef = CitedRef | `primer:${string}` | `frame:${string}`;

/**
 * core.ModelResult: the read view of a project. citedBy maps each cited
 * ruling, defect and pass to the records that cite it. loadErrors counts
 * the load findings of error severity, so a UI can say "fix lint first".
 */
export interface Model {
  config: ModelConfig;
  rulings: Ruling[];
  defects: Defect[];
  passes: Pass[];
  primers: Primer[];
  frames: Frame[];
  citedBy: Partial<Record<CitedRef, RecordRef[]>>;
  loadErrors: number;
  /**
   * What each reference the records make leads to, by reference as written
   * ("@token:button-bg"): every one that does not resolve, and every one to
   * a Starboard or Airframe record. One that could not be checked is absent.
   */
  references: Record<string, Reference>;
}

/** core.Reference: what a reference leads to. */
export interface Reference {
  /** Why it leads nowhere; "" when it resolves. */
  broken: string;
  /** The reference with the closest name, for a broken one; "" when none is close. */
  nearest: string;
  /** What the sibling calls the record; "" when it has no name. */
  title: string;
  /** What the sibling says of it, such as a token's value. */
  facts: Fact[];
}

/** core.Fact: one thing a sibling says of its record. */
export interface Fact {
  label: string;
  value: string;
  /** The value as CSS paints it, when it is a colour: a derived one with the tokens it comes from worked in. */
  color?: string;
}

/**
 * core.ModelConfig: the part of gantry.yaml a UI needs, platforms and
 * classes in gantry.yaml's order; classOwes is what closing a defect of
 * each class must carry.
 */
export interface ModelConfig {
  content: string;
  platforms: string[];
  /** What each platform is called, for those gantry.yaml labels other than by their name. */
  platformLabels?: Record<string, string>;
  /** Whether the project has a core platform. */
  core: boolean;
  apps: string[];
  appearances: string[];
  severities: string[];
  classes: string[];
  classOwes: Record<string, ClassOwes>;
  owners: string[];
  requiredRulingFields: string[];
  defectPrefix: string;
  /** Each gate gantry.yaml declares, and the IDs of its checks. */
  gates: Record<string, string[]>;
  /**
   * Each platform's test-file globs (and "core"'s, when the project has a
   * core platform), project-relative, with doublestar's syntax: `**`, `*`,
   * `?` and `{a,b}`. A platform with none maps to [].
   */
  testGlobs: Record<string, string[]>;
  /** The pinned base the project follows; absent without one. */
  extends?: Extends;
  /** Configured Penpot instance origin, absent when the hosted default applies. */
  penpotBaseUrl?: string;
}

/**
 * core.ClassOwes: what closing a defect of one class must carry, as
 * defect-closed-owing checks it: an owe of one of the kinds in anyOf, or one
 * of every kind in allOf, and, when assertionKinds is set, an assertion of
 * one of those kinds (a gate check counts as a ui-test).
 */
export interface ClassOwes {
  anyOf: string[];
  allOf: string[];
  assertionKinds: string[];
}

/** core.Assertion: a test that holds a ruling. */
export interface Assertion {
  kind: string;
  ref: string;
  platform: string;
}

/** core.Cell: a ruling's rule for one platform, with any per-app override. */
export interface Cell {
  default: string;
  apps: Record<string, string>;
}

/** Changes named cell values. A null app answer resets that override to the default. */
export interface CellUpdate {
  default?: string;
  apps?: Record<string, string | null>;
}

/** core.Replaces: what an amendment replaces. */
export interface Replaces {
  ruling: string;
  pass: string;
  section: string;
  none: boolean;
}

/** core.Amendment: one dated change to a ruling. */
export interface Amendment {
  date: string;
  pass: string;
  by: string;
  summary: string;
  change: string;
  replaces: Replaces;
  assertions: Assertion[];
  evidence: string[];
}

/** core.Ruling: a ruled pattern. fields holds the profile fields beyond the fixed ones, dates as "2006-01-02". */
export interface Ruling {
  id: string;
  noun: string;
  status: string;
  supersededBy: string;
  owner: string;
  apps: string[];
  cells: Record<string, Cell>;
  fields: Record<string, unknown>;
  assertions: Assertion[];
  refs: string[];
  /** Figma nodes and screens cited as design references. */
  design?: string[];
  /** The Airframe transition tokens the ruling holds, by name. */
  motion: string[];
  amendments: Amendment[];
  body: string;
  file: string;
  /** The base a base ruling was read from (gantry.yaml's extends); "" for the project's own. A base ruling is read-only. */
  base: string;
  /** Where the ruling's file is in the project: file, or for a base ruling the same file in the vendored copy, .gantry/base/<base>/. */
  source: string;
  /** Set when extends.exempt says the project does not follow this base ruling. */
  exempt?: Exemption;
}

/** core.Exemption: the platforms a base ruling is not followed on (every one when empty) and why. */
export interface Exemption {
  platforms: string[];
  reason: string;
}

/** core.Extends: the pinned base gantry.yaml's extends names. */
export interface Extends {
  name: string;
  repo: string;
  commit: string;
  path: string;
}

/** core.PrimerRef: names a line of a platform's primer. */
export interface PrimerRef {
  platform: string;
  line: string;
}

/** core.Owe: one thing a defect owes before it closes; kind says which other field is set. */
export interface Owe {
  kind: string;
  assertion?: Assertion;
  primer?: PrimerRef;
  gate?: string;
  amendment?: string;
}

/** core.Defect: a seen defect. */
export interface Defect {
  id: string;
  title: string;
  platforms: string[];
  apps: string[];
  rulings: string[];
  severity: string;
  class: string;
  status: string;
  /** Stable source identity of an imported Figma comment. */
  source?: string;
  legacyDuplicateOf: string;
  wontfixReason: string;
  frames: string[];
  issue: string;
  owes: Owe[];
  body: string;
  file: string;
}

/** core.Pass: one design pass. */
export interface Pass {
  id: string;
  title: string;
  date: string;
  status: string;
  apps: string[];
  platforms: string[];
  appearances: string[];
  rulings: string[];
  defects: string[];
  body: string;
  file: string;
}

/** core.PrimerLine: one wrong/right pair of a platform's primer. */
export interface PrimerLine {
  id: string;
  wrong: string;
  right: string;
  reference: string;
  why: string;
  defect: string;
}

/** core.Primer: one platform's primer. */
export interface Primer {
  platform: string;
  lines: PrimerLine[];
  body: string;
  file: string;
}

/** core.Frame: one entry of the evidence manifest. */
export interface Frame {
  id: string;
  sha256: string;
  mime: string;
  /** What the evidence is: a screenshot, a recording of a transition, or measured animation timings. */
  kind: FrameKind;
  platform: string;
  device: string;
  appearance: string;
  app: string;
  pass: string;
  commit: string;
  note: string;
  bytes: number;
  width: number;
  height: number;
  dirty: boolean;
  /** Where the frame's blob stands: the real file, an LFS pointer not yet pulled, or no file. */
  state: FrameState;
  /** Absent on legacy capture records. */
  source?: "capture" | "figma";
  figma?: FigmaProvenance;
}

/** The exact design node and revision that produced a Figma frame. */
export interface FigmaProvenance {
  file: string;
  node: string;
  version: string;
  scale?: number;
}

/** core.Frame's kind. */
export type FrameKind = "frame" | "clip" | "trace";

/** core.Frame's state. */
export type FrameState = "pulled" | "pointer" | "missing";

/** One record query returns: its front-matter object, as `gantry query --json` prints it. */
export type QueryRecord = Record<string, unknown>;

/** The operations core.EditOp knows. */
export type EditOpName = "new-ruling" | "answer" | "new-defect" | "edit-defect" | "new-pass" | "edit-pass" | "amend" | "close" | "new-primer-line" | "rename-primer-line" | "generate";

/**
 * core.EditOp: one edit, in the CLI's grammar. The fields each op takes:
 *
 *   new-ruling: id, noun
 *   answer:     ruling, owner, body, cells, status, by, date (a proposed ruling's answer; status "ruled" settles it)
 *   new-defect: title, class, severity, rulings, platforms, apps, frames, body
 *   edit-defect: defect, title, class, severity, rulings, platforms, apps, frames, body, status
 *                (all of a defect's fields: one left out is cleared, except body and status)
 *   new-pass:   slug, title, date
 *   edit-pass:  pass, title, date, status, apps, platforms, appearances, rulings, defects, body
 *               (all of a pass: a list left out is cleared; date, status and body stay)
 *   amend:      ruling, summary, replaces, change, by, pass, date, assertions, evidence, body, cells
 *   close:      defect, owes
 *   new-primer-line:    platform, id, wrong, right, defect, reference, why
 *   rename-primer-line: platform, id, newId (may change several files)
 *   generate:   none (last in a list: writes the generated pages the others made stale)
 *
 * The host always passes date: core reads no clock.
 */
export interface EditOp {
  op: EditOpName;
  id?: string;
  noun?: string;
  title?: string;
  class?: string;
  severity?: string;
  rulings?: string[];
  platforms?: string[];
  apps?: string[];
  frames?: string[];
  slug?: string;
  /** edit-pass: what the pass looked at, and what it found. */
  appearances?: string[];
  defects?: string[];
  date?: string;
  ruling?: string;
  summary?: string;
  replaces?: string;
  change?: string;
  by?: string;
  pass?: string;
  assertions?: string[];
  evidence?: string[];
  /**
   * amend and answer: replace the current Markdown answer, including an
   * explicit empty string; omission preserves it. new-defect: the account
   * of what is wrong.
   */
  body?: string;
  /** Patch named defaults/overrides only; unknown targets and blank cell answers refuse the whole edit. */
  cells?: Record<string, CellUpdate>;
  defect?: string;
  owes?: string[];
  /** new-primer-line and rename-primer-line: the primer's platform. */
  platform?: string;
  wrong?: string;
  right?: string;
  reference?: string;
  why?: string;
  /** rename-primer-line: the line's new ID (id is its current one). */
  newId?: string;
  /** answer: the values of the fields rulings.required lists, by name: text, a number, or a one-line YAML list or mapping. */
  fields?: Record<string, string>;
  /** answer: who owns the ruling; omission keeps the current owner. */
  owner?: string;
  /** answer: "ruled" settles the ruling; omission keeps it proposed. edit-defect: "open", "fixed" or, with why, "wontfix"; omission keeps the status. edit-pass: "open" or "landed". */
  status?: "ruled" | "open" | "fixed" | "wontfix" | "landed";
}

/**
 * core.EditResult: the full new content of every changed or new file, the
 * IDs of the records the ops created in op order, and the lint findings in
 * the changed files. The host writes files.
 */
export interface EditResult {
  files: Record<string, string>;
  created: string[];
  diagnostics: Diagnostic[];
}

/** core.CaptureInput: one file to record as evidence; data is its bytes, base64 (standard alphabet). */
export interface CaptureInput {
  /** The file's name as the caller has it; only its base name and extension are used. */
  name: string;
  data: string;
}

/**
 * core.CaptureOptions: `gantry evidence add`'s flags. platform and
 * appearance are required; "" leaves the rest out. A label names one frame,
 * so it takes one input; "" labels each frame
 * <pass>-<platform>-<appearance>-<file stem>.
 */
export interface CaptureOptions {
  platform: string;
  appearance: string;
  pass: string;
  device: string;
  app: string;
  label: string;
  note: string;
  /** frame (the default when absent), clip or trace. */
  kind?: FrameKind;
}

/**
 * core.Head: the commit the frames are captured at and whether tracked
 * files differ from it, as the host read them from git. An empty commit
 * says the host has none: the frames carry no commit and the result warns.
 */
export interface Head {
  commit: string;
  dirty: boolean;
}

/**
 * core.CaptureResult: what a capture wrote, for the host to write. files
 * holds the text files (the evidence manifest, in full); blobs the new
 * binary blobs by project-relative path, base64 (a blob the project
 * already stores is not sent again). frames are the new frames in input
 * order, and warnings what the CLI would warn of.
 */
export interface CaptureResult {
  files: Record<string, string>;
  blobs: Record<string, string>;
  frames: Frame[];
  warnings: string[];
}

/**
 * core.FidelityOptions: `gantry fidelity`'s scoring flags. pass defaults to
 * the latest pass, gate to "fidelity", threshold (0 to 1) to 0.15; areas
 * sets the threshold of each Starboard area's screens.
 */
export interface FidelityOptions {
  pass?: string;
  gate?: string;
  threshold?: number;
  areas?: Record<string, number>;
}

/** One gate finding, as a gate prints it. */
export interface GateFinding {
  file: string;
  line: number;
  message: string;
  rule: string;
}

/** A place a gate was told to look away, and why. */
export interface GateExemption {
  file: string;
  line: number;
  marker: string;
  reason: string;
}

/** The gate report `gantry fidelity` prints. */
export interface GateReport {
  gate: string;
  checks: { id: string; scanned: number }[];
  selftest: { flagged: number; ignored: number; ok: boolean } | null;
  scanned: { files: number; items: number };
  findings: GateFinding[];
  exemptions: GateExemption[];
}

/** core.FidelitySide: a capture scored against its comp; verdict is within, accepted or over. */
export interface FidelitySide {
  frame: string;
  screen: string;
  comp: string;
  perceptual: number;
  structural: number;
  limit: number;
  verdict: "within" | "accepted" | "over";
}

/** core.FidelityUnpaired: a capture of screen that could not be scored, and why. */
export interface FidelityUnpaired {
  frame: string;
  screen: string;
  reason: string;
}

/**
 * core.FidelityResult. Called with no images, needs lists the files to
 * read (comps and capture blobs) and report is absent; called with them,
 * report is the gate report and sides and unpaired say what was scored.
 */
export interface FidelityResult {
  needs?: string[];
  pass: string;
  report?: GateReport;
  sides: FidelitySide[];
  unpaired: FidelityUnpaired[];
}

/** core.RuleInfo: one lint rule, as `gantry rules --json` describes it. */
export interface RuleInfo {
  id: string;
  rung: Rung;
  kind: string;
  default: Severity;
  summary: string;
  docs: string;
  /**
   * True for a finding the CLI reports itself while reading --base
   * (base-empty, base-unavailable): no lint rule runs for it. Absent otherwise.
   */
  cli?: boolean;
}

/**
 * core.Ref: one reference in a text, an @kind:id reference or a bare
 * defect ID (kind "defect"). state is what follows a "~" (a Starboard
 * screen state), or "". fragment is what follows a "#", or "". offset
 * and length are UTF-16 code units, as a JavaScript string (and an editor)
 * counts them: the reference is text.slice(offset, offset + length).
 */
export interface Ref {
  kind: RefKind;
  id: string;
  state: string;
  fragment: string;
  offset: number;
  length: number;
}

/** The record kinds a reference can name. */
export type RefKind = "ruling" | "defect" | "pass" | "evidence" | "screen" | "widget" | "component" | "token" | "figma" | "penpot";

/**
 * core.Symbol: one test declared in a test file. name is the symbol an
 * assertion or a defect owe names it by, fully scoped (T.testX, or
 * "suite › test"); line is the 0-based line its name is on.
 */
export interface TestSymbol {
  name: string;
  /** The test's own name, without its scope: exact where name cannot be split. */
  bare: string;
  line: number;
}

/** One tool the agent chat panel offers a model (internal/mcp AgentTool): the MCP server's own. */
export interface AgentTool {
  name: string;
  title: string;
  description: string;
  /** The JSON Schema of the tool's arguments. */
  inputSchema: Record<string, unknown>;
  /** The tool changes files; its changes are proposals the user applies. */
  writes: boolean;
}

/** What the panel tells a model: the server's instructions, the fence rule and the tools. */
export interface AgentCatalog {
  instructions: string;
  fenceRule: string;
  tools: AgentTool[];
}

/** One item of an MCP tool result: text, or an image as base64 data. */
export interface AgentContent {
  type: "text" | "image";
  text?: string;
  data?: string;
  mimeType?: string;
}

/**
 * One tool call run on the files the page holds: the MCP result the model
 * sees and the files the call would change (null: removed). Nothing is
 * written; the panel shows the changes for the user to apply.
 */
export interface AgentResult {
  content: AgentContent[];
  isError: boolean;
  changes: Record<string, string | null>;
  /** The edits the call made, in order: the app applies the changes by replaying them through its own edit. */
  ops?: EditOp[];
  /** The call's audit line, as the MCP server logs one. */
  audit?: string;
}
