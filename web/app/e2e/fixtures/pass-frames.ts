// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// examples/reference-slice with a manifest of frames for the pass view's
// specs: pass 037 holds five frames over three platforms, two appearances
// and two apps (one frame of no app); a pass 038, added here, holds one of
// its own, which pass 037's grid must not show. No blob is stored, so each
// frame is a "missing" placeholder: the grid, not the image, is under test.

import type { Files } from "../helpers.ts";
import { referenceSlice } from "./reference-slice.ts";

interface Spec {
  id: string;
  pass: string;
  platform: string;
  appearance: string;
  app?: string;
}

export const FRAMES: Spec[] = [
  { id: "f-ios-light-edit", pass: "037", platform: "ios", appearance: "light", app: "edit" },
  { id: "f-ios-light-tasks", pass: "037", platform: "ios", appearance: "light", app: "tasks" },
  { id: "f-ios-dark-edit", pass: "037", platform: "ios", appearance: "dark", app: "edit" },
  { id: "f-macos-light", pass: "037", platform: "macos", appearance: "light" },
  { id: "f-web-dark-edit", pass: "037", platform: "web", appearance: "dark", app: "edit" },
  { id: "f-later-ios", pass: "038", platform: "ios", appearance: "light", app: "edit" },
];

function manifest(): string {
  const entries = FRAMES.map((f, i) => {
    const sha = String(i + 1).repeat(64).slice(0, 64);
    return (
      `  - id: ${f.id}\n    sha256: "${sha}"\n    bytes: 2048\n    mime: image/png\n    platform: ${f.platform}\n` +
      `    device: Test device\n    appearance: ${f.appearance}\n${f.app ? `    app: ${f.app}\n` : ""}    pass: "${f.pass}"\n`
    );
  });
  return `frames:\n${entries.join("")}`;
}

/** withPassFrames is reference-slice, the manifest above and pass 038. */
export function withPassFrames(): Files {
  return {
    ...referenceSlice(),
    "docs/design/evidence/manifest.yaml": manifest(),
    "docs/design/passes/038-later/pass.md":
      '---\nid: "038"\ntitle: A later look\ndate: 2026-10-01\nstatus: open\napps: [edit]\nplatforms: [ios]\n' +
      "appearances: [light]\nrulings: []\ndefects: []\n---\nWhat came next.\n",
  };
}
