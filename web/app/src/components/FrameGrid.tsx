// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A pass's frames, grouped by platform, then appearance, then app. Each
// frame is the Frame thumbnail (which opens full size) with a button that
// selects it; the selected frame offers "Disagrees with…", and a second one
// selected offers to compare the two. Selecting is a toggle, so another
// press lets go; a third selection replaces the older of the two.

import { useId, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model, Pass } from "@c65llc/gantry-core";

import { groupFrames } from "../model/pass.ts";
import { platformLabel } from "../platform-label.ts";
import { hrefFor } from "../router.ts";
import { Disagrees } from "./Disagrees.tsx";
import { Frame } from "./Frame.tsx";

interface Props {
  model: Model;
  pass: Pass;
  frames: readonly FrameRecord[];
}

export function FrameGrid({ model, pass, frames }: Props) {
  const [selected, setSelected] = useState<readonly string[]>([]);
  const uid = useId();
  const groups = groupFrames(frames, model.config);
  const toggle = (id: string) => setSelected((now) => (now.includes(id) ? now.filter((x) => x !== id) : [...now, id].slice(-2)));
  const [a, b] = selected;
  const hasApps = model.config.apps.length > 0 || frames.some((f) => f.app !== "");
  return (
    <div class="frame-grid">
      {frames.length > 1 ? (
        <p class="frame-grid__hint" role="status">
          {a && b ? (
            <>
              <code>{a}</code> and <code>{b}</code> selected.{" "}
              <a class="button button--small button--primary" href={hrefFor({ name: "compare", query: { a, b } })}>Compare them</a>
            </>
          ) : a ? "Select a second frame to compare the two." : "Select a frame to say which ruling it breaks, or two to compare them."}
        </p>
      ) : null}
      {groups.map((pg) => {
        const groupId = `${uid}-${pg.source === "figma" ? "design" : `platform-${pg.platform}`}`;
        const groupName = pg.source === "figma" ? "Figma design" : platformLabel(pg.platform) || "No platform";
        return (
          <section key={groupId} class="frame-grid__platform" aria-labelledby={groupId}>
            <h3 id={groupId}>{groupName}</h3>
            {pg.appearances.map((ag) => (
              <section
                key={ag.appearance}
                class="frame-grid__appearance"
                aria-labelledby={`${groupId}-${ag.appearance}`}
              >
                <h4 id={`${groupId}-${ag.appearance}`}>{ag.appearance || "No appearance"}</h4>
                {ag.apps.map((g) => (
                  <div key={g.app} class="frame-grid__app">
                    {hasApps ? <h5>{g.app || "No app"}</h5> : null}
                    <ul class="frame-grid__frames" aria-label={`Frames: ${groupName}, ${ag.appearance || "no appearance"}${hasApps ? `, ${g.app || "no app"}` : ""}`}>
                      {g.frames.map((f) => (
                        <li key={f.id} class={selected.includes(f.id) ? "frame-grid__item frame-grid__item--selected" : "frame-grid__item"}>
                          <Frame frame={f} model={model} />
                          <button
                            type="button"
                            class="button button--small frame-grid__select"
                            aria-pressed={selected.includes(f.id)}
                            onClick={() => toggle(f.id)}
                          >
                            {selected.includes(f.id) ? "Selected" : "Select"}
                            <span class="visually-hidden"> {f.id}</span>
                          </button>
                          {selected.length === 1 && a === f.id ? <Disagrees model={model} pass={pass} frame={f} /> : null}
                        </li>
                      ))}
                    </ul>
                  </div>
                ))}
              </section>
            ))}
          </section>
        );
      })}
    </div>
  );
}
