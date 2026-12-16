// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A capture's score against its Starboard comp, under its side in Compare:
// the drift and verdict `gantry fidelity` would give, why it could not be
// scored, or nothing for a frame that is no capture of a comp. The editor's
// panel has no fidelity scorer, so it shows nothing there.

import { useEffect, useState } from "preact/hooks";
import type { Frame as FrameRecord } from "@c65llc/gantry-core";

import { getCore } from "../core.ts";
import { compScore, scoreDetail, scoreOnce, scoreText } from "../model/fidelity.ts";
import type { CompScore as Score } from "../model/fidelity.ts";
import { app } from "../store.ts";

type State = { key: string; score: Score } | { key: string; error: string };

export function CompScore({ f }: { f: FrameRecord }) {
  const host = app.host.value;
  const files = app.files.value;
  const [state, setState] = useState<State | null>(null);
  const can = Boolean(f.pass) && host !== null && host.kind !== "vscode";
  const key = `${f.id}\u0000${f.pass}`;
  useEffect(() => {
    if (!can || host === null) return;
    // A late run for another frame or older files must not overwrite this one.
    let live = true;
    scoreOnce({ core: getCore(), host }, files, f.pass).then(
      (result) => live && setState({ key, score: compScore(result, f.id) }),
      (err: unknown) => live && setState({ key, error: err instanceof Error ? err.message : String(err) }),
    );
    return () => {
      live = false;
    };
  }, [can, host, files, key]);
  if (!can) return null;
  if (state === null || state.key !== key) return <p class="compare__score" data-verdict="loading" role="status">Scoring against its comp…</p>;
  if ("error" in state) {
    return (
      <p class="compare__score" data-verdict="error" role="status">
        Could not score this capture against its comp: {state.error} Fix what lint reports, then reopen Compare.
      </p>
    );
  }
  if (state.score === null) return null;
  if ("unpaired" in state.score) {
    return <p class="compare__score" data-verdict="unpaired" role="status">Not scored against a comp: {state.score.unpaired.reason}</p>;
  }
  const side = state.score.side;
  return (
    <p class="compare__score" data-verdict={side.verdict} role="status" title={scoreDetail(side)}>
      {side.verdict === "over" ? "⚠" : "✓"} {scoreText(side)}
      <span class="visually-hidden">. {scoreDetail(side)}</span>
    </p>
  );
}
