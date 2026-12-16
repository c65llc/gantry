// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe.

export const SUITE_APPS = { starboard: "Starboard", gantry: "Gantry", airframe: "Airframe" } as const;
export type SuiteApp = keyof typeof SUITE_APPS;

export interface StudioEntry {
  app: SuiteApp | "suite";
  kind: "screen" | "region" | "flow" | "ruling" | "defect" | "pass" | "frame" | "token" | "component" | "action";
  id: string;
  label: string;
  detail?: string;
  run(): void;
}

const SEARCH_GROUPS = {
  "@": ["screen", "region", "flow"],
  "!": ["ruling", "defect", "pass", "frame"],
  "$": ["token", "component"],
  ">": ["action"],
} satisfies Record<string, StudioEntry["kind"][]>;

function match(query: string, text: string): number {
  if (text === query) return 4;
  if (text.startsWith(query)) return 3;
  if (text.includes(query)) return 2;
  let index = 0;
  for (const character of text) {
    if (character === query[index]) index++;
    if (index === query.length) return 1;
  }
  return 0;
}

/** Local app records are the default. Linked records are included after an explicit choice. */
export function entriesForWorkspace(entries: StudioEntry[], app: SuiteApp, includeLinked: boolean): StudioEntry[] {
  return includeLinked ? entries : entries.filter(entry => entry.app === app || entry.app === "suite");
}

/** Search stable identities and labels first, then match words and fuzzy abbreviations. */
export function searchStudio(entries: StudioEntry[], query: string): StudioEntry[] {
  const input = query.toLowerCase().trim();
  const group = SEARCH_GROUPS[input[0] as keyof typeof SEARCH_GROUPS] as StudioEntry["kind"][] | undefined;
  const term = (group ? input.slice(1) : input).trim();
  const ranked = [];
  for (const entry of entries) {
    if (group && !group.includes(entry.kind)) continue;
    const id = entry.id.toLowerCase();
    const label = entry.label.toLowerCase();
    const full = [id, label, entry.detail?.toLowerCase() ?? ""].join(" ");
    const score = term
      ? Math.max(2 * match(term, id), 2 * match(term, label), Number(term.split(/\s+/).every(word => full.includes(word))))
      : 1;
    if (score > 0) ranked.push({ entry, score });
  }
  return ranked.sort((a, b) => b.score - a.score).slice(0, 40).map(({ entry }) => entry);
}

/** Presentation hides automatic chrome and a manual choice is honored within the current view. */
export function displayedInspector(manual: boolean | null, content: boolean, agent: boolean, presenting: boolean): boolean {
  return manual ?? (!presenting && (content || agent));
}

type Chord = Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "shiftKey" | "altKey"> & { code?: string };

export type StudioShortcut = "search" | "presentation" | "sidebar" | "inspector" | "agent" | "problems" | "back" | "forward" | "filter";

/** Returns the workspace chord for the host platform, leaving typing and unrelated shortcuts alone. */
export function shortcutFor(event: Chord, mac: boolean): StudioShortcut | undefined {
  const command = mac ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey;
  const key = event.key.toLowerCase();
  if (!command) return event.altKey && !event.shiftKey && (key === "f" || event.code === "KeyF") ? "filter" : undefined;
  if (event.shiftKey) return !event.altKey && key === "p" ? "presentation" : undefined;
  if (key === "\\" || event.code === "Backslash") return event.altKey ? "inspector" : "sidebar";
  if (event.altKey) return undefined;
  switch (key) {
    case "k":
    case "p": return "search";
    case "i": return "agent";
    case "l": return "problems";
    case "[": return "back";
    case "]": return "forward";
    default: return undefined;
  }
}
