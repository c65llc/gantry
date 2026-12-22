// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// One ruling: its current answer (the body, as Markdown that cannot run
// anything), the rule on each platform with any per-app override, the
// assertions that hold it, its evidence, its amendments newest first
// (what each replaced, the kind of change, who, which pass, its
// assertions and evidence), the defects that cite it, and the amend form.

import type { ComponentChildren } from "preact";
import { useId } from "preact/hooks";
import type { Amendment, Model, Replaces, Ruling } from "@c65llc/gantry-core";

import { AmendForm } from "../components/AmendForm.tsx";
import { AnswerForm } from "../components/AnswerForm.tsx";
import { EvidenceStrip } from "../components/EvidenceStrip.tsx";
import { Markdown } from "../components/Markdown.tsx";
import { RefChip } from "../components/RefChip.tsx";
import { RefText } from "../components/RefText.tsx";
import { InSidebar } from "../components/Slots.tsx";
import { RulingList } from "./Ledger.tsx";
import { isMissing } from "../model/assertions.ts";
import { refHref } from "../refs.ts";
import { hrefFor } from "../router.ts";
import type { Route } from "../router.ts";
import { app } from "../store.ts";
import "./ruling.css";

function Section({ title, children, class: cls }: { title: string; children: ComponentChildren; class?: string }) {
  const heading = useId();
  return (
    <section class={cls ? `ruling__section ${cls}` : "ruling__section"} aria-labelledby={heading}>
      <h2 id={heading}>{title}</h2>
      {children}
    </section>
  );
}

/** RecordLink is a link to the ruling or pass id, or its ID as code when the project does not hold it. */
function RecordLink({ kind, id, model }: { kind: "ruling" | "pass"; id: string; model: Model }) {
  const href = refHref(kind, id, model);
  return href === null ? <code class="ref-unknown">{id}</code> : <a href={href}>{id}</a>;
}

/** isNA reports whether a cell's rule says the platform does not apply, as lint reads it. */
function isNA(v: string): boolean {
  return v.startsWith("n/a");
}

