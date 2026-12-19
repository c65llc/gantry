// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A record's one-line text (a title, a summary, a frame's note) as text,
// with each reference to a record the project holds a link to it; any
// other reference is code. Text is rendered as text, never parsed as HTML.

import { figmaNodeURL } from "@c65llc/gantry-core";
import type { Model } from "@c65llc/gantry-core";

import { inTauri } from "../host/tauri-messages.ts";
import { ExternalLink } from "./ExternalLink.tsx";
import { refHref, splitRefs, suiteReference } from "../refs.ts";
import { hasSuiteRecord, jumpToSuiteRecord } from "../shell-adapter.ts";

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
            void import("../store.ts").then(({ openFigmaNode }) => openFigmaNode(p.ref.id));
          }}>{p.ref.text}</button>;
          return <ExternalLink key={i} href={figma} class="ref-link">{p.ref.text}</ExternalLink>;
        }
        const href = refHref(p.ref.kind, p.ref.id, model);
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
