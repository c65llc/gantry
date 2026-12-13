// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { useId } from "preact/hooks";
import type { CellUpdate, ModelConfig, Ruling } from "@c65llc/gantry-core";
import type { AmendDraft } from "../model/amend.ts";

type ContentDraft = Pick<AmendDraft, "body" | "cells">;

/** Native controls for the current answer, platform defaults and explicit app inheritance. */
export function RulingContentFields({ config, ruling, value, onChange }: {
  config: Pick<ModelConfig, "platforms" | "apps">;
  ruling: Ruling;
  value: ContentDraft;
  onChange(value: ContentDraft): void;
}) {
  const prefix = useId();
  const cell = (platform: string) => Object.hasOwn(ruling.cells, platform) ? ruling.cells[platform] : undefined;
  const patch = (platform: string): CellUpdate => value.cells && Object.hasOwn(value.cells, platform) ? value.cells[platform] ?? {} : {};
  const update = (platform: string, change: CellUpdate) => onChange({ ...value, cells: { ...value.cells, [platform]: { ...patch(platform), ...change } } });
  return <fieldset class="amend__evidence">
    <legend>Current ruling content</legend>
    <div class="amend__field">
      <label for={`${prefix}-body`}>Current answer (Markdown)</label>
      <textarea id={`${prefix}-body`} rows={10} value={value.body ?? ruling.body} onInput={(event) => onChange({ ...value, body: event.currentTarget.value })} />
    </div>
    {config.platforms.map((platform, index) => {
      const original = cell(platform);
      const draft = patch(platform);
      const defaultValue = draft.default ?? original?.default ?? "";
      const apps = [...new Set([...config.apps, ...Object.keys(original?.apps ?? {})])];
      return <fieldset class="amend__evidence" key={platform}>
        <legend>{platform}</legend>
        <div class="amend__field">
          <label for={`${prefix}-${index}-default`}>{platform} default</label>
          <textarea id={`${prefix}-${index}-default`} rows={3} value={defaultValue} onInput={(event) => update(platform, { default: event.currentTarget.value })} />
        </div>
        {apps.map((application, appIndex) => {
          const configured = config.apps.includes(application);
          const previous = original && Object.hasOwn(original.apps, application) ? original.apps[application] : undefined;
          const answer = draft.apps && Object.hasOwn(draft.apps, application) ? draft.apps[application] : previous;
          const inherits = answer === undefined || answer === null;
          const id = `${prefix}-${index}-${appIndex}`;
          const assign = (next: string | null) => update(platform, { apps: { ...draft.apps, [application]: next } });
          return <div class="amend__field" key={application}>
            <label class="amend__check">
              <input type="checkbox" checked={inherits} disabled={!configured && inherits} onChange={(event) => assign(event.currentTarget.checked ? null : defaultValue)} />
              {`${platform} / ${application}: use platform default`}
            </label>
            <label for={id}>{platform} / {application} override</label>
            <textarea id={id} rows={3} disabled={inherits || !configured} value={inherits ? defaultValue : answer ?? ""} onInput={(event) => assign(event.currentTarget.value)} />
            {!configured ? <p class="amend__hint">This app is no longer configured. Reset its override to use the platform default.</p> : null}
          </div>;
        })}
      </fieldset>;
    })}
  </fieldset>;
}
