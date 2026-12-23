// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The project's lint findings, by severity, as `gantry lint` reports them
// for the same files. A finding in a ruling's or a pass's file is a link
// to it; the rest are plain rows. Beside each, a link opens its rule's
// page on the website (the finding's docs URL) in a new tab. Long lists
// show their first rows until asked for the rest, so a large project's
// findings stay quick.
//
// The history rules compare the project with an earlier version from git,
// which a browser does not have; they are listed by name as skipped, as
// the CLI skips them without --base. The desktop app offers to run them
// with the CLI it carries.

import { useState } from "preact/hooks";
import type { Diagnostic, LintResult, Model, RuleInfo, Severity } from "@c65llc/gantry-core";

import { ExternalLink } from "../components/ExternalLink.tsx";
import { DOWNLOAD_HINT } from "../copy.ts";
import { saveMode } from "../model/amend.ts";
import { hrefFor } from "../router.ts";
import { app, runCli } from "../store.ts";
import "./lint-panel.css";

const FIRST = 50;

const SECTIONS: { severity: Exclude<Severity, "off">; title: string; label: string }[] = [
  { severity: "error", title: "Errors", label: "error" },
  { severity: "warn", title: "Warnings", label: "warning" },
  { severity: "info", title: "Info", label: "info" },
];

function where(d: Diagnostic): string {
  return d.line ? `${d.file}:${d.line}` : d.file;
}

/** targetOf is the page of the record whose file d is in, or null. */
function targetOf(d: Diagnostic, model: Model | null): string | null {
  const ruling = model?.rulings.find((r) => r.file === d.file);
  if (ruling) return hrefFor({ name: "ruling", id: ruling.id });
  const pass = model?.passes.find((p) => p.file === d.file);
  if (pass) return hrefFor({ name: "pass", id: pass.id });
  return null;
}

function Docs({ href, rule }: { href: string; rule: string }) {
  return href.startsWith("https://") ? (
    <ExternalLink class="finding__docs" href={href}>
      Docs<span class="visually-hidden"> for {rule}</span>
    </ExternalLink>
  ) : null;
}

function Finding({ d, label, model }: { d: Diagnostic; label: string; model: Model | null }) {
  const target = targetOf(d, model);
  const body = (
    <>
      <span class={`finding__severity finding__severity--${d.severity}`}>{label}</span>{" "}
      <code class="finding__rule">{d.rule}</code> <span class="finding__message">{d.message}</span>{" "}
      <code class="finding__where">{where(d)}</code>
    </>
  );
  return (
    <li class="finding">
      {target === null ? (
        <div class="finding__row">{body}</div>
      ) : (
        <a class="finding__row finding__row--link" href={target}>
          {body}
        </a>
      )}
      <Docs href={d.docs} rule={d.rule} />
    </li>
  );
}

function Section({ title, label, findings, model }: { title: string; label: string; findings: Diagnostic[]; model: Model | null }) {
  const [all, setAll] = useState(false);
  const id = `lint-${label}`;
  const shown = all ? findings : findings.slice(0, FIRST);
  return (
    <section class="lint-panel__section" aria-labelledby={id}>
      <h2 id={id} class="lint-panel__title">
        {title} ({findings.length})
      </h2>
      <ul class="lint-panel__list">
        {shown.map((d, i) => (
          <Finding key={`${d.file}:${d.line ?? 0}:${d.rule}:${i}`} d={d} label={label} model={model} />
        ))}
      </ul>
      {!all && findings.length > FIRST ? (
        <button type="button" class="link-button lint-panel__more" onClick={() => setAll(true)}>
          Show all {findings.length} {title.toLowerCase()}
        </button>
      ) : null}
    </section>
  );
}

/**
 * historyRules is the rules on the history rung, which need git: the CLI runs them only with --base.
 * The CLI's own --base findings (cli) are not rules that run, so they are never named as skipped.
 */
export function historyRules(rules: readonly RuleInfo[]): RuleInfo[] {
  return rules.filter((r) => r.rung === "history" && !r.cli);
}

