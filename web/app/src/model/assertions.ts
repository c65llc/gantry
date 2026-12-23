// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Whether what an assertion names exists: a test of its platform, from the
// names lint indexes (LintResult.tests), or a check a gate in gantry.yaml
// declares. It follows lint's assertion-unresolved, so the ledger, the
// forms and Problems never disagree about a test that is not there.

import type { Assertion, LintResult, ModelConfig } from "@c65llc/gantry-core";

/** The names an assertion on each platform resolves to; undefined while lint has not listed them. */
export type KnownTests = LintResult["tests"];

/** What joins a test to the scope around it, in the languages Gantry reads (internal/symbols). */
const SCOPE_SEPARATORS = [" › ", "::", "."] as const;

/** The most names a field suggests at once: a longer list is one to type into, not to read. */
const MAX_SUGGESTIONS = 50;

/** A platform's names as they are looked up: each one, and a pattern for each title built from a template literal. */
interface NameIndex {
  names: ReadonlySet<string>;
  templates: readonly RegExp[];
}

const indexes = new WeakMap<readonly string[], NameIndex>();

/**
 * templateOf matches the titles a test written in a loop runs under: each
 * ${…} of its title stands for some text, so `a row in ${scheme}` is also
 * "a row in dark". internal/symbols' Index.Has reads one the same way.
 */
function templateOf(name: string): RegExp | null {
  const parts = name.split(/\$\{[^}]*\}/);
  return parts.length < 2 ? null : new RegExp(`^${parts.map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join(".+")}$`);
}

function indexOf(names: readonly string[]): NameIndex {
  let index = indexes.get(names);
  if (!index) indexes.set(names, (index = { names: new Set(names), templates: names.map(templateOf).filter((t) => t !== null) }));
  return index;
}

/** gateChecks is every check a gate declares, as a gate-check assertion names it: <gate>#<check>. */
export function gateChecks(config: Pick<ModelConfig, "gates">): string[] {
  return Object.entries(config.gates)
    .flatMap(([gate, checks]) => checks.map((check) => `${gate}#${check}`))
    .sort();
}

/**
 * isMissing reports whether what assertion a names does not exist. It is
 * false while that is not known: before the first lint, and in a base,
 * whose tests are those of the apps that extend it.
 */
export function isMissing(config: Pick<ModelConfig, "gates">, tests: KnownTests, a: Assertion): boolean {
  if (tests === undefined || Object.keys(tests).length === 0) return false;
  if (a.kind === "gate-check") return !gateChecks(config).includes(a.ref);
  const names = Object.hasOwn(tests, a.platform) ? tests[a.platform] : undefined;
  if (names === undefined) return true;
  const index = indexOf(names);
  return !index.names.has(a.ref) && !index.templates.some((template) => template.test(a.ref));
}

/** parseAssertion reads one kind:platform:symbol line, whose symbol may hold colons; null for a line that is not one. */
export function parseAssertion(line: string): Assertion | null {
  const [kind = "", platform = "", ...symbol] = line.trim().split(":");
  const ref = symbol.join(":").trim();
  return kind === "" || platform === "" || ref === "" ? null : { kind, platform, ref };
}

/**
 * suggestedTests is the names to offer for a test of platform that holds
 * typed, by its scoped name: the bare name of a test in a scope resolves
 * too, but names it less exactly.
 */
export function suggestedTests(tests: KnownTests, platform: string, typed: string): string[] {
  const names = (tests && Object.hasOwn(tests, platform) ? tests[platform] : undefined) ?? [];
  const all = indexOf(names).names;
  const bare = new Set<string>();
  for (const name of names) {
    for (const separator of SCOPE_SEPARATORS) {
      const at = name.lastIndexOf(separator);
      if (at > 0 && all.has(name.slice(at + separator.length))) bare.add(name.slice(at + separator.length));
    }
  }
  const wanted = typed.trim().toLowerCase();
  return names.filter((name) => !bare.has(name) && name.toLowerCase().includes(wanted)).slice(0, MAX_SUGGESTIONS);
}

/** missingWords says what a names that does not exist, and what follows from it; platform is what a's platform is called. */
export function missingWords(a: Assertion, platform = a.platform): string {
  return a.kind === "gate-check"
    ? `gantry.yaml declares no check called ${a.ref}.`
    : `No test in ${platform}'s test files is called ${a.ref}. Until one is, the ledger shows this as “Test not found”.`;
}
