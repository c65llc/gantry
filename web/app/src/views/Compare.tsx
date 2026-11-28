// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Compare (#/compare): two frames side by side, or one over the other as an
// onion skin. The pair comes from the query (see model/compare.ts):
// a=<frame>&b=<frame>, or label=<stem>&passes=<p1>,<p2> for one label in two
// passes. The two selects choose frames by ID and write a= and b= back to
// the address. A frame not pulled is the same placeholder the evidence strip
// shows. A query naming nothing real is a message naming the parameter.

import { useId, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";

import { Placeholder, useShown, where } from "../components/Frame.tsx";
import { Onion } from "../components/Onion.tsx";
import { Dimensions, SideImage } from "../components/Side.tsx";
import type { Sizes } from "../components/Side.tsx";
import { resolveCompare } from "../model/compare.ts";
import { replaceRoute } from "../router.ts";
import type { Route } from "../router.ts";
import { app } from "../store.ts";
import "./compare.css";

type Mode = "side" | "onion";

interface Pair {
  a: FrameRecord | null;
  b: FrameRecord | null;
}

function Picker({ model, pair }: { model: Model; pair: Pair }) {
  const frames = [...model.frames].sort((x, y) => (x.id < y.id ? -1 : x.id > y.id ? 1 : 0));
  const pick = (which: "a" | "b", id: string) => {
    const next = { a: pair.a?.id ?? "", b: pair.b?.id ?? "", [which]: id };
    replaceRoute({ name: "compare", query: next });
  };
  const select = (which: "a" | "b", label: string, current: FrameRecord | null) => (
    <label class="compare__pick">
      <span>{label}</span>
      <select value={current?.id ?? ""} onChange={(e) => pick(which, e.currentTarget.value)}>
        <option value="">Choose a frame</option>
        {frames.map((f) => (
          <option key={f.id} value={f.id}>
            {f.id}
          </option>
        ))}
      </select>
    </label>
  );
  return (
    <div class="compare__picks">
      {select("a", "Frame A", pair.a)}
      {select("b", "Frame B", pair.b)}
    </div>
  );
}

function Side({ name, f, model, sizes, report }: { name: string; f: FrameRecord; model: Model; sizes: Sizes; report: (id: string, size: string) => void }) {
  const shown = useShown(f, model);
  return (
    <figure class="compare__side">
      <figcaption class="compare__label">
        {name}: <code>{f.id}</code>, {where(f)}
        {f.pass ? `, pass ${f.pass}` : ""}
      </figcaption>
      <div class="compare__box">
        {"url" in shown ? <SideImage f={f} shown={shown} class="compare__image" report={report} /> : <Placeholder f={f} shown={shown} />}
      </div>
      {"url" in shown ? <Dimensions f={f} sizes={sizes} /> : null}
    </figure>
  );
}

export function CompareView({ route }: { route: Route }) {
  const model = app.model.value;
  const modeName = useId();
  const [mode, setMode] = useState<Mode>("side");
  const [sizes, setSizes] = useState<Sizes>({});
  const report = (id: string, size: string) => setSizes((s) => (s[id] === size ? s : { ...s, [id]: size }));
  if (!model) return null;
  const resolved = resolveCompare(model, route.name === "compare" ? route.query : undefined);
  const { a, b } = resolved;
  return (
    <main id="main" tabIndex={-1} class="view compare">
      <h1>Compare</h1>
      <p class="view__note">Two frames side by side, or one over the other. Choose them here, or open Compare from a frame.</p>
      <Picker model={model} pair={{ a, b }} />
      {resolved.error !== null ? (
        <p class="compare__error" role="alert">
          {resolved.error}
        </p>
      ) : null}
      {resolved.notes.map((n) => (
        <p key={n} class="view__note compare__ruled">
          {n}
        </p>
      ))}
      {a && b ? (
        <>
          <fieldset class="compare__modes">
            <legend>View</legend>
            <label>
              <input type="radio" name={modeName} checked={mode === "side"} onChange={() => setMode("side")} /> Side by side
            </label>
            <label>
              <input type="radio" name={modeName} checked={mode === "onion"} onChange={() => setMode("onion")} /> Onion skin
            </label>
          </fieldset>
          {mode === "side" ? (
            <div class="compare__sides">
              <Side name="A" f={a} model={model} sizes={sizes} report={report} />
              <Side name="B" f={b} model={model} sizes={sizes} report={report} />
            </div>
          ) : (
            <Onion a={a} b={b} model={model} sizes={sizes} report={report} />
          )}
        </>
      ) : resolved.error === null ? (
        <>
          <p class="view__note">{a || b ? "Choose the other frame to compare it with." : "Choose two frames to compare."}</p>
          <div class="compare__sides">
            {a ? <Side name="A" f={a} model={model} sizes={sizes} report={report} /> : null}
            {b ? <Side name="B" f={b} model={model} sizes={sizes} report={report} /> : null}
          </div>
        </>
      ) : null}
    </main>
  );
}
