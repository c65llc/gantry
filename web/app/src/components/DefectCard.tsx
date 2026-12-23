// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// One defect on the board: its ID and title, severity and class, where it
// was seen (platforms, apps), the rulings it breaks (each a link when the
// project holds it), why it is wontfix or what it was closed with, and,
// while it is not done, the button that opens its close dialog.

import type { ComponentChildren } from "preact";
import { useId } from "preact/hooks";
import type { Defect, Model } from "@c65llc/gantry-core";

import { DONE, oweOf, summaryOf } from "../model/defects.ts";
import { DEFECT_CLASS_MEANINGS, meaningOf } from "../model/labels.ts";
import { platformLabel } from "../platform-label.ts";
import { refHref } from "../refs.ts";
import { RefText } from "./RefText.tsx";

interface Props {
  defect: Defect;
  model: Model;
  /** This defect is the one the Inspector shows. */
  isSelected: boolean;
  /** Shows this defect in the Inspector. */
  onSelect: (id: string) => void;
  /** Opens the close dialog for this defect; from is the button, for focus to go back to. */
  onClose: (id: string, from: HTMLElement) => void;
}

function Fact({ term, children }: { term: string; children: ComponentChildren }) {
  return (
    <>
      <dt>{term}</dt>
      <dd>{children}</dd>
    </>
  );
}

export function DefectCard({ defect: d, model, isSelected, onSelect, onClose }: Props) {
  const heading = useId();
  const summary = summaryOf(d);
  const owes = d.owes.map((o) => oweOf(o) ?? o.kind);
  return (
    <article class="defect-card" aria-labelledby={heading} data-severity={d.severity} data-done={DONE.has(d.status) ? "" : undefined} data-defect={d.id} data-selected={isSelected ? "" : undefined} tabIndex={-1} onClick={() => onSelect(d.id)}>
      <h3 id={heading} class="defect-card__head">
        <button type="button" class="defect-card__id" aria-pressed={isSelected} title="Show in the Inspector">{d.id}</button> <span class="defect-card__title"><RefText text={d.title} model={model} figmaOnly /></span>
      </h3>
      {summary ? <p class="defect-card__summary"><RefText text={summary} model={model} /></p> : null}
      <dl class="defect-card__facts">
        {d.severity ? <Fact term="Severity"><span class="defect-card__severity">{d.severity}</span></Fact> : null}
        {d.class ? (
          <Fact term="Class">
            {d.class}
            {meaningOf(DEFECT_CLASS_MEANINGS, d.class) ? <span class="defect-card__gloss">: {meaningOf(DEFECT_CLASS_MEANINGS, d.class)}</span> : null}
          </Fact>
        ) : null}
        {d.platforms.length > 0 ? <Fact term="Platforms">{d.platforms.map(platformLabel).join(", ")}</Fact> : null}
        {d.apps.length > 0 ? <Fact term="Apps">{d.apps.join(", ")}</Fact> : null}
        {d.rulings.length > 0 ? (
          <Fact term="Rulings">
            {d.rulings.map((r, i) => {
              const href = refHref("ruling", r, model);
              return (
                <span key={r}>
                  {i > 0 ? ", " : null}
                  {href === null ? <code class="ref-unknown">{r}</code> : <a href={href}>{r}</a>}
                </span>
              );
            })}
          </Fact>
        ) : null}
        {d.frames.length > 0 ? (
          <Fact term="Frames">
            {d.frames.map((f, i) => {
              const href = refHref("frame", f, model);
              const frame = model.frames.find((item) => item.id === f);
              return (
                <span key={f}>
                  {i > 0 ? ", " : null}
                  {href === null ? <code class="ref-unknown">{f}</code> : <a href={href} title="Open in Compare">{f}</a>}
                  {frame?.source === "figma" ? " (Figma design)" : null}
                </span>
              );
            })}
          </Fact>
        ) : null}
        {d.status === "wontfix" && d.wontfixReason ? (
          <Fact term="Why not">
            <RefText text={d.wontfixReason} model={model} />
          </Fact>
        ) : null}
        {owes.length > 0 ? (
          <Fact term={DONE.has(d.status) ? "Closed with" : "Proof so far"}>
            <ul class="defect-card__owes">
              {owes.map((o, i) => (
                <li key={i}>
                  <code>{o}</code>
                </li>
              ))}
            </ul>
          </Fact>
        ) : null}
      </dl>
      {DONE.has(d.status) ? null : (
        <button type="button" class="button button--small" title="Close it with the proof its class asks for" onClick={(e) => onClose(d.id, e.currentTarget)}>
          Close<span class="visually-hidden"> {d.id}</span>
        </button>
      )}
    </article>
  );
}
