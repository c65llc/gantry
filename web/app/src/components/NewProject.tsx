// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// New Project (`gantry init`), in a modal dialog: pick a profile, then an
// empty folder. The File menu opens it, and so does the start screen's
// sidebar (the start screen itself is the shared shell's, so the action
// goes in the sidebar slot). The folder picker opens from the dialog's
// submit, which a browser needs; the new project opens as Open Folder…
// opens one.

import { useEffect, useId, useRef, useState } from "preact/hooks";

import { newProject } from "../shell-adapter.ts";
import { canCreateProject, newProjectBlocker, newProjectOpen, opening } from "../store.ts";
import { InSidebar } from "./Slots.tsx";

/** The profiles `gantry init --profile` takes, with what each starts with. */
export const PROFILES = [
  { name: "minimal", label: "Minimal", hint: "Web, iOS and Android, the seven root-cause classes and the four fields every ruling needs." },
  { name: "reference", label: "Reference", hint: "Five platforms, a shared core, six apps and the pattern box fields: a fuller start to trim down." },
] as const;

/** NewProjectStartAction is the start screen's way to New Project, in the sidebar. */
export function NewProjectStartAction() {
  if (!canCreateProject()) return null;
  return (
    <InSidebar>
      <section class="new-project-start" aria-label="Create a project">
        <button type="button" class="button button--small" disabled={newProjectBlocker() !== null} onClick={() => (newProjectOpen.value = true)}>
          New Project…
        </button>
        <small class="new-project-start__hint">Start a project in an empty folder.</small>
      </section>
    </InSidebar>
  );
}

/** NewProject is the dialog; it shows while newProjectOpen is set. */
export function NewProject() {
  const ids = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const [profile, setProfile] = useState<string>("minimal");
  const asked = newProjectOpen.value;

  useEffect(() => {
    const d = dialog.current;
    if (asked && d && !d.open) {
      setProfile("minimal");
      d.showModal();
    }
  }, [asked]);

  const submit = (e: Event) => {
    e.preventDefault();
    dialog.current?.close();
    // Called within the submit, so a browser's folder picker may open.
    void newProject(profile);
  };

  return (
    <dialog ref={dialog} class="defect-dialog" aria-labelledby={`${ids}-h`} onClose={() => (newProjectOpen.value = false)}>
      <form class="defect-form" onSubmit={submit}>
        <div class="defect-dialog__head">
          <h2 id={`${ids}-h`}>New project</h2>
        </div>
        <p class="defect-form__lead">
          Gantry writes <code>gantry.yaml</code>, a folder for each kind of record and the generated pages into an empty folder you choose, then
          opens it.
        </p>
        <fieldset class="form-fields new-project__profiles">
          <legend>Profile</legend>
          {PROFILES.map((p) => (
            <label key={p.name} class="new-project__profile">
              <input type="radio" name={`${ids}-profile`} value={p.name} checked={profile === p.name} onChange={() => setProfile(p.name)} />
              <span>
                <strong>{p.label}</strong>
                <small>{p.hint}</small>
              </span>
            </label>
          ))}
        </fieldset>
        <div class="defect-form__actions">
          <button type="submit" class="button button--primary" disabled={opening.value}>
            Choose Empty Folder…
          </button>
          <button type="button" class="button" onClick={() => dialog.current?.close()}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  );
}
