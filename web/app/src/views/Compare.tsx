// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The evidence studio resolves its frame pair from the Compare URL:
// a=<frame>&b=<frame>, or label=<stem>&passes=<p1>,<p2> for one label in two
// passes. The two selects choose frames by ID and write a= and b= back to
// the address. A frame not pulled is the same placeholder the evidence strip
// shows. A query naming nothing real is a message naming the parameter.

import { useEffect, useId, useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";

import { CompScore } from "../components/CompScore.tsx";
import { Placeholder, useShown, where } from "../components/Frame.tsx";
import { FrameChooser } from "../components/FramePicker.tsx";
import { PixelDiff, SplitWipe } from "../components/CompareLayers.tsx";
import { NewDefect } from "../components/NewDefect.tsx";
import { Onion } from "../components/Onion.tsx";
import { TraceComparison, TraceTimings } from "../components/TraceTimings.tsx";
import { Dimensions, SideImage, sizeText } from "../components/Side.tsx";
import type { Sizes } from "../components/Side.tsx";
import { formOf, groupByScreen, pixelDiffBlocked, resolveCompare, screenOf } from "../model/compare.ts";
import { navigate, replaceRoute } from "../router.ts";
import type { Query, Route } from "../router.ts";
import { paneOpen, sidebarOpen } from "../shell.ts";
import { shellHost } from "../shell-adapter.ts";
import { app } from "../store.ts";
import { viewShortcut } from "../view-shortcut.ts";
import "./compare.css";


const MODES = [
  ["side", "Side by side", "s"],
  ["wipe", "Split wipe", "w"],
  ["onion", "Onion skin", "o"],
  ["pixel", "Pixel diff", "x"],
] as const;

/** The frames last compared in the open project, and how, which the Compare view comes back to. */
let lastPair: { host: unknown; query: Query } | null = null;
let lastMode: { host: unknown; mode: Mode } | null = null;

const BACKDROPS = ["Dark", "Mid-gray", "Light"] as const;

type Mode = (typeof MODES)[number][0];

function compatibility(a: FrameRecord, b: FrameRecord, sizes: Sizes) {
  const dimensionA = sizeText(a, sizes);
  const dimensionB = sizeText(b, sizes);
  if (a.platform !== b.platform) return { state: "mismatch", label: "Different platforms" };
  if (a.appearance !== b.appearance) return { state: "mismatch", label: "Different appearance" };
  if (dimensionA === "size unknown" || dimensionB === "size unknown") return { state: "unknown", label: "Frame dimensions unavailable" };
  if (dimensionA !== dimensionB) return { state: "mismatch", label: "Different viewport" };
  return { state: "match", label: `${dimensionA} · ${where(a)} · Match` };
}

function useStudioLayout() {
  useLayoutEffect(() => {
    // The native shell applies its wide-stage defaults without changing the window’s saved pane preferences.
    if (shellHost.studio) return;
    const sidebarWasOpen = sidebarOpen.peek();
    const paneWasOpen = paneOpen.peek();
    sidebarOpen.value = false;
    paneOpen.value = false;
    return () => {
      sidebarOpen.value = sidebarWasOpen;
      paneOpen.value = paneWasOpen;
    };
  }, []);
}

interface Pair {
  a: FrameRecord | null;
  b: FrameRecord | null;
}

/** optionText is a frame in a select, the screen it shows first: that is what tells two apart, and what a narrow select keeps. */
function optionText(f: FrameRecord): string {
  const kind = f.kind === "trace" ? ", trace" : "";
  return `${screenOf(f)}${formOf(f) ? `, ${formOf(f)}` : ""} · ${where(f)}${f.pass ? `, pass ${f.pass}` : ""}${kind}`;
}

function Picker({ model, pair }: { model: Model; pair: Pair }) {
  const [choosing, setChoosing] = useState<"a" | "b" | null>(null);
  const frames = [...model.frames].sort((x, y) => (x.id < y.id ? -1 : x.id > y.id ? 1 : 0));
  const pick = (which: "a" | "b", id: string) => {
    const next = { a: pair.a?.id ?? "", b: pair.b?.id ?? "", [which]: id };
    if (id === "") lastPair = null; // clearing one is asking for another pair
    replaceRoute({ name: "compare", query: next });
  };
  // The other side's screen comes first: a comparison is usually of one screen.
  const select = (which: "a" | "b", label: string, current: FrameRecord | null, other: FrameRecord | null) => (
    <div class="compare__pick">
      <label>
        <span>{label}</span>
        <select value={current?.id ?? ""} title={current ? `${optionText(current)} (${current.id})` : undefined} onChange={(e) => pick(which, e.currentTarget.value)}>
          <option value="">Choose a frame</option>
          {groupByScreen(frames, other ? screenOf(other) : undefined).map((g) => (
            <optgroup key={g.screen} label={other && g.screen === screenOf(other) ? `${g.screen} (same screen)` : g.screen}>
              {g.frames.map((f) => (
                <option key={f.id} value={f.id}>
                  {optionText(f)}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      <button type="button" class="button" disabled={frames.length === 0} onClick={() => setChoosing(which)}>
        Browse…<span class="visually-hidden"> for {label}</span>
      </button>
    </div>
  );
  return (
    <div class="compare__picks">
      {select("a", "Frame A", pair.a, pair.b)}
      <button
        type="button"
        class="button"
        aria-label="Swap frames"
        title="Swap frames"
        disabled={!pair.a || !pair.b}
        onClick={() => {
          if (pair.a && pair.b) replaceRoute({ name: "compare", query: { a: pair.b.id, b: pair.a.id } });
        }}
      >⇄</button>
      {select("b", "Frame B", pair.b, pair.a)}
      {choosing ? (
        <FrameChooser
          title={choosing === "a" ? "Choose frame A" : "Choose frame B"}
          model={model}
          beside={choosing === "a" ? pair.b : pair.a}
          onChoose={(id) => pick(choosing, id)}
          onClose={() => setChoosing(null)}
        />
      ) : null}
    </div>
  );
}


interface SideProps {
  name: string;
  f: FrameRecord;
  model: Model;
  sizes: Sizes;
  report: (id: string, size: string) => void;
  onScroll?: (element: HTMLElement) => void;
}

function Side({ name, f, model, sizes, report, onScroll }: SideProps) {
  const shown = useShown(f, model);
  return (
    <figure class="compare__side">
      <figcaption class="compare__label">
        {name}: <code>{f.id}</code>, {where(f)}
        {f.pass ? `, pass ${f.pass}` : ""}
      </figcaption>
      <div class="compare__box" onScroll={(event) => onScroll?.(event.currentTarget)}>
        {"url" in shown ? <SideImage f={f} shown={shown} class="compare__image" report={report} />
          : shown.reason === "trace" ? <div class="compare__trace"><TraceTimings frame={f} model={model} /></div>
          : <Placeholder f={f} shown={shown} />}
      </div>
      {"url" in shown ? <Dimensions f={f} sizes={sizes} /> : null}
      <CompScore f={f} />
    </figure>
  );
}

export function CompareView({ route }: { route: Route }) {
  const model = app.model.value;
  const modeName = useId();
  const [mode, setModeState] = useState<Mode>(() => (lastMode?.host === app.host.peek() ? lastMode.mode : "side"));
  const setMode = (next: Mode) => {
    lastMode = { host: app.host.peek(), mode: next };
    setModeState(next);
  };
  const [sizes, setSizes] = useState<Sizes>({});
  const [backdrop, setBackdrop] = useState<(typeof BACKDROPS)[number]>("Dark");
  const [zoom, setZoom] = useState(100);
  const [filing, setFiling] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  const flag = useRef<HTMLButtonElement>(null);
  const report = (id: string, size: string) => setSizes((s) => (s[id] === size ? s : { ...s, [id]: size }));
  const resolved = model ? resolveCompare(model, route.name === "compare" ? route.query : undefined) : null;
  const a = resolved?.a;
  const b = resolved?.b;
  // A trace is measurements, not a picture: nothing that compares pixels applies to it.
  const traces = [a, b].filter((f) => f?.kind === "trace").length;
  const match = a && b && traces === 0 ? compatibility(a, b, sizes) : null;
  const known = (f: FrameRecord) => {
    const size = sizeText(f, sizes);
    return size === "size unknown" ? null : size;
  };
  const blocked = a && b && traces === 0 ? pixelDiffBlocked(a, b, { a: known(a), b: known(b) }) : null;
  // Frames that stop matching under Pixel diff (a new pick) fall back to side by side.
  const drawn: Mode = traces > 0 || (mode === "pixel" && blocked !== null) ? "side" : mode;
  useStudioLayout();
  const query = route.name === "compare" ? route.query : undefined;
  useLayoutEffect(() => {
    if (!model || (a && b)) {
      if (a && b) lastPair = { host: app.host.peek(), query: { a: a.id, b: b.id } };
      return;
    }
    // Arriving with no frames named, as the view switcher does, picks up where the comparison was left.
    const last = lastPair;
    if (query && Object.values(query).some(Boolean)) return;
    if (last?.host === app.host.peek() && [last.query["a"], last.query["b"]].every((id) => model.frames.some((f) => f.id === id))) replaceRoute({ name: "compare", query: last.query });
  }, [model, query, a, b]);
  useEffect(() => {
    stage.current?.style.setProperty("--compare-zoom", String(zoom / 100));
  }, [zoom]);
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      const key = viewShortcut(event);
      const selection = MODES.find((choice) => choice[2] === key);
      if (selection && a && b && traces === 0) {
        event.preventDefault();
        if (selection[0] === "pixel" && blocked !== null) return;
        setMode(selection[0]);
      } else if (key === "b") {
        event.preventDefault();
        setBackdrop((current) => BACKDROPS[(BACKDROPS.indexOf(current) + 1) % BACKDROPS.length] ?? "Dark");
      } else if (key === "d" && a && b) {
        event.preventDefault();
        setFiling(true);
      }
    };
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [a, b, blocked, traces]);
  if (!model || !resolved) return null;

  const sync = (source: HTMLElement) => {
    if (zoom === 100) return;
    const peer = Array.from(stage.current?.querySelectorAll<HTMLElement>(".compare__sides .compare__box") ?? []).find((box) => box !== source);
    if (peer) {
      peer.scrollTop = source.scrollTop;
      peer.scrollLeft = source.scrollLeft;
    }
  };
  const openDefect = Boolean(a && b && filing);
  return (
    <main id="main" tabIndex={-1} class="view compare">
      <div class="compare__toolbar">
        <h1>Compare</h1>
        <Picker model={model} pair={resolved} />
        {match ? (
          <span class="compare__compatibility" data-state={match.state} aria-label="Frame compatibility" role="status">
            {match.state === "match" ? "✓" : match.state === "mismatch" ? "⚠" : "?"} {match.label}
          </span>
        ) : null}
        {a && b && traces === 0 ? (
          <fieldset class="compare__modes">
            <legend class="visually-hidden">Comparison mode</legend>
            {MODES.map(([id, label, key]) => (
              <label key={id} title={id === "pixel" && blocked !== null ? blocked : undefined}>
                <input type="radio" name={modeName} aria-keyshortcuts={key.toUpperCase()} checked={drawn === id}
                  disabled={id === "pixel" && blocked !== null} aria-describedby={id === "pixel" && blocked !== null ? `${modeName}-why` : undefined}
                  onChange={() => setMode(id)} />
                <span>{label}</span>
              </label>
            ))}
          </fieldset>
        ) : null}
        {blocked !== null ? <p id={`${modeName}-why`} class="compare__why">{blocked} Choose the same platform, appearance and image size on both sides.</p> : null}
        {traces > 0 ? null : <div class="compare__swatches" role="group" aria-label="Backdrop" aria-keyshortcuts="B">
          <span>Backdrop</span>
          {BACKDROPS.map((name) => (
            <button
              key={name}
              type="button"
              class="compare__swatch"
              data-backdrop={name}
              aria-label={name}
              title={name}
              aria-pressed={backdrop === name}
              onClick={() => setBackdrop(name)}
            />
          ))}
        </div>}
        {drawn === "side" && (a || b) && traces === 0 ? (
          <label class="compare__zoom">
            <span class="visually-hidden">Zoom</span>
            <select value={zoom} onChange={(event) => setZoom(Number(event.currentTarget.value))}>
              <option value={100}>Fit</option>
              <option value={150}>150%</option>
              <option value={200}>200%</option>
              <option value={300}>300%</option>
            </select>
          </label>
        ) : null}
        {a && b ? (
          <button class="button button--primary" ref={flag} type="button" aria-keyshortcuts="D" onClick={() => setFiling(true)}>Flag Discrepancy → Defect</button>
        ) : null}
      </div>
      {resolved.error !== null ? <p class="compare__error" role="alert">{resolved.error}</p> : null}
      {resolved.notes.map((note) => <p key={note} class="view__note compare__ruled">{note}</p>)}
      <div class="compare__stage" ref={stage} data-backdrop={backdrop}>
        {a && b && drawn === "wipe" ? <SplitWipe a={a} b={b} model={model} sizes={sizes} report={report} /> : null}
        {a && b && drawn === "onion" ? <Onion a={a} b={b} model={model} sizes={sizes} report={report} /> : null}
        {a && b && drawn === "pixel" ? <PixelDiff a={a} b={b} model={model} /> : null}
        {a && b && traces === 2 ? <div class="compare__traces"><TraceComparison a={a} b={b} model={model} /></div> : null}
        {a && b && traces === 1 ? (
          <p class="compare__message">One of these is a motion trace and the other a picture, so there is nothing to lay over the other. Choose two traces to compare their timings.</p>
        ) : null}
        {resolved.error === null && !(a && b && traces === 2) && (drawn === "side" || !a || !b) ? (
          <>
            {!a || !b ? (
              <p class="compare__message">
                {model.frames.length === 0
                  ? app.host.value?.kind === "tauri"
                    ? "This project has no frames yet. Open a pass and use Import Captures…, or File → Watch Folder…, then choose two of them here."
                    : "This project has no frames yet. Frames come from a pass's evidence: add screenshots to a pass, then choose two of them here."
                  : a || b
                    ? "Choose the other frame to compare it with."
                    : "Choose two frames to compare."}
              </p>
            ) : null}
            <div class="compare__sides">
              {a ? <Side name="A" f={a} model={model} sizes={sizes} report={report} onScroll={sync} /> : null}
              {b ? <Side name="B" f={b} model={model} sizes={sizes} report={report} onScroll={sync} /> : null}
            </div>
          </>
        ) : null}
      </div>
      {a && b && openDefect ? (
        <NewDefect
          model={model}
          initial={{
            title: `Visual discrepancy between ${a.id} and ${b.id}`,
            frames: [...new Set([a.id, b.id])],
            platforms: [...new Set([a.platform, b.platform])].filter(Boolean),
            apps: [...new Set([a.app, b.app])].filter(Boolean),
          }}
          onDone={(said, filed) => {
            setFiling(false);
            if (filed !== null) navigate({ name: "defects", query: { focus: filed } });
            else {
              if (said) app.notices.value = said;
              requestAnimationFrame(() => flag.current?.focus());
            }
          }}
        />
      ) : null}
    </main>
  );
}
