// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { render } from "preact";

import "./generated/chrome.css";
import "./app.css";
import { App } from "./App.tsx";
import { connectHistory, followUndoLabels, refreshHistory } from "./file-history.ts";
import { startPwa } from "./pwa.ts";
import { startRouter } from "./router.ts";
import { closeProject } from "./shell.ts";
import { enableStudio, shellHost } from "./shell-adapter.ts";
import { checkFailedNotice } from "./state.ts";
import { demoName } from "./demo.ts";
import { app, desktop, openDemo } from "./store.ts";

startRouter();
startPwa();

// An agent or an editor (gantry lint --fix, say) may have changed the files
// while the app was in the background: check them on focus (state also
// checks before each save). checkDisk turns its own failures into a
// notice; anything else that escapes is shown too, never dropped as an
// unhandled rejection.
// In the desktop app the host is asked instead (Host.refresh), and its
// files-changed event runs the same check, as the folder watcher will.
addEventListener("focus", () => {
  const host = app.host.value;
  (host?.refresh ? host.refresh().then(() => undefined) : app.checkDisk()).catch((err: unknown) => {
    app.notices.value = checkFailedNotice(err);
  });
});

// Under browser automation only (Playwright sets navigator.webdriver), a
// hook lets the e2e tests open fixtures and read the memory host.
if (navigator.webdriver) void import("./e2e-hook.ts").then((m) => m.install());

if (desktop) {
  // File → Close Project (⇧⌘W), as the project menu's Close Project: back to the start screen.
  void import("./host/tauri.ts")
    .then((m) => m.onMenuClose(m.tauriBridge(), () => closeProject()))
    .catch((err: unknown) => {
      console.warn("Gantry could not follow the app's File menu; close the project from the project menu instead.", err);
    });
  // History and git (src-tauri/src/history.rs), and the Edit menu's Undo and Redo, which are the page's.
  void Promise.all([import("./host/tauri.ts"), import("./host/desktop-edit.ts")])
    .then(([host, edit]) => {
      const bridge = host.tauriBridge();
      connectHistory({
        // The host writes back only texts it knows: what History and git gave is noted as it comes.
        invoke: async (command, args) => {
          const answer = await bridge.invoke(command, args);
          if (app.host.value instanceof host.TauriHost) app.host.value.learnedFrom(command, args, answer);
          return answer;
        },
        rootId: () => {
          const open = app.host.value;
          return open instanceof host.TauriHost ? open.rootId : null;
        },
        project: shellHost.history,
      });
      // A commit made in a terminal changes what git has, and no file.
      addEventListener("focus", refreshHistory);
      followUndoLabels(shellHost.history, (labels) => bridge.invoke("menu_undo", { labels }), document);
      const edits = new edit.DesktopEdits({
        execCommand: (step) => void document.execCommand(step),
        now: () => performance.now(),
        mac: /Mac/.test(navigator.platform),
      });
      edits.listen(window);
      return edit.onMenuEdit(bridge, edits, document);
    })
    .catch((err: unknown) => {
      console.warn("Gantry could not start History or follow the Edit menu; saving works as usual, and Ctrl+Z or ⌘Z undoes.", err);
    });
  // The native window takes the page's title, which names the open project.
  void import("./host/window-chrome.ts")
    .then((m) => m.followTitle(m.tauriWindow(), document))
    .catch((err: unknown) => {
      console.warn("Gantry could not name its window after the project; the window keeps the app's name.", err);
    });
  // macOS draws the window's traffic lights over the page (tauri.conf.json,
  // the overlay title bar): the chrome leaves room for them (the titlebar
  // mode, data-chrome), but for in full screen, where macOS hides them.
  if (/Mac/.test(navigator.platform)) {
    void import("./host/tauri.ts")
      .then(module => enableStudio(module.tauriBridge(), host => host instanceof module.TauriHost ? host.rootId : undefined))
      .catch((error: unknown) => console.warn("Gantry could not start the suite workspace.", error));
    document.documentElement.dataset["chrome"] = "mac-overlay";
    void import("./host/window-chrome.ts")
      .then((m) => m.followMacChrome(m.tauriWindow(), document.documentElement))
      .catch((err: unknown) => {
        console.warn("Gantry could not follow the window into full screen; the toolbar keeps room for the window's buttons there.", err);
      });
  }
}

// /app/?demo=<name>: open that example from uijig.com (the walkthroughs embed the app this way).
const demo = demoName(location.search);
if (demo) void openDemo(demo);

const root = document.getElementById("app");
if (root) render(<App />, root);

// Start core now, while the Open screen is read, rather than when the
// first project is opened (state.warm).
void app.warm();
