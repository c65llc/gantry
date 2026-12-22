// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Plain words for Gantry's own vocabulary, shown beside the term so a
// reader does not need the concepts guide open. The wording follows
// docs/concepts/defects-and-owes.md and docs/rules/unknown-owner.md.

/** What each defect class means, keyed by the class name gantry.yaml lists. */
export const DEFECT_CLASS_MEANINGS: Readonly<Record<string, string>> = {
  unruled: "No ruling covers the pattern",
  unread: "A ruling answers it, and the change did not follow it",
  mistranslated: "The ruling is right, and one platform's port got it wrong",
  contested: "The ruling itself is disputed",
  unwired: "The ruling holds, but nothing enforces it",
  unseen: "Nobody looked at the screen",
  residue: "Something an earlier ruling retired is still shipping",
  motion: "An animation plays off its Airframe transition token",
  interaction: "An interaction does something other than its screen says",
};

/** Who decides when the answer changes, keyed by a ruling's owner. */
export const OWNER_MEANINGS: Readonly<Record<string, string>> = {
  os: "The operating system decides",
  system: "The design system decides",
  split: "Split between the operating system and the design system",
};

/** FIELD_MEANINGS is the reference profile's ruling fields in plain words; a project may name others. */
export const FIELD_MEANINGS: Readonly<Record<string, string>> = {
  box: "Its height in each density, in points",
  states: "The states it has",
  touch: "The smallest touch target, in points",
  "dark-edge": "How its edge stays visible in dark mode",
  tokens: "The design tokens it uses",
};

/** meaningOf gives the plain words for a term, or undefined for a term a project made up itself. */
export function meaningOf(meanings: Readonly<Record<string, string>>, term: string): string | undefined {
  return Object.hasOwn(meanings, term) ? meanings[term] : undefined;
}
