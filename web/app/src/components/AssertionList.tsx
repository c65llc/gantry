// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A ruling's assertions, each with a button that copies what it names: the
// same list on the ruling's page and in the ledger's Inspector.

import { useState } from "preact/hooks";
import type { Assertion, Model } from "@c65llc/gantry-core";

import { isMissing } from "../model/assertions.ts";
import { platformLabel } from "../platform-label.ts";
import { app } from "../store.ts";
import "./assertion-list.css";

export function AssertionList({ assertions, model }: { assertions: readonly Assertion[]; model: Model }) {
  const [said, setSaid] = useState("");
  return (
    <>
      <ul class="assertion-list">
        {assertions.map((assertion, index) => (
          <li key={index}>
            <span class="assertion-list__what">{assertion.kind} · {platformLabel(assertion.platform)}</span>
            <code>{assertion.ref}</code>
            {isMissing(model.config, app.lint.value?.tests, assertion) ? <span class="assertion-missing">Test not found</span> : null}
            <button type="button" class="button button--small" onClick={() => {
              void navigator.clipboard.writeText(assertion.ref).then(
                () => setSaid(`Copied ${assertion.ref}.`),
                () => setSaid("Could not reach the clipboard: select the name to copy it."),
              );
            }}>Copy<span class="visually-hidden"> {assertion.ref}</span></button>
          </li>
        ))}
      </ul>
      <p class="assertion-list__said" role="status">{said}</p>
    </>
  );
}
