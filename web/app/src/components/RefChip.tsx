// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A record reference, "<kind>:<id>" as ModelResult.citedBy lists them, as a
// chip: a link to the record when the app has a page for it, its name
// (a ruling's noun, a defect's or pass's title) beside the ID. A reference
// to no record the project holds is marked unresolved, in words as well as
// colour.

import type { Model } from "@c65llc/gantry-core";

import { refHref, suiteReference } from "../refs.ts";
import { hasSuiteRecord, jumpToSuiteRecord } from "../shell-adapter.ts";

interface Props {
  /** "<kind>:<id>", such as "ruling:mobile-tab-bar" or "defect:D-042". */
  target: string;
  model: Model | null;
  /** Whether the chip says what kind of record it is; not where a heading over it does. */
  isKindShown?: boolean;
  /** Why the record is listed here, after its name. */
  note?: string | undefined;
}

/** nameOf is what the record kind:id is called, or "" when it has no name or is not there. */
function nameOf(kind: string, id: string, model: Model | null): string {
  switch (kind) {
    case "ruling":
      return model?.rulings.find((r) => r.id === id)?.noun ?? "";
    case "defect":
      return model?.defects.find((d) => d.id === id)?.title ?? "";
    case "pass":
      return model?.passes.find((p) => p.id === id)?.title ?? "";
    default:
      return "";
  }
}

/** known reports whether the project holds the record kind:id. */
function known(kind: string, id: string, model: Model | null): boolean {
  if (!model) return false;
  switch (kind) {
    case "ruling":
      return model.rulings.some((r) => r.id === id);
    case "defect":
      return model.defects.some((d) => d.id === id);
    case "pass":
      return model.passes.some((p) => p.id === id);
    case "frame":
      return model.frames.some((f) => f.id === id);
    case "primer":
      return model.primers.some((p) => p.platform === id);
    default:
      return false;
  }
}

export function RefChip({ target, model, isKindShown = true, note }: Props) {
  const at = target.indexOf(":");
  const kind = at < 0 ? "" : target.slice(0, at);
  const id = at < 0 ? target : target.slice(at + 1);
  const href = refHref(kind, id, model);
  const name = nameOf(kind, id, model);
  const suite = suiteReference(kind, id);
  const available = suite !== null && hasSuiteRecord(suite.app, suite.kind, suite.id) ? suite : null;
  const resolved = available !== null || known(kind, id, model);
  const body = (
    <>
      {isKindShown ? <><span class="ref-chip__kind">{kind}</span>{" "}</> : null}<span class="ref-chip__id">{id}</span>
      {name ? <span class="ref-chip__name"> {name}</span> : null}
      {note ? <span class="ref-chip__name">, {note}</span> : null}
      {resolved ? null : <span class="ref-chip__missing"> (not in this project)</span>}
    </>
  );
  return (
    <li class="ref-chip">
      {href !== null ? (
        <a class="ref-chip__link" href={href}>
          {body}
        </a>
      ) : available ? (
        <button type="button" class="ref-chip__link ref-link--suite" onClick={() => {
          jumpToSuiteRecord(available.app, available.kind, available.id);
        }}>{body}</button>
      ) : (
        <span class={`ref-chip__link${resolved ? "" : " ref-chip__link--unresolved"}`}>{body}</span>
      )}
    </li>
  );
}
