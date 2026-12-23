// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The History pane (View › Show History, in the desktop app): every change
// to the project's files, by the app, by another program or by an agent,
// for the whole project or for the record showing, and git's versions of
// that record's files. A version is put back through a dialog that shows
// first what it would change now, which later changes it would replace, and
// which errors it would bring; it is saved as one step, which Undo takes
// back. And the notice that a project isn't in git, over the views.

import { signal } from "@preact/signals";
import { useEffect, useRef, useState } from "preact/hooks";

import { gitLook, historyPort, historyProblem, historySteps, refreshHistory } from "../file-history.ts";
import { messageOf } from "../host/git-access.ts";
import type { GitHeld, GitVersion, HistoryFile, HistoryPort, HistoryStep } from "../host/history-port.ts";
import { shellHost } from "../shell-adapter.ts";
import { diffLines } from "../text-diff.ts";
import { textIn } from "../undo-steps.ts";
import type { Texts } from "../undo-steps.ts";

const files = (count: number): string => `${count} ${count === 1 ? "file" : "files"}`;

/** sayFiles names what a step touched: the file, or how many. */
const sayFiles = (list: readonly HistoryFile[]): string => (list.length === 1 && list[0] ? list[0].path : files(list.length));

const dayOf = (at: number): string => new Date(at).toDateString();

/** sayDay is a day as a heading: Today, Yesterday, or its date. */
export function sayDay(at: number, now: number): string {
  const day = dayOf(at);
  if (day === dayOf(now)) return "Today";
  const before = new Date(now);
  before.setDate(before.getDate() - 1);
  if (day === before.toDateString()) return "Yesterday";
  return new Date(at).toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" });
}

const sayTime = (at: number): string => new Date(at).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });

/** sayHeld is what git has of a file, in a few words. */
export function sayHeld(held: GitHeld | undefined): string {
  if (held === "saved") return "Git has it as it is now";
  if (held === "changed") return "Changed since git had it";
  if (held === "untracked") return "Not in git yet";
  return "Can’t tell what git has";
}

/** Diff is the lines that turn before into after. */
function Diff({ before, after }: { before: string | null; after: string | null }) {
  const lines = diffLines(before ?? "", after ?? "");
  if (lines.length === 0) return <p class="history__hint">No difference.</p>;
  const mark = { same: " ", gone: "−", new: "+", skip: " " };
  return (
    <pre class="history__diff" tabIndex={0} aria-label="Differences">
      {lines.map((line, i) => (
        <span key={i} class={`history__line history__line--${line.kind}`}>
          <span aria-hidden="true">{mark[line.kind]} </span>
          {line.kind === "gone" ? <span class="visually-hidden">Removed: </span> : null}
          {line.kind === "new" ? <span class="visually-hidden">Added: </span> : null}
          {line.text}
          {"\n"}
        </span>
      ))}
    </pre>
  );
}

/** What the dialog offers to put back. */
interface Offer {
  /** The project it is a version of: put into another, it would write over that one's files. */
  port: HistoryPort;
  /** What the undo step and History call it. */
  label: string;
  title: string;
  texts: Texts;
  /** The files chosen at first. */
  chosen: readonly string[];
  /** The step the texts are of, so that what came later can be told; none for a version of git's. */
  since?: { id: number; includes: boolean };
}

const offer = signal<Offer | null>(null);

/** laterThan is the steps whose work putting paths back would replace, the newest first. */
export function laterThan(steps: readonly HistoryStep[], since: { id: number; includes: boolean }, paths: ReadonlySet<string>): HistoryStep[] {
  return steps.filter((step) => (since.includes ? step.id >= since.id : step.id > since.id) && step.files.some((f) => paths.has(f.path)));
}

/** isSame reports whether a and b hold the same files, each with the same text. */
function isSame(a: Readonly<Record<string, string>>, b: Readonly<Record<string, string>>): boolean {
  const paths = Object.keys(a);
  return paths.length === Object.keys(b).length && paths.every((path) => a[path] === b[path]);
}

