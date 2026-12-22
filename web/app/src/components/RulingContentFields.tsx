// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { useId } from "preact/hooks";
import type { CellUpdate, ModelConfig, Ruling } from "@c65llc/gantry-core";
import type { AmendDraft } from "../model/amend.ts";
import { platformLabel } from "../platform-label.ts";

type ContentDraft = Pick<AmendDraft, "body" | "cells">;

/** Native controls for the current answer, platform defaults and explicit app inheritance. */
export function RulingContentFields({ config, ruling, value, onChange, legend = "Current ruling content" }: {
  config: Pick<ModelConfig, "platforms" | "apps">;
  ruling: Ruling;
  value: ContentDraft;
  onChange(update: (current: ContentDraft) => ContentDraft): void;
  legend?: string;
}) {
  const prefix = useId();
  const cell = (platform: string) => Object.hasOwn(ruling.cells, platform) ? ruling.cells[platform] : undefined;
  const patch = (current: ContentDraft, platform: string): CellUpdate => current.cells && Object.hasOwn(current.cells, platform) ? current.cells[platform] ?? {} : {};
  const update = (platform: string, change: (current: CellUpdate) => CellUpdate) => onChange(current => ({ ...current, cells: { ...current.cells, [platform]: change(patch(current, platform)) } }));
  const answer = (body: string) => onChange(current => ({ ...current, body }));
  const defaultAnswer = (platform: string, text: string) => update(platform, current => ({ ...current, default: text }));
  const appAnswer = (platform: string, application: string, text: string) => update(platform, current => ({ ...current, apps: { ...current.apps, [application]: text } }));
  const inherit = (platform: string, application: string, inherits: boolean) => update(platform, current => ({
    ...current, apps: { ...current.apps, [application]: inherits ? null : current.default ?? cell(platform)?.default ?? "" },
  }));
  return <fieldset class="amend__evidence">
    <legend>{legend}</legend>
    <div class="amend__field">
      <label for={`${prefix}-body`}>Current answer (Markdown)</label>
      <textarea id={`${prefix}-body`} rows={10} value={value.body ?? ruling.body} onInput={(event) => answer(event.currentTarget.value)} />
    </div>
    {config.platforms.map((platform, index) => {
      const original = cell(platform);
      const draft = patch(value, platform);
      const defaultValue = draft.default ?? original?.default ?? "";
      const apps = [...new Set([...config.apps, ...Object.keys(original?.apps ?? {})])];
      return <fieldset class="amend__evidence" key={platform}>
        <legend>{platformLabel(platform)}</legend>
        <div class="amend__field">
          <label for={`${prefix}-${index}-default`}>{platformLabel(platform)} default</label>
          <textarea id={`${prefix}-${index}-default`} rows={3} value={defaultValue} onInput={(event) => defaultAnswer(platform, event.currentTarget.value)} />
        </div>
        {apps.map((application, appIndex) => {
          const configured = config.apps.includes(application);
          const previous = original && Object.hasOwn(original.apps, application) ? original.apps[application] : undefined;
          const answer = draft.apps && Object.hasOwn(draft.apps, application) ? draft.apps[application] : previous;
          const inherits = answer === undefined || answer === null;
          const id = `${prefix}-${index}-${appIndex}`;
          return <div class="amend__field" key={application}>
            <label class="amend__check">
              <input type="checkbox" checked={inherits} disabled={!configured && inherits} onChange={(event) => inherit(platform, application, event.currentTarget.checked)} />
              {`${platformLabel(platform)} / ${application}: use platform default`}
            </label>
            <label for={id}>{platformLabel(platform)} / {application} override</label>
            <textarea id={id} rows={3} disabled={inherits || !configured} value={inherits ? defaultValue : answer ?? ""} onInput={(event) => appAnswer(platform, application, event.currentTarget.value)} />
            {!configured ? <p class="amend__hint">This app is no longer configured. Reset its override to use the platform default.</p> : null}
          </div>;
        })}
      </fieldset>;
    })}
  </fieldset>;
}
