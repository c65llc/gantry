// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The pieces the Compare modes share: a frame's image fitted into its box
// (object-fit: contain, centred), and its pixel size in words beneath it.
// The size is read from the decoded image once it loads, so it is what the
// browser shows; before that, and for a frame that never loads, it is the
// manifest's.

import type { Ref } from "preact";
import type { Frame as FrameRecord } from "@c65llc/gantry-core";

import type { Shown } from "./Frame.tsx";

/** What each frame's decoded image measured, by frame ID, as "W × H px". */
export type Sizes = Readonly<Record<string, string>>;

/** The sizes the views carry: what is known, and how SideImage reports one. */
export interface SizeProps {
  sizes: Sizes;
  report: (id: string, size: string) => void;
}

/** sizeText is a frame's pixel size: measured, else the manifest's, else "size unknown". */
export function sizeText(f: FrameRecord, sizes: Sizes): string {
  const known = sizes[f.id];
  if (known !== undefined) return known;
  return f.width > 0 && f.height > 0 ? `${f.width} × ${f.height} px` : "size unknown";
}

export function Dimensions({ f, sizes }: { f: FrameRecord; sizes: Sizes }) {
  return <p class="compare__dims">{sizeText(f, sizes)}</p>;
}

interface ImageProps {
  f: FrameRecord;
  shown: Extract<Shown, { url: string }>;
  class: string;
  report: SizeProps["report"];
  imgRef?: Ref<HTMLImageElement>;
}

export function SideImage({ f, shown, class: cls, report, imgRef }: ImageProps) {
  return (
    <img
      {...(imgRef ? { ref: imgRef } : {})}
      class={cls}
      src={shown.url}
      alt={`Frame ${f.id}`}
      onLoad={(e) => {
        const img = e.currentTarget;
        if (img.naturalWidth > 0) report(f.id, `${img.naturalWidth} × ${img.naturalHeight} px`);
      }}
    />
  );
}