/** RestoreDialog shows what putting a version back would do, and does it. */
function RestoreDialog({ offered, close }: { offered: Offer; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set(offered.chosen));
  const [checked, setChecked] = useState<{ of: string; problems: string[] } | null>(null);
  const [refused, setRefused] = useState<string | null>(null);
  const [isSaving, setSaving] = useState(false);
  const now = shellHost.history.files();
  // Counts the changes to the project while this is open: each is a new set of files to check.
  const seen = useRef({ files: now, changes: 0 });
  if (!isSame(seen.current.files, now)) seen.current = { files: now, changes: seen.current.changes + 1 };
  const paths = Object.keys(offered.texts).sort();
  // A file that was not there then stays: History puts text back, and deletes nothing.
  const absent = paths.filter((path) => offered.texts[path] === null && textIn(now, path) !== null);
  const differs = paths.filter((path) => offered.texts[path] !== null && offered.texts[path] !== textIn(now, path));
  const wanted: Record<string, string> = {};
  for (const path of differs) {
    const text = offered.texts[path];
    if (chosen.has(path) && typeof text === "string") wanted[path] = text;
  }
  const count = Object.keys(wanted).length;
  const key = JSON.stringify([shellHost.history.reads(), seen.current.changes, wanted]);
  // What was found of other files, or of another choice, is no answer to this one.
  const problems = checked?.of === key ? checked.problems : null;
  const later = offered.since ? laterThan(historySteps.value, offered.since, new Set(Object.keys(wanted))) : [];

  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  useEffect(() => {
    let isLive = true;
    if (count === 0) return;
    shellHost.history.problems(wanted).then(
      (found) => {
        if (isLive) setChecked({ of: key, problems: found });
      },
      (err: unknown) => {
        if (isLive) setChecked({ of: key, problems: [`The check for errors failed: ${messageOf(err)}`] });
      },
    );
    return () => {
      isLive = false;
    };
  }, [key]);

  const restore = async () => {
    setSaving(true);
    setRefused(null);
    const why = await shellHost.history.restore(offered.label, wanted, now).catch(messageOf);
    setSaving(false);
    if (why === null) dialog.current?.close();
    else setRefused(why);
  };

  return (
    <dialog
      ref={dialog}
      class="about settings history-restore"
      aria-labelledby="restore-title"
      onClose={close}
      onCancel={(event) => {
        if (isSaving) event.preventDefault();
      }}
    >
      <h2 id="restore-title" class="about__name">
        {offered.title}
      </h2>
      {differs.length === 0 ? <p class="settings__hint">The files already hold this version.</p> : null}
      <div class="history-restore__files">
        {differs.map((path) => (
          <section key={path} class="settings__group">
            <label class="settings__toggle">
              <input
                type="checkbox"
                checked={chosen.has(path)}
                disabled={isSaving}
                onChange={(e) => {
                  const next = new Set(chosen);
                  if (e.currentTarget.checked) next.add(path);
                  else next.delete(path);
                  setChosen(next);
                }}
              />
              {path}
            </label>
            {chosen.has(path) ? <Diff before={textIn(now, path)} after={offered.texts[path] ?? null} /> : null}
          </section>
        ))}
      </div>
      {absent.length > 0 ? <p class="settings__note">Not there in that version, and left as it is now: {absent.join(", ")}.</p> : null}
      {later.length > 0 ? (
        <div class="settings__note">
          <p class="history__hint">This also replaces what these later changes did to {count === 1 ? "the file" : "these files"}:</p>
          <ul class="history__later">
            {later.slice(0, 5).map((step) => (
              <li key={step.id}>
                {step.label}, {sayDay(step.at, Date.now())} {sayTime(step.at)}
              </li>
            ))}
            {later.length > 5 ? <li>and {later.length - 5} more</li> : null}
          </ul>
        </div>
      ) : null}
      {problems && problems.length > 0 ? (
        <div class="settings__note settings__note--error" role="alert">
          <p class="history__hint">The project would have {problems.length === 1 ? "an error" : `${problems.length} errors`} it doesn’t have now:</p>
          <ul class="history__later">
            {problems.slice(0, 5).map((problem) => (
              <li key={problem}>{problem}</li>
            ))}
            {problems.length > 5 ? <li>and {problems.length - 5} more</li> : null}
          </ul>
        </div>
      ) : null}
      {refused ? (
        <p class="settings__note settings__note--error" role="alert">
          {refused}
        </p>
      ) : null}
      {differs.length > 0 ? <p class="settings__hint">You can take this back with Undo.</p> : null}
      <form method="dialog" class="about__actions settings__actions">
        <button type="submit" class="button" disabled={isSaving}>
          {differs.length === 0 ? "Close" : "Cancel"}
        </button>
        {differs.length > 0 ? (
          <button type="button" class="button button--primary" disabled={isSaving || count === 0 || problems === null} onClick={() => void restore()}>
            {isSaving ? "Restoring…" : `Restore ${files(count)}`}
          </button>
        ) : null}
      </form>
    </dialog>
  );
}

