// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// One evidence frame. A pulled image is shown from the folder through an
// object URL (app.blobURL); a frame not pulled (an LFS pointer) or with no
// file is a labelled placeholder, with its state, its size and the command
// that pulls it, never a broken image. The caption is its ID,
// platform / appearance, device and note. Activating it opens the frame
// full size in a modal dialog, which Escape or Close shuts, giving focus
// back.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Frame as FrameRecord, Model } from "@c65llc/gantry-core";

import { blobPath, formatBytes, pullHint } from "../model/evidence.ts";
import { platformLabel } from "../platform-label.ts";
import { hrefFor } from "../router.ts";
import { app } from "../store.ts";
import { RefText } from "./RefText.tsx";
import { TraceSummary, TraceTimings } from "./TraceTimings.tsx";

interface Props {
  frame: FrameRecord;
  model: Model;
}

/** where is a frame's platform, as the project names it, and appearance: "iOS / light". */
export function where(f: FrameRecord): string {
  const source = f.source === "figma" ? "Figma design" : platformLabel(f.platform);
  return f.appearance ? `${source} / ${f.appearance}` : source;
}

/** size is a frame's size in words: bytes, and pixels when known. */
export function size(f: FrameRecord): string {
  const px = f.width > 0 && f.height > 0 ? `, ${f.width} × ${f.height}` : "";
  return `${formatBytes(f.bytes)}${px}`;
}

/**
 * What a frame's blob is, for the view: an image URL (or a video's, for a
 * clip, when the caller plays video), or why there is none.
 */
export type Shown =
  | { url: string; video?: true }
  | { reason: "loading" | "pointer" | "missing" | "unreadable" | "not-image" | "bad-sha" | "trace" };

/** The image types a browser shows here: those extForMIME names, video aside. */
const SHOWN_TYPES = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

/** The video types a clip may be, which the frame view plays. */
const VIDEO_TYPES = new Set(["video/webm", "video/mp4"]);

/** pathOf is the frame's blob path, or null when its sha256 is not a hash (blobPath refuses it). */
function pathOf(content: string, f: FrameRecord): string | null {
  try {
    return blobPath(content, f);
  } catch {
    return null;
  }
}

/**
 * useShown reads a pulled image's object URL; the other states need no
 * read. The URL is keyed by the project's read generation (app.reads) as
 * well as the path: every fresh read revokes the URLs handed out before
 * it, so a frame still on screen asks again rather than keep a dead one.
 * So does a change to the blob's own file on disk (app.blobRevs), which
 * forgets only that URL.
 */
export function useShown(f: FrameRecord, model: Model, opts: { video?: boolean } = {}): Shown {
  const isVideo = opts.video === true && f.kind === "clip" && VIDEO_TYPES.has(f.mime);
  const isImage = SHOWN_TYPES.has(f.mime) || isVideo;
  const path = pathOf(model.config.content, f);
  const reads = app.reads.value;
  const rev = path === null ? 0 : (app.blobRevs.value[path] ?? 0);
  const [url, setUrl] = useState<{ path: string; reads: number; rev: number; url: string | null } | null>(null);
  useEffect(() => {
    if (f.state !== "pulled" || !isImage || path === null) return;
    let live = true;
    void app.blobURL(path).then((u) => {
      if (live) setUrl({ path, reads, rev, url: u });
    });
    return () => {
      live = false;
    };
  }, [f.state, isImage, path, reads, rev]);
  if (path === null) return { reason: "bad-sha" };
  if (f.state === "pointer") return { reason: "pointer" };
  if (f.state === "missing") return { reason: "missing" };
  if (f.kind === "trace") return { reason: "trace" };
  if (!isImage) return { reason: "not-image" };
  if (url === null || url.path !== path || url.reads !== reads || url.rev !== rev) return { reason: "loading" };
  if (url.url === null) return { reason: "unreadable" };
  return isVideo ? { url: url.url, video: true } : { url: url.url };
}

const STATE: Record<Exclude<Shown, { url: string }>["reason"], string> = {
  loading: "Reading the image…",
  pointer: "Not pulled: a Git LFS pointer",
  missing: "Missing: no file in the folder",
  unreadable: "Could not read the file from the folder",
  "not-image": "Pulled, but not an image type the browser shows here",
  "bad-sha": "The manifest's sha256 is not a SHA-256 hash, so Gantry does not look for the file",
  trace: "Motion trace",
};

export function Placeholder({ f, shown }: { f: FrameRecord; shown: Exclude<Shown, { url: string }> }) {
  const needsPull = shown.reason === "pointer" || shown.reason === "missing";
  return (
    <div class={`frame__placeholder frame__placeholder--${shown.reason}`}>
      <span class="frame__state">{STATE[shown.reason]}</span>
      <span class="frame__size">
        {size(f)}
        {shown.reason === "not-image" ? ` (${f.mime || "no type"})` : null}
      </span>
      {needsPull ? (
        <span class="frame__hint">
          Run <code>{pullHint(f)}</code>
        </span>
      ) : null}
    </div>
  );
}

