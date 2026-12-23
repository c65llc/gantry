// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The page: the window's chrome (AppShell) around the current route's view,
// and the toasts. Without an open project every route shows the start
// screen (Open). Each route inside a project has its view in views. In the
// desktop app, captures brought in open the Ingest prompt, loaded only then.

import type { ComponentType } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";

import { hasDrafts } from "./drafts.ts";
import { AppShell } from "./components/AppShell.tsx";
import { NewDefect } from "./components/NewDefect.tsx";
import { CliRun } from "./components/CliRun.tsx";
import { NewProject, NewProjectStartAction } from "./components/NewProject.tsx";
import { NewPass } from "./components/NewPass.tsx";
import { NewRuling } from "./components/NewRuling.tsx";
import { NewPrimerLine, RenamePrimerLine } from "./components/PrimerLine.tsx";
import { RefCard } from "./components/RefCard.tsx";
import { Toasts } from "./components/Toasts.tsx";
import { navigate, route } from "./router.ts";
import type { Route, RouteName } from "./router.ts";
import { app, desktop, intake, newRecord } from "./store.ts";
import { listenUndo } from "./undo.ts";
import { viewShortcut } from "./view-shortcut.ts";
import { CompareView } from "./views/Compare.tsx";
import { DefectsView } from "./views/Defects.tsx";
import { LedgerView } from "./views/Ledger.tsx";
import { LintView } from "./views/LintPanel.tsx";
import { NotFound } from "./views/NotFound.tsx";
import { Open } from "./views/Open.tsx";
import { PassesView, PassView } from "./views/Pass.tsx";
import { RulingView } from "./views/Ruling.tsx";

type ProjectRoute = Exclude<RouteName, "open">;

/** The view for each route inside a project. */
const views: Record<ProjectRoute, ComponentType<{ route: Route }>> = {
  compare: CompareView,
  defects: DefectsView,
  ledger: LedgerView,
  lint: LintView,
  notFound: NotFound,
  pass: PassView,
  passes: PassesView,
  ruling: RulingView,
};

type IngestPrompt = typeof import("./components/Ingest.tsx").Ingest;

/**
 * IngestSlot opens the Ingest prompt when the desktop app brings captures
 * in, loading it the first time, and keeps it open (showing what was
 * recorded) until it is shut.
 */
function IngestSlot() {
  const waiting = intake.value !== null;
  const [Prompt, setPrompt] = useState<IngestPrompt | null>(null);
  const [open, setOpen] = useState(false);
  // Each opening is a fresh prompt: a file that comes in as one shuts opens the next.
  const [session, setSession] = useState(0);
  useEffect(() => {
    if (!waiting) return;
    setOpen(true);
    if (!Prompt) void import("./components/Ingest.tsx").then((m) => setPrompt(() => m.Ingest));
  }, [waiting, Prompt]);
  const close = () => {
    setOpen(false);
    setSession((n) => n + 1);
  };
  return (open || waiting) && Prompt ? <Prompt key={session} onClose={close} /> : null;
}

/**
 * NewRecordSlot is the File menu's New Ruling…, New Defect… and New Pass…
 * (newRecord): the same dialogs as the views' own buttons, opened from
 * anywhere in the project. A record written is shown; otherwise what the
 * dialog said is the notice.
 */
function NewRecordSlot() {
  const kind = newRecord.value;
  const model = app.model.value;
  if (kind === null || model === null) return null;
  const done = (to: (id: string) => Route) => (said: string | null, filed: string | null) => {
    newRecord.value = null;
    if (filed !== null) navigate(to(filed));
    else if (said !== null) app.notices.value = said;
  };
  if (kind === "ruling") return <NewRuling onDone={done((id) => ({ name: "ruling", id }))} />;
  if (kind === "pass") return <NewPass onDone={done((id) => ({ name: "pass", id }))} />;
  const said = (status: string | null) => {
    newRecord.value = null;
    if (status !== null) app.notices.value = status;
  };
  if (kind === "primer-line") return <NewPrimerLine model={model} onDone={said} />;
  if (kind === "rename-primer-line") return <RenamePrimerLine model={model} onDone={said} />;
  return <NewDefect model={model} onDone={done(() => ({ name: "defects" }))} />;
}

/** focusMain focuses the view's main landmark; a route change uses it. */
function focusMain(): void {
  document.getElementById("main")?.focus();
}

/** viewKey names the view a route shows: a change of query alone keeps it. */
function viewKey(r: Route): string {
  return "id" in r ? `${r.name}/${r.id}` : r.name;
}

/**
 * useFocusOnNavigate moves focus to the new view's h1 (or main without one)
 * when the route changes to another view. Not on the first render, and not
 * when only the query changes (filters and compare pickers keep their own
 * focus), nor when the query asks for a focus of its own (?focus=).
 *
 * A layout effect, so focus moves in the same task that renders the new
 * view, before the browser paints or handles another event. A passive
 * effect ran a frame later: a control of the new view focused in between
 * (by a keyboard user, assistive technology or a test) lost its focus to
 * the h1, and a key pressed then went to the heading.
 */
function useFocusOnNavigate(r: Route): void {
  const seen = useRef<string | null>(null);
  const key = viewKey(r);
  const own = "query" in r && r.query?.["focus"] !== undefined;
  useLayoutEffect(() => {
    const before = seen.current;
    seen.current = key;
    if (before === null || before === key || own) return;
    const h1 = document.querySelector<HTMLElement>("#main h1");
    if (h1) {
      h1.tabIndex = -1;
      h1.focus();
    } else focusMain();
  }, [key, own]);
}

/**
 * App is the whole page. In the desktop app, whose window never leaves the
 * app, About and the start screen give the docs and source as text.
 */
export function App() {
  const r = route.value;
  const inProject = app.host.value !== null && r.name !== "open";
  const View = inProject ? views[r.name as ProjectRoute] : undefined;
  useFocusOnNavigate(r);
  useEffect(() => {
    if (!inProject) return;
    const startPass = (event: KeyboardEvent) => {
      if (viewShortcut(event) !== "n" || newRecord.peek() !== null) return;
      event.preventDefault();
      newRecord.value = "pass";
    };
    window.addEventListener("keydown", startPass);
    return () => window.removeEventListener("keydown", startPass);
  }, [inProject]);
  useEffect(() => (inProject ? listenUndo(document) : undefined), [inProject]);
  // Closing the window with something typed and not saved asks first.
  const isUnsaved = hasDrafts();
  useEffect(() => {
    if (!isUnsaved) return;
    const ask = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, [isUnsaved]);
  return (
    <>
      <AppShell inProject={View !== undefined} externalLinks={!desktop}>
        {View ? <View route={r} /> : <Open externalLinks={!desktop} />}
      </AppShell>
      {View === undefined ? <NewProjectStartAction /> : null}
      <NewProject />
      <CliRun />
      <Toasts />
      <RefCard />
      {View ? <IngestSlot /> : null}
      {View ? <NewRecordSlot /> : null}
    </>
  );
}
