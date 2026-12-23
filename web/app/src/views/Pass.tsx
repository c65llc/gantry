// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// One design pass (#/pass/<id>): its front matter, its account (the body, as
// Markdown that cannot run anything), the rulings it looked at and the
// defects it found, and a grid of every frame captured in it, grouped by
// platform, appearance and app. From a frame, "Disagrees with…" files a
// defect. The app adds no frames: that needs hashing, LFS and a commit
// stamp, so the command that does is shown to copy.

import { useId, useRef, useState } from "preact/hooks";
import type { ComponentChildren } from "preact";
import type { Model, Pass } from "@c65llc/gantry-core";

import { draftOf, NEW_PASS_DRAFT, passDraftKey } from "../drafts.ts";
import { EditPass } from "../components/EditPass.tsx";
import { FrameGrid } from "../components/FrameGrid.tsx";
import { Markdown } from "../components/Markdown.tsx";
import { RefText } from "../components/RefText.tsx";
import { InSidebar } from "../components/Slots.tsx";
import { RefChip } from "../components/RefChip.tsx";
import { evidenceAddCommand, EXAMPLE_CAPTURE, passRulings, passScope } from "../model/pass.ts";
import { framesIn } from "../model/evidence.ts";
import { platformLabel } from "../platform-label.ts";
import { newestPasses, PassList } from "./Ledger.tsx";
import { hrefFor } from "../router.ts";
import type { Route } from "../router.ts";
import { app, importCaptures, newRecord, toggleWatchFolder, watchFolderName } from "../store.ts";
import "./pass.css";

function Section({ title, children }: { title: string; children: ComponentChildren }) {
  const heading = useId();
  return (
    <section class="pass__section" aria-labelledby={heading}>
      <h2 id={heading}>{title}</h2>
      {children}
    </section>
  );
}

/** list is values joined for a fact line, or "none" when there are none. */
function list(values: readonly string[]): string {
  return values.length === 0 ? "none" : values.join(", ");
}

/**
 * AddEvidence shows the command that adds frames, with a Copy button. When
 * the clipboard cannot be written (an insecure context, a refused
 * permission), the command is selected for the reader to copy.
 */
function AddEvidence({ model, pass, hosted = false }: { model: Model; pass: Pass; hosted?: boolean }) {
  const command = evidenceAddCommand(pass, model.config);
  const code = useRef<HTMLElement>(null);
  const [said, setSaid] = useState("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(command);
      setSaid("Copied.");
    } catch {
      const el = code.current;
      if (el) {
        const range = document.createRange();
        range.selectNodeContents(el);
        const sel = getSelection();
        sel?.removeAllRanges();
        sel?.addRange(range);
      }
      setSaid("Could not reach the clipboard: the command is selected, so copy it.");
    }
  }
  return (
    <div class="pass__add">
      <p>{hosted ? "To add captures from a script, run this in the project folder." : "Run this in the project folder to add evidence."}</p>
      <div class="pass__command">
        <code ref={code}>{command}</code>
        <button type="button" class="button button--small" onClick={() => void copy()}>
          Copy<span class="visually-hidden"> the command</span>
        </button>
      </div>
      <p class="view__note">
        Put your own files in place of <code>{EXAMPLE_CAPTURE}</code>, and say the platform and appearance they show.
      </p>
      <p class="pass__copied" role="status">
        {said}
      </p>
    </div>
  );
}

