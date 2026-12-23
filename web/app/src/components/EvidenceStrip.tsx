// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A ruling's evidence: an appearance × platform grid of the frames of one
// pass, the latest that cites the ruling (evidencePasses). A slider steps
// back through the earlier ones, in date order. Each cell holds that
// pass's frames for the platform and appearance; an appearance the pass
// has no capture in is said in words under the grid.

import type { ComponentChildren } from "preact";
import { useId, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model, Pass, Ruling } from "@c65llc/gantry-core";

import { citesFrame, evidencePasses, framesIn } from "../model/evidence.ts";
import { compareWith } from "../model/compare.ts";
import { hrefFor } from "../router.ts";
import { platformLabel } from "../platform-label.ts";
import { Frame } from "./Frame.tsx";

interface Props {
  model: Model;
  ruling: Ruling;
}

/** union is a's items, then b's not in a. */
function union(a: readonly string[], b: readonly string[]): string[] {
  return [...new Set([...a, ...b])];
}

/** axes is the grid's columns (platforms) and rows (appearances) for a pass and its frames. */
function axes(model: Model, pass: Pass, frames: FrameRecord[]): { platforms: string[]; appearances: string[] } {
  const listed = pass.platforms.length > 0 ? pass.platforms : model.config.platforms;
  const order = (ps: string[]) => {
    const known = model.config.platforms.filter((p) => ps.includes(p));
    return [...known, ...ps.filter((p) => !known.includes(p))];
  };
  const platforms = order(union(listed, frames.map((f) => f.platform)));
  const appearances = union(
    pass.appearances.length > 0 ? pass.appearances : model.config.appearances,
    frames.map((f) => f.appearance),
  );
  return { platforms, appearances: appearances.length > 0 ? appearances : [""] };
}

function passLabel(p: Pass): string {
  return p.date ? `Pass ${p.id}, ${p.date}` : `Pass ${p.id}`;
}

export function EvidenceStrip({ model, ruling }: Props) {
  const heading = useId();
  const sliderId = useId();
  const passes = evidencePasses(model, ruling);
  const [picked, setPicked] = useState<string | null>(null);
  const at = picked === null ? -1 : passes.findIndex((p) => p.id === picked);
  const index = at < 0 ? passes.length - 1 : at;
  const pass = passes[index];
  return (
    <section class="ruling__section strip" aria-labelledby={heading}>
      <h2 id={heading}>Evidence</h2>
      {pass === undefined ? (
        <p class="view__note">No pass cites this ruling yet, so there is no evidence to show.</p>
      ) : (
        <PassGrid
          model={model}
          pass={pass}
          cites={citesFrame(ruling)}
          previous={passes[index - 1]}
          slider={
            passes.length > 1 ? (
              <div class="strip__slider">
                <label for={sliderId}>Pass</label>
                <input
                  id={sliderId}
                  type="range"
                  min={0}
                  max={passes.length - 1}
                  step={1}
                  value={index}
                  aria-valuetext={`${passLabel(pass)} (${index + 1} of ${passes.length})`}
                  onInput={(e) => setPicked(passes[Number(e.currentTarget.value)]?.id ?? null)}
                />
                <span class="strip__pass" aria-hidden="true">
                  {passLabel(pass)}
                  {index === passes.length - 1 ? " (latest)" : ""}
                </span>
              </div>
            ) : null
          }
        />
      )}
    </section>
  );
}

/** A cell folds what the ruling is not about away once there is more of it than this. */
const REST_SHOWN = 3;

function PassGrid({ model, pass, cites, previous, slider }: { model: Model; pass: Pass; cites: (f: FrameRecord) => boolean; previous: Pass | undefined; slider: ComponentChildren }) {
  // What the ruling is about comes first in each cell, then the rest of the pass.
  const all = framesIn(model, pass.id);
  const ordered = [...all.filter(cites), ...all.filter((f) => !cites(f))];
  const frames = ordered.filter((f) => f.source !== "figma");
  const designs = ordered.filter((f) => f.source === "figma");
  const card = (f: FrameRecord) => {
    const query = previous ? compareWith(model, f, previous.id) : null;
    return (
      <li key={f.id}>
        <Frame frame={f} model={model} />
        {query ? (
          <a class="strip__compare" href={hrefFor({ name: "compare", query })}>
            Compare with the previous pass <span class="visually-hidden">({f.id})</span>
          </a>
        ) : null}
      </li>
    );
  };
  const { platforms, appearances } = axes(model, pass, frames);
  const missing = appearances.filter((a) => !frames.some((f) => f.appearance === a));
  return (
    <>
      {slider}
      <div class="strip__scroll" role="region" aria-label={`Frames of pass ${pass.id}`} tabIndex={0}>
        <table class="strip__grid">
          <caption class="strip__caption">
            Evidence from pass <a href={hrefFor({ name: "pass", id: pass.id })}>{pass.id}</a>
            {pass.date ? `, ${pass.date}` : ""}
            {pass.title ? `: ${pass.title}` : ""}
          </caption>
          <thead>
            <tr>
              <td />
              {platforms.map((p) => (
                <th key={p} scope="col">
                  {platformLabel(p)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {appearances.map((a) => (
              <tr key={a}>
                <th scope="row">{a || "No appearance"}</th>
                {platforms.map((p) => {
                  const here = frames.filter((f) => f.platform === p && f.appearance === a);
                  const about = here.filter(cites);
                  const isFolded = about.length > 0 && here.length - about.length > REST_SHOWN;
                  return (
                    <td key={p} class="strip__cell">
                      {here.length === 0 ? (
                        <span class="strip__empty">
                          <span aria-hidden="true">—</span>
                          <span class="visually-hidden">No capture</span>
                        </span>
                      ) : (
                        <>
                          <ul class="strip__frames">{(isFolded ? about : here).map(card)}</ul>
                          {isFolded ? (
                            <details class="strip__rest">
                              <summary>{here.length - about.length} more from this pass that this ruling does not mention</summary>
                              <ul class="strip__frames">{here.filter((f) => !cites(f)).map(card)}</ul>
                            </details>
                          ) : null}
                        </>
                      )}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {designs.length > 0 ? (
        <section aria-label="Figma design evidence" class="strip__design">
          <h3>Figma design</h3>
          <ul class="frame-grid__frames" aria-label="Figma design frames">
            {designs.map(card)}
          </ul>
        </section>
      ) : null}
      {missing.length > 0 ? (
        <ul class="strip__missing">
          {missing.map((a) => (
            <li key={a}>
              Pass {pass.id} has no {a ? `${a} ` : ""}capture.
            </li>
          ))}
        </ul>
      ) : null}
    </>
  );
}
