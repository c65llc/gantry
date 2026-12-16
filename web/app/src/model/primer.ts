// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The edit ops behind New Primer Line… and Rename Primer Line…, as `gantry
// new primer-line` and `gantry rename-id primer:<platform>:<id>` take them.

import type { EditOp, Model } from "@c65llc/gantry-core";

/** The fields of a new primer line; empty optional ones are left out. */
export interface PrimerLineFields {
  platform: string;
  id: string;
  wrong: string;
  right: string;
  defect: string;
  reference: string;
  why: string;
}

/** newPrimerLineOp is the new-primer-line op for fields, trimmed; an empty id lets core derive one from wrong. */
export function newPrimerLineOp(fields: PrimerLineFields): EditOp {
  const op: EditOp = { op: "new-primer-line", platform: fields.platform, wrong: fields.wrong.trim(), right: fields.right.trim(), defect: fields.defect };
  for (const key of ["id", "reference", "why"] as const) {
    const value = fields[key].trim();
    if (value !== "") op[key] = value;
  }
  return op;
}

/** renamePrimerLineOp is the rename-primer-line op for a line's address (primer:<platform>:<id>) and its new ID. */
export function renamePrimerLineOp(address: string, newId: string): EditOp | null {
  const [kind, platform, id] = address.split(":");
  if (kind !== "primer" || !platform || !id) return null;
  return { op: "rename-primer-line", platform, id, newId: newId.trim() };
}

/** primerLineAddresses lists every primer line as primer:<platform>:<id>, by platform then file order. */
export function primerLineAddresses(model: Pick<Model, "primers">): string[] {
  return [...model.primers]
    .sort((a, b) => a.platform.localeCompare(b.platform))
    .flatMap((primer) => primer.lines.map((line) => `primer:${primer.platform}:${line.id}`));
}

/**
 * outsideContent is the paths not under the content directory. The desktop
 * app and the editor panel write only under it, so a rename that rewrites a
 * citation in a source file elsewhere cannot be saved there.
 */
export function outsideContent(paths: readonly string[], content: string): string[] {
  const dir = content.replace(/\/+$/, "");
  if (dir === "" || dir === ".") return [];
  return paths.filter((p) => !p.startsWith(`${dir}/`));
}

/** confinesToContent is whether host writes only under the content directory: the desktop app and the editor panel. */
export function confinesToContent(host: { kind: string } | null): boolean {
  return host?.kind === "tauri" || host?.kind === "vscode";
}
