// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What one cell of the ledger's ruling × platform matrix says. The rules
// follow core: a cell is n/a when its default starts with "n/a" (per-app
// overrides do not change the state; overrideCount reports them), a defect is open unless it is closed
// or wontfix (as gantry_ruling_for_platform counts), and a ruling is
// active unless it is superseded or retired (lint's isLive).

import type { Model, Ruling } from "@c65llc/gantry-core";

export type CellState =
  | { kind: "ruled"; value: string }
  | { kind: "na" }
  | { kind: "missing-assertion" }
  | { kind: "open-defect"; defects: string[] };

/** isActive reports whether a ruling still governs: it is neither superseded nor retired. */
export function isActive(r: Ruling): boolean {
  return r.status !== "superseded" && r.status !== "retired";
}

function isNA(value: string): boolean {
  return value.startsWith("n/a");
}

/** openDefects is the IDs of the open defects that name the ruling and the platform (or no platform). */
function openDefects(m: Model, rulingID: string, platform: string): string[] {
  return m.defects
    .filter(
      (d) =>
        d.status !== "closed" &&
        d.status !== "wontfix" &&
        d.rulings.includes(rulingID) &&
        (d.platforms.length === 0 || d.platforms.includes(platform)),
    )
    .map((d) => d.id);
}

/**
 * cellState is the state of ruling rulingID on platform. An open defect
 * wins over everything else. A ruling this model does not hold has no
 * answer on any platform: n/a.
 */
export function cellState(m: Model, rulingID: string, platform: string): CellState {
  const ruling = m.rulings.find((r) => r.id === rulingID);
  if (!ruling) return { kind: "na" };
  const defects = openDefects(m, rulingID, platform);
  if (defects.length > 0) return { kind: "open-defect", defects };
  const cell = ruling.cells[platform];
  const value = cell?.default ?? "";
  if (value === "") return isActive(ruling) ? { kind: "missing-assertion" } : { kind: "na" };
  if (isNA(value)) return { kind: "na" };
  if (isActive(ruling) && !ruling.assertions.some((a) => a.platform === platform)) return { kind: "missing-assertion" };
  return { kind: "ruled", value };
}

/** overrideCount is how many per-app overrides the cell of ruling rulingID on platform has. */
export function overrideCount(m: Model, rulingID: string, platform: string): number {
  const cell = m.rulings.find((r) => r.id === rulingID)?.cells[platform];
  return Object.keys(cell?.apps ?? {}).length;
}