/** Step is one line of History; open, it shows what changed and offers the versions either side of it. */
function Step({ step, isOpen, toggle }: { step: HistoryStep; isOpen: boolean; toggle: () => void }) {
  const [texts, setTexts] = useState<{ before: Texts; after: Texts } | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const port = historyPort.value;
  useEffect(() => {
    if (!isOpen || !port) return;
    let isLive = true;
    setProblem(null);
    port.texts(step.id).then(
      (value) => {
        if (isLive) setTexts(value);
      },
      (err: unknown) => {
        if (isLive) setProblem(messageOf(err));
      },
    );
    return () => {
      isLive = false;
    };
  }, [isOpen, step.id, port]);
  const id = `history-step-${step.id}`;
  // Git moved every file at once: it is git's to move them back, and here they are put back one by one.
  const isGit = step.kind === "git";
  const all = step.files.map((f) => f.path);
  const put = (side: "before" | "after") => {
    if (!texts || !port) return;
    offer.value = {
      port,
      label: "Restore Version",
      title: side === "before" ? `Restore to before “${step.label}”?` : `Restore to after “${step.label}”?`,
      texts: texts[side],
      chosen: isGit ? [] : all,
      since: { id: step.id, includes: side === "before" },
    };
  };
  return (
    <li class="history__step">
      <button type="button" class="history__row" aria-expanded={isOpen} aria-controls={isOpen ? id : undefined} onClick={toggle}>
        <span class="history__label">{step.label}</span>
        <time class="history__time" dateTime={new Date(step.at).toISOString()}>
          {sayTime(step.at)}
        </time>
        <span class="history__files">{sayFiles(step.files)}</span>
      </button>
      {isOpen ? (
        <div id={id} class="history__detail">
          {isGit ? <p class="history__hint">Use git to go back to the other commit. Single files can be restored from here.</p> : null}
          {problem ? (
            <p class="settings__note settings__note--error" role="alert">
              {problem}
            </p>
          ) : null}
          {texts
            ? step.files.slice(0, 5).map((file) => (
                <div key={file.path}>
                  <p class="history__path">
                    {file.path}
                    {file.change === "changed" ? "" : ` (${file.change})`}
                  </p>
                  <Diff before={textIn(texts.before, file.path)} after={textIn(texts.after, file.path)} />
                </div>
              ))
            : null}
          {step.files.length > 5 ? <p class="history__hint">And {files(step.files.length - 5)} more.</p> : null}
          <div class="history__actions">
            <button type="button" class="button button--small" disabled={!texts} onClick={() => put("before")}>
              Restore Before…
            </button>
            <button type="button" class="button button--small" disabled={!texts} onClick={() => put("after")}>
              Restore After…
            </button>
          </div>
        </div>
      ) : null}
    </li>
  );
}

/** InGit is what git has of one file, and its versions once asked for, read again whenever the project's commit changes. */
function InGit({ path }: { path: string }) {
  const [versions, setVersions] = useState<GitVersion[] | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [isBusy, setBusy] = useState(false);
  const [isAsked, setAsked] = useState(false);
  const port = historyPort.value;
  const head = gitLook.value?.head;
  const run = async (task: () => Promise<void>) => {
    setBusy(true);
    setProblem(null);
    await task().catch((err: unknown) => setProblem(messageOf(err)));
    setBusy(false);
  };
  useEffect(() => {
    if (!isAsked || !port) return;
    // An answer about an earlier commit never replaces a later one's.
    let isLive = true;
    setProblem(null);
    port.versions(path).then(
      (found) => {
        if (isLive) setVersions(found);
      },
      (err: unknown) => {
        if (!isLive) return;
        setProblem(messageOf(err));
        // With no list to keep, the button comes back to ask again.
        if (versions === null) setAsked(false);
      },
    );
    return () => {
      isLive = false;
    };
  }, [isAsked, port, path, head]);
  const put = (version: GitVersion) =>
    run(async () => {
      if (!port) return;
      const text = await port.versionText(path, version.commit);
      if (historyPort.peek() !== port) return; // another project is open
      if (text === null) throw new Error(`${path} was deleted in that commit. Choose an earlier one.`);
      offer.value = { port, label: "Restore Git Version", title: `Restore the version from “${version.subject}”?`, texts: { [path]: text }, chosen: [path] };
    });
  return (
    <div class="history__git">
      <p class="history__path">{path}</p>
      <p class="history__hint">{sayHeld(gitLook.value?.files[path])}</p>
      {versions === null ? (
        <button type="button" class="button button--small" disabled={isAsked} onClick={() => setAsked(true)}>
          {isAsked ? "Asking git…" : "Show Versions in Git"}
        </button>
      ) : versions.length === 0 ? (
        <p class="history__hint">No commit has this file yet.</p>
      ) : (
        <ul class="history__versions">
          {versions.map((version) => (
            <li key={version.commit}>
              <span class="history__label">{version.subject}</span>
              <span class="history__files">
                {version.author}, {new Date(version.at).toLocaleDateString()}
              </span>
              <button type="button" class="button button--small" disabled={isBusy} aria-label={`Restore the version from ${version.subject}`} onClick={() => void put(version)}>
                Restore…
              </button>
            </li>
          ))}
        </ul>
      )}
      {problem ? (
        <p class="settings__note settings__note--error" role="alert">
          {problem}
        </p>
      ) : null}
    </div>
  );
}

