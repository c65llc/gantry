// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The assertions a form adds to a ruling: those the ruling has, those the
// form adds (each can be taken off again), and the picker that builds one.
// The amend and the answer form share it.

import { useId, useState } from "preact/hooks";
import type { Model, Ruling } from "@c65llc/gantry-core";

import { gateChecks, isMissing, missingWords, parseAssertion, suggestedTests } from "../model/assertions.ts";
import { platformLabel } from "../platform-label.ts";
import { app } from "../store.ts";

/**
 * AssertionFields lists what holds ruling, existing assertions first and
 * then the added ones (kind:platform:symbol lines), each of those with a
 * Remove button, and adds one through the picker.
 */
export function AssertionFields({ config, existing, added, onChange }: {
  config: Model["config"];
  existing: Ruling["assertions"];
  added: readonly string[];
  onChange: (added: string[]) => void;
}) {
  const tests = app.lint.value?.tests;
  const missing = <> <span class="assertion-missing">Test not found</span></>;
  const isMissingLine = (line: string) => {
    const assertion = parseAssertion(line);
    return assertion !== null && isMissing(config, tests, assertion);
  };
  return (
    <>
      <p class="amend__hint">An assertion names the test, gate check or function that fails when the product stops following the ruling.</p>
      {existing.length + added.length > 0 ? (
        <ul class="answer__assertions">
          {existing.map((a, i) => (
            <li key={`kept-${i}`}><code>{`${a.kind}:${a.platform}:${a.ref}`}</code>{isMissing(config, tests, a) ? missing : null}</li>
          ))}
          {added.map((line) => (
            <li key={line}>
              <code>{line}</code>{isMissingLine(line) ? missing : null}{" "}
              <span class="amend__hint">Added here</span>{" "}
              <button type="button" class="button button--small" aria-label={`Remove ${line}`} onClick={() => onChange(added.filter((a) => a !== line))}>Remove</button>
            </li>
          ))}
        </ul>
      ) : null}
      <AssertionPicker config={config} onAdd={(line) => onChange([...new Set([...added, line])])} />
    </>
  );
}

/** The assertion kinds Gantry knows (internal/scaffold's assertKinds), offered first in the picker. */
export const ASSERTION_KINDS = ["ui-test", "unit-test", "gate-check", "geometry-fn"] as const;

/**
 * AssertionPicker builds one assertion line from a kind and a platform,
 * picked from the closed lists, and the test's symbol, so an assertion can
 * be added without knowing the kind:platform:symbol form.
 */
export function AssertionPicker({ config, onAdd }: { config: Model["config"]; onAdd: (line: string) => void }) {
  const ids = useId();
  // Core's tests hold a ruling too, though it is no surface with a cell of its own.
  const platforms = config.core ? [...config.platforms, "core"] : config.platforms;
  const [kind, setKind] = useState<string>(ASSERTION_KINDS[0]);
  const [platform, setPlatform] = useState(platforms[0] ?? "");
  const [symbol, setSymbol] = useState("");
  const trimmed = symbol.trim();
  const tests = app.lint.value?.tests;
  const isGate = kind === "gate-check";
  const checks = gateChecks(config);
  const typed = { kind, platform, ref: trimmed };
  const isUnknown = trimmed !== "" && isMissing(config, tests, typed);
  const add = () => {
    if (trimmed === "" || platform === "") return;
    onAdd(`${kind}:${platform}:${trimmed}`);
    setSymbol("");
  };
  return (
    <div class="amend__assertion-picker" role="group" aria-label="Add an assertion">
      <label class="visually-hidden" for={`${ids}-kind`}>Assertion kind</label>
      <select id={`${ids}-kind`} value={kind} onChange={(e) => {
        const next = e.currentTarget.value;
        // A gate's check is no name for a test, nor a test for a check.
        if ((next === "gate-check") !== isGate) setSymbol("");
        setKind(next);
      }}>
        {ASSERTION_KINDS.map((k) => <option key={k} value={k}>{k}</option>)}
      </select>
      <label class="visually-hidden" for={`${ids}-platform`}>Assertion platform</label>
      <select id={`${ids}-platform`} value={platform} onChange={(e) => setPlatform(e.currentTarget.value)}>
        {platforms.map((p) => <option key={p} value={p}>{platformLabel(p)}</option>)}
      </select>
      {isGate && checks.length > 0 ? (
        <>
          <label class="visually-hidden" for={`${ids}-check`}>Gate check</label>
          <select id={`${ids}-check`} value={symbol} onChange={(e) => setSymbol(e.currentTarget.value)}>
            <option value="">Choose a check…</option>
            {checks.map((check) => <option key={check} value={check}>{check}</option>)}
          </select>
        </>
      ) : (
        <>
          {/* A base project declares no gates (the apps that extend it do), so its checks are typed. */}
          <label class="visually-hidden" for={`${ids}-symbol`}>{isGate ? "Gate check" : "Test symbol"}</label>
          <input id={`${ids}-symbol`} type="text" list={`${ids}-tests`} autocomplete="off" placeholder={isGate ? "Gate and check, such as chrome#grey" : "Test symbol, such as TabBarTests.testOrder"} value={symbol}
            aria-describedby={isUnknown ? `${ids}-unknown` : undefined}
            onInput={(e) => setSymbol(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key !== "Enter") return;
              e.preventDefault();
              add();
            }} />
          <datalist id={`${ids}-tests`}>
            {(isGate ? [] : suggestedTests(tests, platform, symbol)).map((name) => <option key={name} value={name} />)}
          </datalist>
        </>
      )}
      <button type="button" class="button button--small" disabled={trimmed === "" || platform === ""} onClick={add}>Add assertion</button>
      <p id={`${ids}-unknown`} class="amend__hint amend__unknown" role="status">{isUnknown ? missingWords(typed, platformLabel(typed.platform)) : null}</p>
    </div>
  );
}
