// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Picking evidence by what it shows. A frame's ID says little to someone who
// has not learned the project's labels, so the frames are thumbnails grouped
// by screen: the same screen in the other appearance, or on the other
// platform, sits beside the one picked. FramePicker is the group of
// checkboxes the defect and amendment forms use; FrameChooser is the dialog
// Compare opens to choose one.

import type { ComponentChildren } from "preact";
import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";

import { formOf, groupByScreen, matchFrames, screenOf } from "../model/compare.ts";
import { useShown, where } from "./Frame.tsx";
import "./frame-picker.css";

/** Frames drawn before the reader asks for the rest: each thumbnail reads its image from the folder. */
const FIRST = 24;
/** A project with fewer frames than this needs no filter. */
const FILTER_FROM = 9;

const WHY_NOT: Readonly<Record<string, string>> = {
  trace: "Motion trace",
  pointer: "Not pulled",
  missing: "No file",
  loading: "",
};

/** FrameThumb is a frame's picture, small and for the eye only: the text beside it says which frame it is. */
export function FrameThumb({ frame: f, model }: { frame: FrameRecord; model: Model }) {
  const shown = useShown(f, model);
  return (
    <span class="frame-picker__thumb" aria-hidden="true">
      {"url" in shown ? <img src={shown.url} alt="" /> : <span>{WHY_NOT[shown.reason] ?? (f.kind === "clip" ? "Clip" : "No preview")}</span>}
    </span>
  );
}

function Tiles({ frames, first, tile, action }: {
  frames: readonly FrameRecord[];
  first?: string | undefined;
  tile: (f: FrameRecord) => ComponentChildren;
  action?: (screen: string, members: FrameRecord[]) => ComponentChildren;
}) {
  const [search, setSearch] = useState("");
  const [isAll, setAll] = useState(false);
  const found = matchFrames(frames, search);
  // Grouped before the cut, so a screen's captures are never split by it.
  const groups = groupByScreen(found, first);
  let drawn = 0;
  const shown = isAll ? groups : groups.filter((g) => {
    const isIn = drawn < FIRST;
    drawn += g.frames.length;
    return isIn;
  });
  return (
    <>
      {frames.length >= FILTER_FROM ? (
        <label class="frame-picker__filter">
          <span class="visually-hidden">Filter frames</span>
          <input type="search" placeholder="Filter by screen, platform or pass" value={search}
            onInput={(e) => setSearch(e.currentTarget.value)}
            onKeyDown={(e) => {
              // Enter here narrows the list; it does not submit the form around it.
              if (e.key === "Enter") e.preventDefault();
            }} />
        </label>
      ) : null}
      {frames.length === 0 ? <p class="frame-picker__note">This project's manifest has no frames.</p> : null}
      {frames.length > 0 && found.length === 0 ? <p class="frame-picker__note">No frame matches “{search}”.</p> : null}
      {shown.map((g) => (
        <div key={g.screen} class="frame-picker__screen" role="group" aria-label={g.screen}>
          <p class="frame-picker__head">
            <span>{g.screen}</span>
            {action?.(g.screen, g.frames)}
          </p>
          <ul>{g.frames.map((f) => <li key={f.id}>{tile(f)}</li>)}</ul>
        </div>
      ))}
      {shown.length < groups.length ? (
        <button type="button" class="link-button" onClick={() => setAll(true)}>
          Show all {found.length} frames
        </button>
      ) : null}
    </>
  );
}

function Name({ f }: { f: FrameRecord }) {
  return (
    <span class="frame-picker__name">
      <span class="visually-hidden">{screenOf(f)}, </span>
      {where(f)}{formOf(f) ? `, ${formOf(f)}` : ""}
      {f.pass ? `, pass ${f.pass}` : ""} <code>{f.id}</code>
    </span>
  );
}

/** FramePicker is a group of checkboxes for picking any of the project's frames, kept in the order they are picked. */
export function FramePicker({ legend, model, picked, onChange }: {
  legend: string;
  model: Model;
  picked: readonly string[];
  onChange: (next: string[]) => void;
}) {
  return (
    <fieldset class="frame-picker">
      <legend>
        {legend}
        {picked.length > 0 ? ` (${picked.length} picked)` : ""}
      </legend>
      <Tiles
        frames={model.frames}
        action={(screen, members) => {
          const rest = members.filter((f) => !picked.includes(f.id));
          // Offered once one is picked: a defect on a screen is usually on its other captures too.
          return rest.length > 0 && rest.length < members.length ? (
            <button type="button" class="link-button" onClick={() => onChange([...picked, ...rest.map((f) => f.id)])}>
              Pick the other {rest.length} of {screen}
            </button>
          ) : null;
        }}
        tile={(f) => (
          <label class="frame-picker__tile">
            <input
              type="checkbox"
              checked={picked.includes(f.id)}
              onChange={(e) => onChange(e.currentTarget.checked ? [...picked, f.id] : picked.filter((id) => id !== f.id))}
            />
            <FrameThumb frame={f} model={model} />
            <Name f={f} />
          </label>
        )}
      />
    </fieldset>
  );
}

/** FrameChooser is the dialog that chooses one frame; beside is the frame it will be compared with, whose screen comes first. */
export function FrameChooser({ title, model, beside, onChoose, onClose }: {
  title: string;
  model: Model;
  beside: FrameRecord | null;
  onChoose: (id: string) => void;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useId();
  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);
  return (
    <dialog ref={dialog} class="defect-dialog frame-chooser" aria-labelledby={heading} onClose={onClose}>
      <div class="defect-dialog__head frame-chooser__head">
        <h2 id={heading}>{title}</h2>
        <button type="button" class="button" onClick={() => dialog.current?.close()}>Close</button>
      </div>
      <div class="frame-picker">
        <Tiles
          frames={model.frames.filter((f) => f.id !== beside?.id)}
          first={beside ? screenOf(beside) : undefined}
          tile={(f) => (
            <button type="button" class="frame-picker__tile" onClick={() => {
              onChoose(f.id);
              dialog.current?.close();
            }}>
              <FrameThumb frame={f} model={model} />
              <Name f={f} />
            </button>
          )}
        />
      </div>
    </dialog>
  );
}