function PassIntake({ model, pass }: { model: Model; pass: Pass }) {
  const picker = useRef<HTMLInputElement>(null);
  const [reading, setReading] = useState(false);
  const [changingWatch, setChangingWatch] = useState(false);
  const watch = watchFolderName.value;
  async function importFiles(files: File[]) {
    setReading(true);
    try {
      await importCaptures(files);
    } finally {
      setReading(false);
    }
  }

  return (
    <div class="pass__intake">
      <p>Drop captures in this window or select files to record in this pass.</p>
      <input class="visually-hidden" tabIndex={-1} type="file" multiple aria-label="Import captures" ref={picker} onChange={(event) => {
        const input = event.currentTarget;
        const files = Array.from(input.files ?? []);
        input.value = "";
        if (files.length > 0) void importFiles(files);
      }} />
      <div class="pass__intake-actions">
        <button type="button" class="button button--primary" disabled={reading} onClick={() => picker.current?.click()}>
          {reading ? "Reading captures…" : "Import Captures…"}
        </button>
        <button type="button" class="button" aria-pressed={watch !== null} disabled={changingWatch}
          title={watch === null ? "Choose a watch folder" : `Stop watching ${watch}`}
          onClick={() => {
            setChangingWatch(true);
            void toggleWatchFolder().finally(() => setChangingWatch(false));
          }}>
          Watch Folder: {watch === null ? "Set up…" : "Active"}
        </button>
      </div>
      <details>
        <summary>CLI command</summary>
        <AddEvidence model={model} pass={pass} hosted />
      </details>
    </div>
  );
}

/** Edit opens the pass's form; what it did is said beside the button. */
function Edit({ model, pass }: { model: Model; pass: Pass }) {
  const [isOpen, setOpen] = useState(false);
  const [said, setSaid] = useState<string | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const isEmpty = pass.body.trim() === "" && pass.rulings.length === 0 && pass.defects.length === 0;
  return (
    <div class="pass__edit">
      <button ref={button} type="button" class={isEmpty ? "button button--primary" : "button"} onClick={() => {
        setSaid(null);
        setOpen(true);
      }}>
        {isEmpty ? "Fill in this pass" : "Edit pass"}{draftOf(passDraftKey(pass.id)) === undefined ? "" : " · not saved"}
      </button>
      <span role="status">{said}</span>
      {isOpen ? (
        <EditPass model={model} pass={pass} onDone={(status) => {
          setOpen(false);
          setSaid(status);
          requestAnimationFrame(() => button.current?.focus());
        }} />
      ) : null}
    </div>
  );
}

export function PassPanel({ model, pass }: { model: Model; pass: Pass }) {
  const frames = framesIn(model, pass.id);
  const rulings = passRulings(model, pass);
  const scope = passScope(model, pass);
  return (
    <>
      <Edit key={pass.id} model={model} pass={pass} />
      <dl class="pass__facts">
        <dt>Status</dt>
        <dd>
          <span class="pass__tag">{pass.status}</span>
        </dd>
        {pass.date ? (
          <>
            <dt>Date</dt>
            <dd>
              <time dateTime={pass.date}>{pass.date}</time>
            </dd>
          </>
        ) : null}
        {model.config.apps.length > 0 || scope.apps.length > 0 ? (
          <>
            <dt>Apps</dt>
            <dd>{list(scope.apps)}</dd>
          </>
        ) : null}
        <dt>Platforms</dt>
        <dd>{list(scope.platforms.map(platformLabel))}</dd>
        <dt>Appearances</dt>
        <dd>{list(scope.appearances)}</dd>
        <dt>File</dt>
        <dd>
          <code class="pass__file">{pass.file}</code>
        </dd>
      </dl>
      {pass.body.trim() === "" ? null : (
        <Section title="Account">
          <div class="pass__body">
            <Markdown text={pass.body} model={model} />
          </div>
        </Section>
      )}
      <Section title="Rulings">
        {rulings.length === 0 ? (
          <p class="view__note">This pass lists no rulings, and none was amended in it.</p>
        ) : (
          <ul class="ref-chips">
            {rulings.map((r) => (
              <RefChip key={r} target={`ruling:${r}`} model={model} isKindShown={false} note={pass.rulings.includes(r) ? undefined : "amended in this pass"} />
            ))}
          </ul>
        )}
      </Section>
      <Section title="Defects">
        {pass.defects.length === 0 ? (
          <p class="view__note">This pass lists no defects.</p>
        ) : (
          <ul class="ref-chips">
            {pass.defects.map((d) => (
              <RefChip key={d} target={`defect:${d}`} model={model} isKindShown={false} />
            ))}
          </ul>
        )}
      </Section>
      <Section title="Frames">
        {frames.length === 0 ? (
          <p class="view__note">No frame in the manifest belongs to this pass yet.</p>
        ) : (
          <FrameGrid key={pass.id} model={model} pass={pass} frames={frames} />
        )}
        {app.host.value?.kind === "tauri" ? <PassIntake model={model} pass={pass} /> : <AddEvidence model={model} pass={pass} />}
      </Section>
    </>
  );
}

