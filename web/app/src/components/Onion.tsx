// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// An onion skin: frame B over frame A, in one box, with a slider for how
// much of B shows (0 is A alone, 100 is B alone). The slider is a native
// range input, so the arrow keys move it by 1 and PageUp / PageDown by 10.
// B's opacity is set on the element (the CSSOM, which the CSP allows), not
// in markup. A side that is not an image is its placeholder, in place of
// the layer, so the other can still be read.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";

import { Placeholder, useShown, where } from "./Frame.tsx";
import type { Shown } from "./Frame.tsx";
import { Dimensions, SideImage } from "./Side.tsx";
import type { SizeProps } from "./Side.tsx";

interface Props extends SizeProps {
  a: FrameRecord;
  b: FrameRecord;
  model: Model;
}

function Layer({ f, shown, layer, opacity, report }: { f: FrameRecord; shown: Shown; layer: "a" | "b"; opacity?: number; report: SizeProps["report"] }) {
  const el = useRef<HTMLImageElement>(null);
  useEffect(() => {
    if (el.current && opacity !== undefined) el.current.style.setProperty("opacity", String(opacity / 100));
  }, [opacity, shown]);
  return "url" in shown ? <SideImage f={f} shown={shown} class={`onion__layer onion__layer--${layer}`} report={report} imgRef={el} /> : null;
}

export function Onion({ a, b, model, sizes, report }: Props) {
  const sliderId = useId();
  const [mix, setMix] = useState(50);
  const shownA = useShown(a, model);
  const shownB = useShown(b, model);
  return (
    <div class="onion">
      <div class="onion__control">
        <label for={sliderId}>Opacity of B over A</label>
        <input
          id={sliderId}
          class="onion__slider"
          type="range"
          min={0}
          max={100}
          step={1}
          value={mix}
          aria-valuetext={`${mix}% of B over A`}
          onInput={(e) => setMix(Number(e.currentTarget.value))}
        />
        <output class="onion__value" for={sliderId}>
          {mix}%
        </output>
      </div>
      <div class="compare__box onion__box">
        <Layer f={a} shown={shownA} layer="a" report={report} />
        <Layer f={b} shown={shownB} layer="b" opacity={mix} report={report} />
      </div>
      <div class="onion__sides">
        {([
          ["A", a, shownA],
          ["B", b, shownB],
        ] as const).map(([name, f, shown]) => (
          <div key={name} class="onion__side">
            <p class="compare__label">
              {name}: <code>{f.id}</code>, {where(f)}
            </p>
            {"url" in shown ? <Dimensions f={f} sizes={sizes} /> : <Placeholder f={f} shown={shown} />}
          </div>
        ))}
      </div>
    </div>
  );
}