function Media({ f, model, shown, full }: { f: FrameRecord; model: Model; shown: Shown; full?: boolean }) {
  if ("url" in shown && shown.video) {
    // Full size it plays with controls, never by itself (a reader who asks
    // for reduced motion chooses to play it); the thumbnail is its first
    // frame, inert, as it sits inside the button that opens it.
    return (
      <video
        class={full ? "frame__image frame__image--full" : "frame__image"}
        src={shown.url}
        aria-label={`Clip ${f.id}, ${where(f)}`}
        preload="metadata"
        muted
        playsInline
        {...(full ? { controls: true, loop: true } : {})}
        {...(f.width > 0 && f.height > 0 ? { width: f.width, height: f.height } : {})}
      />
    );
  }
  if ("url" in shown) {
    return (
      <img
        class={full ? "frame__image frame__image--full" : "frame__image"}
        src={shown.url}
        alt={`Frame ${f.id}, ${where(f)}`}
        {...(f.width > 0 && f.height > 0 ? { width: f.width, height: f.height } : {})}
      />
    );
  }
  if (shown.reason === "trace") {
    return (
      <div class="frame__placeholder frame__placeholder--trace">
        <TraceSummary frame={f} model={model} />
      </div>
    );
  }
  return <Placeholder f={f} shown={shown} />;
}

function Caption({ f, model }: { f: FrameRecord; model: Model }) {
  return (
    <>
      <code class="frame__id">{f.id}</code>
      <span class="frame__where">{where(f)}</span>
      {f.device ? <span class="frame__device">{f.device}</span> : null}
      {f.note ? (
        <span class="frame__note">
          <RefText text={f.note} model={model} />
        </span>
      ) : null}
    </>
  );
}

function FullSize({ f, model, shown, onClose }: { f: FrameRecord; model: Model; shown: Shown; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const title = useId();
  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);
  return (
    <dialog ref={dialog} class="frame-dialog" aria-labelledby={title} onClose={onClose}>
      <div class="frame-dialog__head">
        <h2 id={title} class="frame-dialog__title">
          Frame <code>{f.id}</code>
        </h2>
        <button type="button" class="button button--small" onClick={() => dialog.current?.close()}>
          Close
        </button>
      </div>
      <div class="frame-dialog__media">
        {"reason" in shown && shown.reason === "trace" ? <TraceTimings frame={f} model={model} /> : <Media f={f} model={model} shown={shown} full />}
      </div>
      <dl class="frame-dialog__facts">
        <dt>{f.source === "figma" ? "Source / appearance" : "Platform / appearance"}</dt>
        <dd>{where(f)}</dd>
        {f.source === "figma" && f.figma ? (
          <>
            <dt>Figma node</dt>
            <dd><code>@figma:{f.figma.file}/{f.figma.node}</code></dd>
            <dt>Figma version</dt>
            <dd><code>{f.figma.version}</code></dd>
            {f.figma.scale === undefined ? null : <><dt>Render scale</dt><dd>{f.figma.scale}×</dd></>}
          </>
        ) : null}
        {f.device ? (
          <>
            <dt>Device</dt>
            <dd>{f.device}</dd>
          </>
        ) : null}
        {f.app ? (
          <>
            <dt>App</dt>
            <dd>{f.app}</dd>
          </>
        ) : null}
        {f.pass ? (
          <>
            <dt>Pass</dt>
            <dd>
              <RefText text={`@pass:${f.pass}`} model={model} />
            </dd>
          </>
        ) : null}
        <dt>Size</dt>
        <dd>{size(f)}</dd>
        {f.note ? (
          <>
            <dt>Note</dt>
            <dd>
              <RefText text={f.note} model={model} />
            </dd>
          </>
        ) : null}
        <dt>SHA-256</dt>
        <dd>
          <code class="frame-dialog__sha">{f.sha256}</code>
        </dd>
      </dl>
      <p class="frame-dialog__actions">
        <a class="button button--small" href={hrefFor({ name: "compare", query: { a: f.id } })}>
          Compare
        </a>
      </p>
    </dialog>
  );
}

export function Frame({ frame: f, model }: Props) {
  const shown = useShown(f, model, { video: true });
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  return (
    <figure class="frame">
      <button ref={button} type="button" class="frame__open" onClick={() => setOpen(true)}>
        <span class="visually-hidden">Open {f.id}{f.kind === "trace" ? "" : " full size"}: </span>
        <Media f={f} model={model} shown={shown} />
      </button>
      <figcaption class="frame__caption">
        <Caption f={f} model={model} />
      </figcaption>
      {open ? <FullSize f={f} model={model} shown={shown} onClose={close} /> : null}
    </figure>
  );
}
