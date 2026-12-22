// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A record's one-line text (a title, a summary, a frame's note) as text,
// with each reference to a record the project holds a link to it; one to
// a sibling's record, or to nothing, opens its card (RefCard.tsx); any
// other reference is code. Text is rendered as text, never parsed as HTML.

import { figmaNodeURL } from "@c65llc/gantry-core";
import type { Model } from "@c65llc/gantry-core";

import { inTauri } from "../host/tauri-messages.ts";
import { ExternalLink } from "./ExternalLink.tsx";
import { openRefCard, refButtonClass, referenceOf } from "../ref-card.ts";
import { refHref, splitRefs, suiteReference } from "../refs.ts";
import { hasSuiteRecord, jumpToSuiteRecord } from "../shell-adapter.ts";
import { openFigmaNode } from "../store.ts";

interface Props {
  text: string;
  model: Model | null;
  figmaOnly?: boolean;
}

export function RefText({ text, model, figmaOnly = false }: Props) {
  return (
    <>
      {splitRefs(text, model?.config.defectPrefix ?? "").map((p, i) => {
        if (!("ref" in p)) return p.text;
        if (figmaOnly && p.ref.kind !== "figma") return p.ref.text;
        const figma = p.ref.kind === "figma" ? figmaNodeURL(p.ref.id) : null;
        if (figma) {
          if (inTauri()) return <button key={i} type="button" class="ref-link ref-link--external" title="Open Figma node in the browser" onClick={() => {
            void openFigmaNode(p.ref.id);
          }}>{p.ref.text}</button>;
          return <ExternalLink key={i} href={figma} class="ref-link">{p.ref.text}</ExternalLink>;
        }
        const href = refHref(p.ref.kind, p.ref.id, model);
        const reference = referenceOf(p.ref, model);
        if (reference) {
          return (
            <button key={i} type="button" class={refButtonClass(reference)} aria-haspopup="dialog" onClick={(event) => {
              openRefCard(p.ref, reference, event.currentTarget);
            }}>{p.ref.text}{reference.broken ? <span class="ref-link__broken"> (not found)</span> : null}</button>
          );
        }
        const suite = suiteReference(p.ref.kind, p.ref.id, p.ref.fragment);
        if (suite && hasSuiteRecord(suite.app, suite.kind, suite.id)) {
          return (
            <button key={i} type="button" class="ref-link ref-link--suite" onClick={() => {
              jumpToSuiteRecord(suite.app, suite.kind, suite.id);
            }}>{p.ref.text}</button>
          );
        }
        return href === null ? (
          <code key={i} class="ref-unknown">
            {p.ref.text}
          </code>
        ) : (
          <a key={i} class="ref-link" href={href}>
            {p.ref.text}
          </a>
        );
      })}
    </>
  );
}
