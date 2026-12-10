// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The shell: header, the current route's view, footer and toasts. Without
// an open project every route shows Open. Each route inside a project has
// its view in views. In the desktop app, captures brought in open the
// Ingest prompt, loaded only then.

import type { ComponentType } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";

import { AgentPanel } from "./components/AgentPanel.tsx";
import { OpenHeader, ProjectHeader } from "./components/AppHeader.tsx";
import { ExternalLink } from "./components/ExternalLink.tsx";
import { Toasts } from "./components/Toasts.tsx";
import { route } from "./router.ts";
import type { Route, RouteName } from "./router.ts";
import { app, intake } from "./store.ts";
import { CompareView } from "./views/Compare.tsx";
import { DefectsView } from "./views/Defects.tsx";
import { LedgerView } from "./views/Ledger.tsx";
import { LintView } from "./views/LintPanel.tsx";
import { NotFound } from "./views/NotFound.tsx";
import { Open } from "./views/Open.tsx";
import { PassView } from "./views/Pass.tsx";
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
  ruling: RulingView,
};

function Footer() {
  return (
    <footer class="app-footer">
      <ExternalLink href="https://gantry.uijig.com">Docs</ExternalLink>
      <ExternalLink href="https://github.com/c65llc/gantry">Source (AGPL-3.0)</ExternalLink>
      <span>No account, no server, no telemetry.</span>
    </footer>
  );
}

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

/** focusMain focuses the view's main landmark; the skip link and a route change use it. */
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

export function App() {
  const r = route.value;
  const inProject = app.host.value !== null && r.name !== "open";
  const View = inProject ? views[r.name as ProjectRoute] : undefined;
  useFocusOnNavigate(r);
  return (
    <>
      <a
        class="skip-link"
        href="#main"
        onClick={(e) => {
          // #main is not a route: stay on the view and move focus into it.
          e.preventDefault();
          focusMain();
        }}
      >
        Skip to content
      </a>
      {View ? <ProjectHeader /> : <OpenHeader />}
      {View ? <View route={r} /> : <Open />}
      {View ? <AgentPanel /> : null}
      <Footer />
      <Toasts />
      {View ? <IngestSlot /> : null}
    </>
  );
}