/** Gates lists what gantry.yaml's gates check, and the rulings and defects that rely on each: Gantry runs none of them. */
function Gates({ model }: { model: Model }) {
  const gates = Object.entries(model.config.gates).sort(([a], [b]) => a.localeCompare(b));
  if (gates.length === 0) return null;
  return (
    <section class="lint-panel__section" aria-labelledby="lint-gates">
      <h2 id="lint-gates" class="lint-panel__title">Gates</h2>
      <p class="lint-panel__note">What each gate in gantry.yaml checks, and what relies on it. Gantry does not run gates here, so this does not say whether one passes.</p>
      {gates.map(([gate, checks]) => (
        <div key={gate} class="lint-panel__gate">
          <h3><code>{gate}</code></h3>
          {checks.length === 0 ? <p class="lint-panel__note">It lists no checks.</p> : (
            <ul>
              {checks.map((check) => {
                const name = `${gate}#${check}`;
                const rulings = model.rulings.filter((r) => r.assertions.some((a) => a.kind === "gate-check" && a.ref === name));
                const defects = model.defects.filter((d) => d.owes.some((o) => o.gate === name || o.assertion?.ref === name));
                return (
                  <li key={check}>
                    <code>{check}</code>{" "}
                    {rulings.length + defects.length === 0 ? <span class="lint-panel__unused">nothing relies on it</span> : null}
                    {rulings.map((r, i) => <span key={r.id}>{i > 0 ? ", " : null}<a href={hrefFor({ name: "ruling", id: r.id })}>{r.id}</a></span>)}
                    {defects.map((d, i) => <span key={d.id}>{i + rulings.length > 0 ? ", " : null}<a href={hrefFor({ name: "defects", query: { focus: d.id } })}>{d.id}</a></span>)}
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      ))}
    </section>
  );
}

interface Props {
  lint: LintResult | null;
  model: Model | null;
  rules: readonly RuleInfo[] | null;
}

export function LintPanel({ lint, model, rules }: Props) {
  const diagnostics = lint?.diagnostics ?? [];
  const [copyStatus, setCopyStatus] = useState("");
  const skipped = historyRules(rules ?? []);
  // The desktop app carries the CLI and can run these itself (src-tauri/src/cli_run.rs).
  const canRunLintBase = app.host.value?.kind === "tauri";
  const stale = diagnostics.filter((d) => d.rule === "generated-stale").length;
  // An editor's panel writes only through its extension, which generates no pages.
  const canRegenerate = saveMode(app.host.value) !== "none" && app.host.value?.kind !== "vscode";
  const [isWriting, setWriting] = useState(false);
  const [regenerated, setRegenerated] = useState("");
  const regenerate = () => {
    setWriting(true);
    app.tidy("generate").then(
      (outcome) => setRegenerated(outcome === "saved" ? "Pages regenerated." : outcome === "pending" ? `Pages queued for download: ${DOWNLOAD_HINT}` : ""),
      (err: unknown) => setRegenerated(`The pages were not regenerated: ${err instanceof Error ? err.message : String(err)}`),
    ).finally(() => setWriting(false));
  };
  return (
    <div class="lint-panel">
      {stale > 0 && canRegenerate ? (
        <div class="lint-panel__fix">
          <p class="lint-panel__note">
            {stale === 1 ? "A generated page is" : `${stale} generated pages are`} out of date with the records they are written from.
          </p>
          <button type="button" class="button button--small" disabled={isWriting} onClick={regenerate}>Regenerate pages</button>
        </div>
      ) : null}
      <p role="status" class="lint-panel__note">{regenerated}</p>
      {!lint ? (
        <p class="lint-panel__note">Linting…</p>
      ) : diagnostics.length === 0 ? (
        <p class="lint-panel__note">No findings from the checks that ran.</p>
      ) : (
        SECTIONS.map((s) => {
          const findings = diagnostics.filter((d) => d.severity === s.severity);
          return findings.length > 0 ? (
            <Section key={s.severity} title={s.title} label={s.label} findings={findings} model={model} />
          ) : null;
        })
      )}
      {skipped.length > 0 ? (
        <section class="lint-panel__section" aria-labelledby="lint-skipped">
          <h2 id="lint-skipped" class="lint-panel__title">
            Skipped (needs git)
          </h2>
          {canRunLintBase ? (
            <>
              <p class="lint-panel__note">
                These rules compare the project with an earlier version of it from git. Lint Against main runs them
                against the main branch, after asking first.
              </p>
              <button type="button" class="button button--small" onClick={() => void runCli("lint-base")}>
                Lint Against main…
              </button>
            </>
          ) : (
            <>
              <p class="lint-panel__note">
                These rules compare the project with an earlier version of it, which this app cannot read. Run{" "}
                <code>gantry lint --base &lt;ref&gt;</code> in a checkout to run them.
              </p>
              <button type="button" class="button button--small" onClick={() => {
                void navigator.clipboard.writeText("gantry lint --base main").then(
                  () => setCopyStatus("Command copied."),
                  () => setCopyStatus("Clipboard unavailable. Run gantry lint --base main in the project checkout."),
                );
              }}>Copy gantry lint --base main</button>
            </>
          )}
          <p role="status" class="lint-panel__note">{copyStatus}</p>
          <ul class="lint-panel__list">
            {skipped.map((r) => (
              <li key={r.id} class="finding">
                <div class="finding__row">
                  <code class="finding__rule">{r.id}</code> <span class="finding__message">{r.summary}</span>
                </div>
                <Docs href={r.docs} rule={r.id} />
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      {model ? <Gates model={model} /> : null}
    </div>
  );
}

/** LintView is the #/lint page: the open project's lint findings, named Problems as the toolbar names them. */
export function LintView() {
  return (
    <main id="main" tabIndex={-1} class="view">
      <h1>Problems</h1>
      <LintPanel lint={app.lint.value} model={app.model.value} rules={app.rules.value} />
    </main>
  );
}
