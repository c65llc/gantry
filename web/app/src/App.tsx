// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The shell: header, the current route's view, footer and toasts. Without
// an open project every route shows Open. Each route inside a project has
// its view in views.

import type { ComponentType } from "preact";

import { OpenHeader, ProjectHeader } from "./components/AppHeader.tsx";
import { Toasts } from "./components/Toasts.tsx";
import { route } from "./router.ts";
import type { Route, RouteName } from "./router.ts";
import { app } from "./store.ts";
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
      <a href="https://gantry.c65llc.com">Docs</a>
      <a href="https://github.com/c65llc/gantry">Source (AGPL-3.0)</a>
      <span>No account, no server, no telemetry.</span>
    </footer>
  );
}

export function App() {
  const r = route.value;
  const inProject = app.host.value !== null && r.name !== "open";
  const View = inProject ? views[r.name as ProjectRoute] : undefined;
  return (
    <>
      <a class="skip-link" href="#main">
        Skip to content
      </a>
      {View ? <ProjectHeader /> : <OpenHeader />}
      {View ? <View route={r} /> : <Open />}
      <Footer />
      <Toasts />
    </>
  );
}
