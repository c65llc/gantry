// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A pulled motion trace's measurements, each beside what its token asks for.

import { useEffect, useState } from "preact/hooks";
import type { Frame, Model } from "@c65llc/gantry-core";

import { blobPath } from "../model/evidence.ts";
import { parseTrace, timingOf, tokenValues } from "../model/trace.ts";
import type { Trace } from "../model/trace.ts";
import { app } from "../store.ts";

const round = (ms: number) => Math.round(ms * 10) / 10;

export function TraceTimings({ frame: f, model }: { frame: Frame; model: Model }) {
  const [trace, setTrace] = useState<Trace | null | "loading">("loading");
  const host = app.host.value;
  const reads = app.reads.value;
  const { content } = model.config;
  useEffect(() => {
    let live = true;
    setTrace("loading");
    void (async () => {
      const blob = await host?.readBlob(blobPath(content, f));
      return blob ? parseTrace(await blob.text()) : null;
    })().then(
      (t) => {
        if (live) setTrace(t);
      },
      () => {
        if (live) setTrace(null);
      },
    );
    return () => {
      live = false;
    };
  }, [host, reads, content, f.sha256]);
  if (trace === "loading") return <p class="trace__note">Reading the trace…</p>;
  if (trace === null) return <p class="trace__note">Gantry could not read this file as a motion trace.</p>;
  if (trace.animations.length === 0) {
    return <p class="trace__note">{trace.isReduced ? "Nothing moved with reduced motion on, as it asks." : "The trace recorded no animation."}</p>;
  }
  const values = tokenValues(app.files.value);
  return (
    <table class="trace">
      <caption class="visually-hidden">Measured timings of {f.id}, and what each token asks for</caption>
      <thead>
        <tr>
          <th scope="col">Animation</th>
          <th scope="col">Measured</th>
          <th scope="col">Token</th>
        </tr>
      </thead>
      <tbody>
        {trace.animations.map((a, i) => {
          const asked = a.token === "" ? null : timingOf(values, a.token, trace.isReduced);
          const say = (t: { duration: number; delay: number }) => `${round(t.duration)} ms${t.delay === 0 ? "" : `, after ${round(t.delay)} ms`}`;
          const drift = asked ? round(a.duration - asked.duration) : 0;
          return (
            <tr key={i}>
              <th scope="row">{a.property || "animation"} <code>{a.target}</code></th>
              <td>{say(a)}</td>
              <td>
                {a.token === "" ? "No token named" : <code>{a.token}</code>}
                {a.token === "" ? null : asked ? ` ${say(asked)}` : " (value not in this project's files)"}
                {drift === 0 ? null : <strong class="trace__drift"> {drift > 0 ? "+" : "−"}{Math.abs(drift)} ms</strong>}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
