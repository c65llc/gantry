// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A pass's frames, grouped by platform, then appearance, then app. Each
// frame is the Frame thumbnail (which opens full size) with a button that
// selects it; the selected frame offers "Disagrees with…". Selecting is a
// toggle, so a second press lets go.

import { useId, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model, Pass } from "@c65llc/gantry-core";

import { groupFrames } from "../model/pass.ts";
import { Disagrees } from "./Disagrees.tsx";
import { Frame } from "./Frame.tsx";

interface Props {
  model: Model;
  pass: Pass;
  frames: readonly FrameRecord[];
}

export function FrameGrid({ model, pass, frames }: Props) {
  const [selected, setSelected] = useState<string | null>(null);
  const uid = useId();
  const groups = groupFrames(frames, model.config);
  return (
    <div class="frame-grid">
      {groups.map((pg) => (
        <section key={pg.platform} class="frame-grid__platform" aria-labelledby={`${uid}-${pg.platform}`}>
          <h3 id={`${uid}-${pg.platform}`}>{pg.platform}</h3>
          {pg.appearances.map((ag) => (
            <section
              key={ag.appearance}
              class="frame-grid__appearance"
              aria-labelledby={`${uid}-${pg.platform}-${ag.appearance}`}
            >
              <h4 id={`${uid}-${pg.platform}-${ag.appearance}`}>{ag.appearance || "No appearance"}</h4>
              {ag.apps.map((g) => (
                <div key={g.app} class="frame-grid__app">
                  <h5>{g.app || "No app"}</h5>
                  <ul class="frame-grid__frames" aria-label={`Frames: ${pg.platform}, ${ag.appearance || "no appearance"}, ${g.app || "no app"}`}>
                    {g.frames.map((f) => (
                      <li key={f.id} class={selected === f.id ? "frame-grid__item frame-grid__item--selected" : "frame-grid__item"}>
                        <Frame frame={f} model={model} />
                        <button
                          type="button"
                          class="button button--small frame-grid__select"
                          aria-pressed={selected === f.id}
                          onClick={() => setSelected(selected === f.id ? null : f.id)}
                        >
                          {selected === f.id ? "Selected" : "Select"}
                          <span class="visually-hidden"> {f.id}</span>
                        </button>
                        {selected === f.id ? <Disagrees model={model} pass={pass} frame={f} /> : null}
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </section>
          ))}
        </section>
      ))}
    </div>
  );
}