function Cells({ model, ruling }: { model: Model; ruling: Ruling }) {
  const platforms = [...model.config.platforms, ...Object.keys(ruling.cells).filter((p) => !model.config.platforms.includes(p))];
  return (
    <Section title="Cells">
      <div class="ruling__scroll" role="region" aria-label="Cells table" tabIndex={0}>
        <table class="ruling__table">
          <caption class="visually-hidden">Cells: the rule on each platform, and any per-app override</caption>
          <thead>
            <tr>
              <th scope="col">Platform</th>
              <th scope="col">Rule</th>
              <th scope="col">App overrides</th>
            </tr>
          </thead>
          <tbody>
            {platforms.map((p) => {
              const cell = ruling.cells[p];
              const apps = Object.entries(cell?.apps ?? {}).sort(([a], [b]) => a.localeCompare(b));
              const value = cell?.default ?? "";
              return (
                <tr key={p}>
                  <th scope="row">{p}</th>
                  <td class={isNA(value) ? "ruling__cell ruling__cell--na" : "ruling__cell"}>
                    {value === "" ? <span class="ruling__blank">No rule given</span> : <RefText text={value} model={model} figmaOnly />}
                  </td>
                  <td>
                    {apps.length === 0 ? (
                      <span class="ruling__none">None</span>
                    ) : (
                      <dl class="ruling__overrides">
                        {apps.map(([a, v]) => (
                          <div key={a}>
                            <dt>{a}</dt>
                            <dd><RefText text={v} model={model} figmaOnly /></dd>
                          </div>
                        ))}
                      </dl>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </Section>
  );
}

function Assertions({ ruling, model }: { ruling: Ruling; model: Model }) {
  return (
    <Section title="Assertions">
      {ruling.assertions.length === 0 ? (
        <p class="view__note">No assertion holds this ruling yet.</p>
      ) : (
        <ul class="ruling__assertions">
          {ruling.assertions.map((a, i) => (
            <li key={i}>
              <span class="ruling__tag">{a.kind}</span> <span class="ruling__tag">{a.platform}</span> <code>{a.ref}</code>
              {isMissing(model.config, app.lint.value?.tests, a) ? <> <span class="assertion-missing">Test not found</span></> : null}
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

/** replaced is what an amendment replaces, in words. */
function Replaced({ r, model }: { r: Replaces; model: Model }) {
  if (r.none) return <>nothing (a new rule)</>;
  if (!r.ruling) return <span class="ruling__blank">not said</span>;
  return (
    <>
      <RecordLink kind="ruling" id={r.ruling} model={model} /> as of pass {r.pass}
      {r.section ? <>, section “{r.section}”</> : null}
    </>
  );
}

function AmendmentItem({ a, model }: { a: Amendment; model: Model }) {
  return (
    <li class="amendment">
      <p class="amendment__head">
        <time class="amendment__date" dateTime={a.date}>
          {a.date}
        </time>
        {a.pass ? (
          <span>
            Pass <RecordLink kind="pass" id={a.pass} model={model} />
          </span>
        ) : null}
        {a.by ? <span>By: {a.by}</span> : null}
      </p>
      <p class="amendment__summary">
        <RefText text={a.summary} model={model} />
      </p>
      <p class="amendment__facts">
        <span>
          Replaces: <Replaced r={a.replaces} model={model} />
        </span>
        {a.change ? <span>Change: <RefText text={a.change} model={model} figmaOnly /></span> : null}
      </p>
      {a.assertions.length > 0 ? (
        <p class="amendment__assertions">
          Assertions:{" "}
          {a.assertions.map((x, i) => (
            <code key={i} class="amendment__assertion">
              {x.kind}:{x.platform}:{x.ref}
            </code>
          ))}
        </p>
      ) : null}
      {a.evidence.length > 0 ? (
        <div class="amendment__evidence">
          <span>Evidence:</span>
          <ul class="ref-chips" aria-label="Evidence frames">
            {a.evidence.map((f) => (
              <RefChip key={f} target={`frame:${f}`} model={model} />
            ))}
          </ul>
        </div>
      ) : null}
    </li>
  );
}

/** newestFirst is the amendments by date, newest first; on one date, the later in the file first. */
function newestFirst(as: readonly Amendment[]): Amendment[] {
  return as
    .map((a, i) => ({ a, i }))
    .sort((x, y) => (x.a.date === y.a.date ? y.i - x.i : x.a.date < y.a.date ? 1 : -1))
    .map((x) => x.a);
}

function Timeline({ model, ruling }: { model: Model; ruling: Ruling }) {
  return (
    <Section title="Amendments">
      {ruling.amendments.length === 0 ? (
        <p class="view__note">This ruling has not been amended.</p>
      ) : (
        <ol class="ruling__timeline" aria-label="Amendments, newest first">
          {newestFirst(ruling.amendments).map((a, i) => (
            <AmendmentItem key={`${a.date}-${i}`} a={a} model={model} />
          ))}
        </ol>
      )}
    </Section>
  );
}

function Defects({ model, ruling }: { model: Model; ruling: Ruling }) {
  const cited = new Set([
    ...model.defects.filter((d) => d.rulings.includes(ruling.id)).map((d) => d.id),
    ...(model.citedBy[`ruling:${ruling.id}`] ?? []).filter((r) => r.startsWith("defect:")).map((r) => r.slice("defect:".length)),
  ]);
  const defects = model.defects.filter((d) => cited.has(d.id));
  return (
    <Section title="Defects citing this ruling">
      {defects.length === 0 ? (
        <p class="view__note">No defect cites this ruling.</p>
      ) : (
        <ul class="ref-chips ruling__defects">
          {defects.map((d) => (
            <RefChip key={d.id} target={`defect:${d.id}`} model={model} />
          ))}
        </ul>
      )}
    </Section>
  );
}

export function RulingPanel({ model, ruling }: { model: Model; ruling: Ruling }) {
  const design = [...new Set([...(ruling.design ?? []), ...(ruling.refs ?? []).filter((ref) => ref.startsWith("@figma:"))])];
  return (
    <>
      <p class="ruling__meta">
        <span class="ruling__tag">{ruling.status}</span>
        {ruling.owner ? <span>Owner: {ruling.owner}</span> : null}
        <span>Apps: {ruling.apps.length === 0 ? "all" : ruling.apps.join(", ")}</span>
        {ruling.supersededBy ? (
          <span>
            Superseded by <RecordLink kind="ruling" id={ruling.supersededBy} model={model} />
          </span>
        ) : null}
        {ruling.base ? <span class="ruling__tag">base {ruling.base}</span> : null}
        <code class="ruling__file">{ruling.base ? ruling.source : ruling.file}</code>
      </p>
      {ruling.exempt ? (
        <p class="view__note">
          Not followed {ruling.exempt.platforms.length === 0 ? "here" : `on ${ruling.exempt.platforms.join(", ")}`} (extends.exempt):{" "}
          {ruling.exempt.reason}
        </p>
      ) : null}
      {ruling.base ? (
        <p class="view__note">
          This ruling is base {ruling.base}'s, read from the vendored copy: amend it in the base's repository, then move the
          pin with <code>gantry extends update</code>.
        </p>
      ) : ruling.status === "proposed" ? (
        <AnswerForm key={`answer-${ruling.id}`} model={model} ruling={ruling} />
      ) : (
        <AmendForm key={`amend-${ruling.id}`} model={model} ruling={ruling} />
      )}
      {ruling.body.trim() === "" && ruling.status === "proposed" && !ruling.base ? null : (
        <Section title="Current answer" class="ruling__answer">
          {ruling.body.trim() === "" ? <p class="view__note">The ruling has no body.</p> : <Markdown text={ruling.body} model={model} />}
        </Section>
      )}
      {design.length > 0 ? (
        <Section title="Design references">
          <ul>{design.map((citation) => <li key={citation}><RefText text={citation} model={model} /></li>)}</ul>
        </Section>
      ) : null}
      <Cells model={model} ruling={ruling} />
      <Assertions ruling={ruling} model={model} />
      <EvidenceStrip key={`evidence-${ruling.id}`} model={model} ruling={ruling} />
      <Timeline model={model} ruling={ruling} />
      <Defects model={model} ruling={ruling} />
    </>
  );
}

/** RulingView is the #/ruling/<id> page. */
export function RulingView({ route: r }: { route: Route }) {
  const model = app.model.value;
  const id = r.name === "ruling" ? r.id : "";
  const ruling = model?.rulings.find((x) => x.id === id);
  return (
    <main id="main" tabIndex={-1} class="view ruling">
      {model ? (
        <InSidebar>
          <RulingList model={model} current={id} />
        </InSidebar>
      ) : null}
      <h1>
        {ruling ? (
          <>
            <RefText text={ruling.noun} model={model} figmaOnly /> <code class="ruling__id">{ruling.id}</code>
          </>
        ) : (
          <>
            Ruling <code class="ruling__id">{id}</code>
          </>
        )}
      </h1>
      {model === null ? (
        <p class="view__note">Reading the project…</p>
      ) : ruling === undefined ? (
        <p class="view__note">
          This project has no ruling {id}. <a href={hrefFor({ name: "ledger" })}>Back to the ledger</a>
        </p>
      ) : (
        <RulingPanel model={model} ruling={ruling} />
      )}
    </main>
  );
}