/** PassView is the #/pass/<id> page. */
export function PassView({ route: r }: { route: Route }) {
  const model = app.model.value;
  const id = r.name === "pass" ? r.id : "";
  const pass = model?.passes.find((p) => p.id === id);
  return (
    <main id="main" tabIndex={-1} class="view pass">
      {model ? (
        <InSidebar>
          <div class="sidebar__scroll">
            <PassList model={model} current={id} />
          </div>
        </InSidebar>
      ) : null}
      <h1>
        {pass ? (
          <>
            <RefText text={pass.title || "Untitled pass"} model={model} figmaOnly /> <code class="pass__id">{pass.id}</code>
          </>
        ) : (
          <>
            Pass <code class="pass__id">{id}</code>
          </>
        )}
      </h1>
      {model === null ? (
        <p class="view__note">Reading the project…</p>
      ) : pass === undefined ? (
        <p class="view__note">
          This project has no pass {id}. <a href={hrefFor({ name: "ledger" })}>Back to the ledger</a>
        </p>
      ) : (
        <PassPanel model={model} pass={pass} />
      )}
    </main>
  );
}

/** The passes page: every pass with what it holds, newest first, beside the list the pass pages show. */
export function PassesView() {
  const model = app.model.value;
  if (!model) {
    return (
      <main id="main" tabIndex={-1} class="view pass-list">
        <h1>Passes</h1>
        <p class="view__note">Reading the project…</p>
      </main>
    );
  }
  const passes = newestPasses(model);
  return (
    <main id="main" tabIndex={-1} class="view pass-list">
      <InSidebar>
        <div class="sidebar__scroll">
          <PassList model={model} />
        </div>
      </InSidebar>
      <div class="pass-list__head">
        <h1>Passes</h1>
        {/* In the sidebar too, which a narrow window hides. */}
        <button type="button" class="button button--primary" onClick={(e) => {
          e.currentTarget.focus();
          newRecord.value = "pass";
        }}>New pass{draftOf(NEW_PASS_DRAFT) === undefined ? "" : " · not saved"}</button>
      </div>
      {passes.length === 0 ? (
        <p class="view__note">
          A pass is one design review: the screens you looked at, the frames you took and what they showed. Start the first with
          New pass.
        </p>
      ) : (
        <div class="pass-list__scroll" role="region" aria-label="Passes table" tabIndex={0}>
          <table class="pass-list__table">
            <caption class="visually-hidden">Review passes, newest first</caption>
            <thead>
              <tr>
                <th scope="col">Pass</th>
                <th scope="col">Date</th>
                <th scope="col">Status</th>
                <th scope="col">Frames</th>
                <th scope="col">Rulings</th>
                <th scope="col">Defects</th>
              </tr>
            </thead>
            <tbody>
              {passes.map((p) => (
                <tr key={p.id}>
                  <th scope="row">
                    <a href={hrefFor({ name: "pass", id: p.id })}>{p.id} {p.title}</a>
                  </th>
                  <td>{p.date ? <time dateTime={p.date}>{p.date}</time> : "None"}</td>
                  <td>{p.status}</td>
                  <td>{framesIn(model, p.id).length}</td>
                  <td>{passRulings(model, p).length}</td>
                  <td>{p.defects.length}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </main>
  );
}
