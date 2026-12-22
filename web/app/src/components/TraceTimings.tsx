// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A pulled motion trace's measurements beside what its tokens ask for: a
// table of one trace, a table of two, and the few lines a trace's card has
// room for.

import type { ComponentChildren } from "preact";
import { useEffect, useMemo, useState } from "preact/hooks";
import type { Frame, Model } from "@c65llc/gantry-core";

import { blobPath } from "../model/evidence.ts";
import { compareTraces, isWithin, parseTrace, summarize, timingOf, TIME_TOLERANCE_MS, tokenValues } from "../model/trace.ts";
import type { TokenTiming, TokenValues, Trace } from "../model/trace.ts";
import { app } from "../store.ts";

/** The lines a card shows before it counts the rest. */
const SUMMARY_LINES = 3;

const round = (ms: number) => Math.round(ms * 10) / 10;

/** say is a timing in words: its duration, and its delay when it has one. */
function say(t: TokenTiming): string {
  return `${round(t.duration)} ms${t.delay === 0 ? "" : `, after ${round(t.delay)} ms`}`;
}

/** signed is a difference with its sign, or "no change". */
function signed(ms: number): string {
  const rounded = round(ms);
  return rounded === 0 ? "no change" : `${rounded > 0 ? "+" : "−"}${Math.abs(rounded)} ms`;
}

/** Off is how far a timing is from its token, when that is more than the tolerance. */
function Off({ measured, asked }: { measured: TokenTiming; asked: TokenTiming }) {
  if (isWithin(measured, asked)) return <span class="trace__within">matches</span>;
  const isDuration = Math.abs(measured.duration - asked.duration) > TIME_TOLERANCE_MS;
  return (
    <strong class="trace__drift">
      {isDuration ? `${signed(measured.duration - asked.duration)} off` : `delay ${signed(measured.delay - asked.delay)} off`}
    </strong>
  );
}

/** useTrace reads frame f's trace: "loading", then the trace, or null when the file is not one. */
function useTrace(f: Frame, model: Model): Trace | null | "loading" {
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
  return trace;
}

/** useTokenValues is the project's token values, read again only when its files are. */
function useTokenValues(): TokenValues {
  const files = app.files.value;
  return useMemo(() => tokenValues(files), [files]);
}

/** unread is what to say of a trace there is nothing to tabulate from, or null. */
function unread(trace: Trace | null | "loading"): string | null {
  if (trace === "loading") return "Reading the trace…";
  if (trace === null) return "Gantry could not read this file as a motion trace.";
  if (trace.animations.length > 0) return null;
  return trace.isReduced ? "Nothing moved with reduced motion on, as it asks." : "The trace recorded no animation.";
}

function Tolerance() {
  return <p class="trace__note">A timing matches its token when it is within {TIME_TOLERANCE_MS} ms. <code>gantry motion</code> also checks the curve.</p>;
}

/** Asked is a table's cell for the token: its name, and what it asks for. */
function Asked({ token, asked, children }: { token: string; asked: TokenTiming | null; children?: ComponentChildren }) {
  if (token === "") return <td>No token named</td>;
  return (
    <td>
      <code>{token}</code>
      {asked ? <> {say(asked)} {children}</> : " (value not in this project's files)"}
    </td>
  );
}

export function TraceTimings({ frame: f, model }: { frame: Frame; model: Model }) {
  const trace = useTrace(f, model);
  const values = useTokenValues();
  const why = unread(trace);
  if (why !== null || trace === null || trace === "loading") return <p class="trace__note">{why}</p>;
  return (
    <>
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
            return (
              <tr key={i}>
                <th scope="row">{a.property || "animation"} <code>{a.target}</code></th>
                <td>{say(a)}</td>
                <Asked token={a.token} asked={asked}>{asked ? <Off measured={a} asked={asked} /> : null}</Asked>
              </tr>
            );
          })}
        </tbody>
      </table>
      <Tolerance />
    </>
  );
}

/** TraceComparison is two traces in one table: each animation as either measured it, the change from a to b, and its token. */
export function TraceComparison({ a, b, model }: { a: Frame; b: Frame; model: Model }) {
  const first = useTrace(a, model);
  const second = useTrace(b, model);
  const values = useTokenValues();
  if (first === "loading" || second === "loading") return <p class="trace__note">Reading both traces…</p>;
  if (first === null || second === null) {
    return <p class="trace__note">Gantry could not read <code>{first === null ? a.id : b.id}</code> as a motion trace, so there is nothing to compare it with.</p>;
  }
  const rows = compareTraces(first, second);
  if (rows.length === 0) return <p class="trace__note">Neither trace recorded an animation.</p>;
  const side = (name: string, f: Frame) => (
    <th scope="col">
      {name}{f.pass ? `, pass ${f.pass}` : ""}
      <code class="trace__frame">{f.id}</code>
    </th>
  );
  return (
    <>
      <div class="trace__scroll" role="region" aria-label="Timings of both traces" tabIndex={0}>
        <table class="trace">
          <caption class="visually-hidden">Measured timings of {a.id} and {b.id}, the change between them, and what each token asks for</caption>
          <thead>
            <tr>
              <th scope="col">Animation</th>
              {side("A", a)}
              {side("B", b)}
              <th scope="col">Change</th>
              <th scope="col">Token</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row, i) => {
              const asked = row.token === "" ? null : timingOf(values, row.token, second.isReduced);
              const cell = (t: TokenTiming | null, isReduced: boolean) => {
                const own = row.token === "" ? null : timingOf(values, row.token, isReduced);
                return <td>{t === null ? "Not recorded" : <>{say(t)} {own ? <Off measured={t} asked={own} /> : null}</>}</td>;
              };
              const changed = row.a && row.b ? round(row.b.duration - row.a.duration) : null;
              const delayed = row.a && row.b ? round(row.b.delay - row.a.delay) : null;
              return (
                <tr key={i}>
                  <th scope="row">{row.property || "animation"} <code>{row.target}</code></th>
                  {cell(row.a, first.isReduced)}
                  {cell(row.b, second.isReduced)}
                  <td>
                    {changed === null ? "Only in one" : signed(changed)}
                    {delayed === null || delayed === 0 ? "" : `, delay ${signed(delayed)}`}
                  </td>
                  <Asked token={row.token} asked={asked} />
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {first.isReduced === second.isReduced ? null : (
        <p class="trace__note">One trace was recorded with reduced motion on and the other without, so they are held to different values. The token column is what B asks for.</p>
      )}
      <Tolerance />
    </>
  );
}

/** TraceSummary is what a trace's card says of it: each token's measured time, and whether that matches. It sits inside a button. */
export function TraceSummary({ frame: f, model }: { frame: Frame; model: Model }) {
  const trace = useTrace(f, model);
  const values = useTokenValues();
  const why = unread(trace);
  if (why !== null || trace === null || trace === "loading") return <span class="frame__state">{why}</span>;
  const lines = summarize(trace, values);
  return (
    <>
      <span class="frame__state">Motion trace{trace.isReduced ? ", reduced motion" : ""}</span>
      {lines.slice(0, SUMMARY_LINES).map((line, i) => (
        <span key={i} class="trace__line">
          <code>{line.token || "no token"}</code> {say(line.measured)}
          {line.asked ? <> <Off measured={line.measured} asked={line.asked} /></> : null}
        </span>
      ))}
      {lines.length > SUMMARY_LINES ? <span class="frame__size">and {lines.length - SUMMARY_LINES} more</span> : null}
    </>
  );
}