/** NotInGit lists the files with changes git doesn't have. */
function NotInGit() {
  const look = gitLook.value;
  if (!look?.repository) return null;
  const lacking = Object.entries(look.files).filter(([, held]) => held === "changed" || held === "untracked");
  if (lacking.length === 0) return <p class="history__hint">Git has every file as it is now.</p>;
  return (
    <details class="history__lacking">
      <summary>
        {files(lacking.length)} {lacking.length === 1 ? "has" : "have"} changes git doesn’t have yet
      </summary>
      <ul class="history__later">
        {lacking.map(([path, held]) => (
          <li key={path}>
            {path}: {sayHeld(held)}
          </li>
        ))}
      </ul>
    </details>
  );
}

export function HistoryPanel() {
  const [isRecordOnly, setRecordOnly] = useState(false);
  const [open, setOpen] = useState<number | null>(null);
  useEffect(() => {
    refreshHistory();
    // A dialog goes with its pane: it is not there when the pane is opened again.
    return () => {
      offer.value = null;
    };
  }, []);
  const record = shellHost.history.record();
  const scope = isRecordOnly && record ? record : null;
  const paths = scope ? new Set(scope.files) : null;
  const steps = historySteps.value.filter((step) => !paths || step.files.some((f) => paths.has(f.path)));
  const now = Date.now();
  let day = "";
  return (
    <div class="history">
      <div class="history__head">
        <h2 class="history__title">History</h2>
        <div class="segmented segmented--small" role="group" aria-label="Show changes to">
          <button type="button" class="tab" aria-pressed={!scope} onClick={() => setRecordOnly(false)}>
            Project
          </button>
          <button type="button" class="tab" aria-pressed={scope !== null} disabled={!record} onClick={() => setRecordOnly(true)}>
            {record?.name ?? "This Record"}
          </button>
        </div>
      </div>
      {historyProblem.value ? (
        <p class="settings__note settings__note--error" role="alert">
          {historyProblem.value}
        </p>
      ) : null}
      {scope ? gitLook.value?.repository ? scope.files.map((path) => <InGit key={path} path={path} />) : null : <NotInGit />}
      {steps.length === 0 ? (
        <p class="pane__empty">{scope ? `No changes to ${scope.name} in the last 30 days` : "No changes yet"}</p>
      ) : (
        <ol class="history__steps">
          {steps.flatMap((step) => {
            const said = sayDay(step.at, now);
            const heading = said === day ? [] : [<li key={`day-${said}`} class="history__day">{said}</li>];
            day = said;
            return [...heading, <Step key={step.id} step={step} isOpen={open === step.id} toggle={() => setOpen(open === step.id ? null : step.id)} />];
          })}
        </ol>
      )}
      <p class="history__hint history__foot">Kept on this computer for 30 days, for you alone.</p>
      {offer.value && offer.value.port === historyPort.value ? <RestoreDialog offered={offer.value} close={() => (offer.value = null)} /> : null}
    </div>
  );
}

/** The port of the project whose notice was dismissed: it stays so until another is opened. */
const dismissed = signal<object | null>(null);

/** GitNotice says over the views that the open project isn't in git, and how to put it there. */
export function GitNotice() {
  const port = historyPort.value;
  if (!port || dismissed.value === port || gitLook.value?.repository !== false) return null;
  return (
    <aside class="git-notice" aria-label="Not in git">
      <p>This project isn’t in git. History keeps changes on this computer for 30 days, and nothing else keeps older versions.</p>
      <details>
        <summary>Set it up</summary>
        <p>In a terminal, in the project’s folder:</p>
        <pre>{"git init\ngit add .\ngit commit -m \"Start\""}</pre>
      </details>
      <button type="button" class="button button--small" onClick={() => (dismissed.value = port)}>
        Dismiss
      </button>
    </aside>
  );
}
