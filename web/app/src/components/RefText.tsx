// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A record's one-line text (a title, a summary, a frame's note) as text,
// with each reference to a record the project holds a link to it; any
// other reference is code. Text is rendered as text, never parsed as HTML.

import type { Model } from "@c65llc/gantry-core";

import { refHref, splitRefs } from "../refs.ts";

interface Props {
  text: string;
  model: Model | null;
}

export function RefText({ text, model }: Props) {
  return (
    <>
      {splitRefs(text, model?.config.defectPrefix ?? "").map((p, i) => {
        if (!("ref" in p)) return p.text;
        const href = refHref(p.ref.kind, p.ref.id, model);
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
