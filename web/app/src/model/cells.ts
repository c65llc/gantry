// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What one cell of the ledger's ruling × platform matrix says. The rules
// follow core: a cell is n/a when its default starts with "n/a" (per-app
// overrides do not change the state; overrideCount reports them), a defect is open unless it is closed
// or wontfix (as gantry_ruling_for_platform counts), and a ruling is
// active unless it is superseded or retired (lint's isLive).

import type { Defect, Model, Ruling } from "@c65llc/gantry-core";

import { isMissing } from "./assertions.ts";
import type { KnownTests } from "./assertions.ts";

export type CellState =
  | { kind: "ruled"; value: string }
  | { kind: "na" }
  | { kind: "missing-assertion" }
  | { kind: "test-not-found"; refs: string[] }
  | { kind: "open-defect"; defects: string[] };

/** isActive reports whether a ruling still governs: it is neither superseded nor retired. */
export function isActive(r: Ruling): boolean {
  return r.status !== "superseded" && r.status !== "retired";
}

function isNA(value: string): boolean {
  return value.startsWith("n/a");
}

/**
 * An index of a model, made once per model (models are replaced, never
 * changed): its rulings by ID, and its open defects by the rulings they
 * name, in the model's order. The ledger asks for every ruling on every
 * platform, so scanning the rulings and the defects for each cell would
 * be quadratic in the size of the project.
 */
interface Index {
  rulings: Map<string, Ruling>;
  open: Map<string, Defect[]>;
}

const indexes = new WeakMap<Model, Index>();

function indexFor(m: Model): Index {
  let ix = indexes.get(m);
  if (!ix) {
    const rulings = new Map<string, Ruling>();
    for (const r of m.rulings) if (!rulings.has(r.id)) rulings.set(r.id, r);
    const open = new Map<string, Defect[]>();
    for (const d of m.defects) {
      if (d.status === "closed" || d.status === "wontfix") continue;
      for (const id of new Set(d.rulings)) {
        const list = open.get(id);
        if (list) list.push(d);
        else open.set(id, [d]);
      }
    }
    ix = { rulings, open };
    indexes.set(m, ix);
  }
  return ix;
}

/** openDefects is the IDs of the open defects that name the ruling and the platform (or no platform). */
function openDefects(m: Model, rulingID: string, platform: string): string[] {
  return (indexFor(m).open.get(rulingID) ?? [])
    .filter((d) => d.platforms.length === 0 || d.platforms.includes(platform))
    .map((d) => d.id);
}

/**
 * cellState is the state of ruling rulingID on platform. An open defect
 * wins over everything else. A ruling this model does not hold has no
 * answer on any platform: n/a. With tests, the tests lint found, a cell
 * none of whose assertions names one that exists is test-not-found: nothing
 * holds it, whatever the ruling says.
 */
export function cellState(m: Model, rulingID: string, platform: string, tests?: KnownTests): CellState {
  const ruling = indexFor(m).rulings.get(rulingID);
  if (!ruling) return { kind: "na" };
  const defects = openDefects(m, rulingID, platform);
  if (defects.length > 0) return { kind: "open-defect", defects };
  const cell = ruling.cells[platform];
  const value = cell?.default ?? "";
  if (value === "") return isActive(ruling) ? { kind: "missing-assertion" } : { kind: "na" };
  if (isNA(value)) return { kind: "na" };
  if (!isActive(ruling)) return { kind: "ruled", value };
  // An amendment's assertions hold the ruling too, as lint reads them.
  const assertions = [ruling, ...ruling.amendments].flatMap((r) => r.assertions).filter((a) => a.platform === platform);
  if (assertions.length === 0) return { kind: "missing-assertion" };
  if (assertions.every((a) => isMissing(m.config, tests, a))) return { kind: "test-not-found", refs: assertions.map((a) => a.ref) };
  return { kind: "ruled", value };
}

/** overrideCount is how many per-app overrides the cell of ruling rulingID on platform has. */
export function overrideCount(m: Model, rulingID: string, platform: string): number {
  const cell = indexFor(m).rulings.get(rulingID)?.cells[platform];
  return Object.keys(cell?.apps ?? {}).length;
}

/**
 * applicablePlatforms is the project's platforms, in its order, on which at
 * least one of rulings is not n/a or has an app overriding it: a platform
 * every one of them leaves n/a with no override says nothing in the ledger's
 * matrix, so it is hidden there until asked for.
 */
export function applicablePlatforms(m: Model, rulings: readonly Ruling[]): string[] {
  return m.config.platforms.filter((platform) =>
    rulings.some((r) => cellState(m, r.id, platform).kind !== "na" || overrideCount(m, r.id, platform) > 0),
  );
}

/** naPlatforms is the platforms on which ruling r's rule is n/a with no app overriding it, in the project's order. */
export function naPlatforms(m: Model, r: Ruling): string[] {
  return m.config.platforms.filter((platform) => {
    const cell = r.cells[platform];
    return isNA(cell?.default ?? "") && Object.keys(cell?.apps ?? {}).length === 0;
  });
}
