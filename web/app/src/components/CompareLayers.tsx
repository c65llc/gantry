// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { useEffect, useRef, useState } from "preact/hooks";
import type { Frame, Model } from "@c65llc/gantry-core";

import { Placeholder, useShown, where } from "./Frame.tsx";
import { Dimensions, SideImage } from "./Side.tsx";
import type { SizeProps } from "./Side.tsx";

interface Props extends SizeProps {
  a: Frame;
  b: Frame;
  model: Model;
}

export function SplitWipe({ a, b, model, sizes, report }: Props) {
  const [position, setPosition] = useState(50);
  const box = useRef<HTMLDivElement>(null);
  const shownA = useShown(a, model);
  const shownB = useShown(b, model);
  useEffect(() => {
    box.current?.style.setProperty("--wipe-position", `${position}%`);
  }, [position]);
  return (
    <div class="compare__overlay">
      <div class="compare__box compare__wipe" ref={box}>
        {"url" in shownA ? (
          <SideImage f={a} shown={shownA} class="onion__layer onion__layer--a" report={report} />
        ) : null}
        {"url" in shownB ? (
          <SideImage f={b} shown={shownB} class="onion__layer onion__layer--b" report={report} />
        ) : null}
        <input
          class="compare__curtain"
          type="range"
          min={0}
          max={100}
          value={position}
          aria-label="Split wipe position"
          aria-valuetext={`Frame A on the left ${position}%, Frame B on the right ${100 - position}%`}
          onInput={(event) => setPosition(Number(event.currentTarget.value))}
        />
        <span class="compare__curtain-rule" aria-hidden="true"><span>◀│▶</span></span>
      </div>
      <div class="onion__sides">
        {([["A", a, shownA], ["B", b, shownB]] as const).map(([name, frame, shown]) => (
          <div key={name} class="onion__side">
            <p class="compare__label">
              {name}: <code>{frame.id}</code>, {where(frame)}{frame.pass ? `, pass ${frame.pass}` : ""}
            </p>
            {"url" in shown ? <Dimensions f={frame} sizes={sizes} /> : <Placeholder f={frame} shown={shown} />}
          </div>
        ))}
      </div>
    </div>
  );
}

async function image(url: string): Promise<HTMLImageElement> {
  const decoded = new Image();
  decoded.src = url;
  await decoded.decode();
  return decoded;
}

interface Difference {
  text: string;
  rendered: boolean;
}

function renderDifference(canvas: HTMLCanvasElement, a: HTMLImageElement, b: HTMLImageElement): Difference {
  const width = a.naturalWidth;
  const height = a.naturalHeight;
  if (width !== b.naturalWidth || height !== b.naturalHeight) return { rendered: false, text: "Different viewports. Choose two frames with matching dimensions." };
  const pixels = width * height;
  if (pixels > 16_777_216) return { rendered: false, text: "Pixel diff supports up to 16,777,216 pixels per frame. Choose smaller captures." };
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return { rendered: false, text: "Could not open the comparison canvas. Switch to Split wipe to inspect the frames." };
  context.drawImage(a, 0, 0);
  const before = context.getImageData(0, 0, width, height);
  context.clearRect(0, 0, width, height);
  context.drawImage(b, 0, 0);
  const after = context.getImageData(0, 0, width, height);
  let changed = 0;
  for (let i = 0; i < after.data.length; i += 4) {
    const red = after.data[i] ?? 0;
    const green = after.data[i + 1] ?? 0;
    const blue = after.data[i + 2] ?? 0;
    if (red !== before.data[i] || green !== before.data[i + 1] || blue !== before.data[i + 2] || after.data[i + 3] !== before.data[i + 3]) {
      changed += 1;
      after.data[i] = 245;
      after.data[i + 1] = 85;
      after.data[i + 2] = 91;
      after.data[i + 3] = 255;
    } else {
      const gray = Math.round((red + green + blue) / 3);
      after.data[i] = gray;
      after.data[i + 1] = gray;
      after.data[i + 2] = gray;
      after.data[i + 3] = 128;
    }
  }
  context.putImageData(after, 0, 0);
  return { rendered: true, text: `${changed.toLocaleString()} of ${pixels.toLocaleString()} pixels changed` };
}

export function PixelDiff({ a, b, model }: Pick<Props, "a" | "b" | "model">) {
  const shownA = useShown(a, model);
  const shownB = useShown(b, model);
  const urlA = "url" in shownA ? shownA.url : null;
  const urlB = "url" in shownB ? shownB.url : null;
  const canvas = useRef<HTMLCanvasElement>(null);
  const [result, setResult] = useState<(Difference & { urlA: string; urlB: string }) | null>(null);
  useEffect(() => {
    if (urlA === null || urlB === null) return;
    let live = true;
    void Promise.all([image(urlA), image(urlB)])
      .then(([first, second]) => {
        if (live && canvas.current) setResult({ urlA, urlB, ...renderDifference(canvas.current, first, second) });
      })
      .catch((error: unknown) => {
        if (live) setResult({ urlA, urlB, rendered: false, text: `Could not decode the comparison frames. Reopen the captures and try again. ${String(error)}` });
      });
    return () => {
      live = false;
    };
  }, [urlA, urlB]);
  const current = result && result.urlA === urlA && result.urlB === urlB ? result : null;
  return (
    <div class="compare__overlay">
      <p class="compare__label" role="status" aria-label="Pixel difference">{current?.text ?? "Reading both frames…"}</p>
      <div class="compare__box">
        <canvas ref={canvas} class="compare__pixel-diff" hidden={current?.rendered !== true} aria-label="Changed pixels highlighted in red" />
      </div>
      {"url" in shownA ? null : <Placeholder f={a} shown={shownA} />}
      {"url" in shownB ? null : <Placeholder f={b} shown={shownB} />}
    </div>
  );
}
