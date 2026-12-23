// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The embed build's entry (vite.config.embed.ts): one record's Ruling or
// Pass view in a VS Code webview, with no Open screen, tabs or footer;
// the header keeps the project's name and the lint pill. The panel's page
// says which record in window.__GANTRY_EMBED__ before this loads. The
// project is read and written through the extension (host/vscode.ts), and
// a link to another record asks the extension to open it in a panel of
// its own: the webview never navigates.

import { effect } from "@preact/signals";
import { render } from "preact";
import type { EditOp } from "@c65llc/gantry-core";
import { useEffect, useRef, useState } from "preact/hooks";

import "./generated/chrome.css";
import "./app.css";
import { lintSummary } from "./components/lint-summary.ts";
import { RefCard } from "./components/RefCard.tsx";
import { Toasts } from "./components/Toasts.tsx";
import { getChannel } from "./embed/channel.ts";
import { EDITOR_RELOADED_NOTICE, VscodeHost } from "./host/vscode.ts";
import type { Channel } from "./host/vscode.ts";
import type { EmbedConfig } from "./host/vscode-messages.ts";
import { parseRoute } from "./router.ts";
import type { Route } from "./router.ts";
import { checkFailedNotice, RELOADED_NOTICE } from "./state.ts";
import { app } from "./store.ts";
import { PassView } from "./views/Pass.tsx";
import { RulingView } from "./views/Ruling.tsx";
import { listenUndo } from "./undo.ts";

declare global {
  interface Window {
    __GANTRY_EMBED__?: unknown;
  }
}

/** readConfig is window.__GANTRY_EMBED__, checked, or null when it is not one. */
export function readConfig(raw: unknown): EmbedConfig | null {
  if (typeof raw !== "object" || raw === null) return null;
  const c = raw as Record<string, unknown>;
  if (c["view"] !== "ruling" && c["view"] !== "pass") return null;
  if (typeof c["id"] !== "string" || c["id"] === "" || typeof c["name"] !== "string") return null;
  return { view: c["view"], id: c["id"], name: c["name"], test: c["test"] === true };
}

/** openRoute asks the extension to open the record a hash link names; any other route stays in the app. */
function openRoute(channel: Channel, hash: string): void {
  const r = parseRoute(hash);
  if (r.name === "ruling" || r.name === "pass") channel.send({ type: "open", ref: { kind: r.name, id: r.id } });
}

/** keepPlace turns the app's in-page links and navigations into open requests. */
function keepPlace(channel: Channel): void {
  document.addEventListener(
    "click",
    (e) => {
      const a = e.target instanceof Element ? e.target.closest("a[href]") : null;
      const href = a?.getAttribute("href");
      if (!href?.startsWith("#")) return;
      e.preventDefault();
      openRoute(channel, href);
    },
    true,
  );
  // A view that navigates in code (location.hash) is undone, and its record opened.
  addEventListener("hashchange", () => {
    const hash = location.hash;
    history.replaceState(history.state, "", location.pathname + location.search);
    openRoute(channel, hash);
  });
}

/**
 * useTestReport, under the integration tests only, tells the extension
 * what the view shows: its h1, how many evidence images have loaded, and
 * whether the stylesheet applied.
 */
function useTestReport(channel: Channel, on: boolean): void {
  const last = useRef("");
  useEffect(() => {
    if (!on) return;
    const report = () => {
      const heading = document.querySelector("#main h1")?.textContent?.trim() ?? "";
      const images = [...document.querySelectorAll<HTMLImageElement>("#main img")].filter(
        (img) => img.src.startsWith("blob:") && img.complete && img.naturalWidth > 0,
      ).length;
      const header = document.querySelector(".app-header");
      const styled = header !== null && getComputedStyle(header).display === "flex";
      const key = `${heading}\n${images}\n${styled}`;
      if (key === last.current) return;
      last.current = key;
      channel.send({ type: "rendered", heading, images, styled });
    };
    report();
    // An image's load event does not bubble, but it is seen while capturing.
    document.addEventListener("load", report, true);
    return () => document.removeEventListener("load", report, true);
  });
}

function Embed({ config, channel, failed }: { config: EmbedConfig; channel: Channel; failed: string | null }) {
  const r: Route = config.view === "ruling" ? { name: "ruling", id: config.id } : { name: "pass", id: config.id };
  const View = config.view === "ruling" ? RulingView : PassView;
  const summary = lintSummary(app.lint.value);
  useTestReport(channel, config.test === true);
  return (
    <>
      <header class="app-header">
        <div class="app-header__start">
          <span class="app-header__project">{config.name}</span>
        </div>
        <div class="app-header__end">
          <span class={`pill pill--${summary.tone}`} role="status" aria-label={summary.label}>
            {summary.text}
          </span>
        </div>
      </header>
      {app.model.value ? (
        <View route={r} />
      ) : (
        <main id="main" tabIndex={-1} class="view">
          <p>{failed ?? "Reading the project…"}</p>
        </main>
      )}
      <Toasts />
      <RefCard />
    </>
  );
}

function Root({ config, channel }: { config: EmbedConfig; channel: Channel }) {
  const [failed, setFailed] = useState<string | null>(null);
  useEffect(() => {
    app.open(new VscodeHost(channel, config.name)).catch((err: unknown) => {
      setFailed(`Gantry could not read the project: ${err instanceof Error ? err.message : String(err)}`);
    });
  }, []);
  return <Embed config={config} channel={channel} failed={failed} />;
}

function start(): void {
  const root = document.getElementById("app");
  const config = readConfig(window.__GANTRY_EMBED__);
  if (!root || !config) return;
  const channel = getChannel();
  keepPlace(channel);
  listenUndo(document);
  // The state says "changed on disk"; here it may as well be a buffer.
  effect(() => {
    if (app.notices.value === RELOADED_NOTICE) app.notices.value = EDITOR_RELOADED_NOTICE;
  });
  channel.on((msg) => {
    switch (msg.type) {
      case "reload":
        // The PWA's external-change path: stat what was read, reload if any changed.
        app.checkDisk().catch((err: unknown) => {
          app.notices.value = checkFailedNotice(err);
        });
        return;
      case "test-apply":
        if (!config.test) return;
        void app.apply(msg.ops as unknown as EditOp[]).then(
          (outcome) => channel.send({ type: "applied", outcome }),
          (err: unknown) => channel.send({ type: "applied", outcome: `error: ${String(err)}` }),
        );
        return;
    }
  });
  render(<Root config={config} channel={channel} />, root);
}

start();
