# @c65llc/gantry-app

Gantry's local-first web app (a PWA), served from `/app/`. It opens a project
folder and reads and edits its design ledger (rulings, defects, passes and
evidence), with the same lint and edit results as the CLI, through
`@c65llc/gantry-core` (the Go core compiled to WebAssembly, in a worker).
Nothing leaves the device: no server, no telemetry, no web fonts (the
chrome uses the system's). The
user guide is [`docs/guides/app.md`](../../docs/guides/app.md).

- **Chromium** (`showDirectoryPicker`): the folder opens read-write and is
  remembered in Recent (handles in IndexedDB). After a reload the browser
  asks again, so **Reconnect folder** must be clicked.
- **Safari and Firefox**: the folder opens view only, from the picker or a
  drop. Edits collect as **Not saved to disk (N)** in the toolbar, whose
  panel lists the files changed and the files to delete. **Download N
  changed files** gives one changed file alone (by its base name, its
  project path shown), or else a zip of project-relative paths (through
  `fflate`) with `.gantry-deleted.txt` listing the files to remove. Until
  the next edit the toolbar then offers **Downloaded — download again**.
- **Offline**: the service worker (`src/pwa.ts`) precaches the app, the
  core (`core/gantry.wasm`, `core/wasm_exec.js`) and the example after the
  first load.
- **New Project…** (File menu, and the start screen's sidebar) is `gantry
  init`: pick a profile (minimal or reference), then an empty folder; the app
  writes `core.init`'s files there with `gantry.yaml` last and opens the
  project. Chromium writes through the picked folder handle
  (`createProjectFolder` in `src/host/fsaccess.ts`); the desktop app has Rust
  pick and write the folder (`initialize_project`,
  `web/desktop/src-tauri/src/new_project.rs`). A folder that holds anything,
  hidden files included, is refused. Not offered where folders open view only,
  or in VS Code.
- **Open Example Project** opens `examples/reference-slice`, bundled at build
  time, in memory.

The app chooses by feature detection, never by user agent.

## Layout

- `src/host/`: `Host`, the only way to files. `fsaccess.ts`, `readonly.ts`
  and `memory.ts` are the hosts; `vscode.ts` is VS Code's, over the
  messages in `vscode-messages.ts`. `host.ts` has the interface and the shared
  read: list, `core.scope`, read the evidence manifest, scope again, then
  read `read` in full and `heads` to 1024 bytes
  ([`docs/reference/core.md`](../../docs/reference/core.md)). `.git` and
  `node_modules` are never listed.
- `src/state.ts`: signals for the open project. Every change is
  `core.edit` → `host.write`, and each write is preceded by a `stat`: a
  file changed on disk is reloaded, never overwritten.
- `src/router.ts`: hash routes `#/`, `#/ledger`, `#/ruling/<id>`,
  `#/defects`, `#/passes`, `#/pass/<id>`, `#/compare` and `#/lint`. `src/App.tsx` maps
  each to a view in `src/views/`.
- The window's shell is shared: `src/components/AppShell.tsx`,
  `src/views/Open.tsx` (the start screen), `src/shell.ts`,
  `src/components/Slots.tsx`, `src/host/window-chrome.ts` and the
  `ShellHost` interface (`src/shell-host.ts`) are byte-identical in
  Starboard, Gantry and Airframe. What differs (name, links, views, the
  desktop app's opening) is in `src/shell-adapter.ts`, Gantry's
  `ShellHost`. Change a shared file in all three apps with the same diff
  and update `shared-shell.sha256`; `test/unit/shared-shell.test.ts`
  checks it.
- `src/model/`: what the views compute from the core's model, kept out of
  the components so it is unit-tested.
- `src/embed.tsx`: the Ruling or Pass view of one record for VS Code's
  webview, built on its own by `pnpm build:embed` (`vite.config.embed.ts`)
  into `dist-embed/`, which web/vscode's build runs and copies. Core is the
  extension's, over postMessage (`src/embed/core.ts` stands in for
  `src/core.ts`), so no wasm ships in it; the PWA's bundle is untouched.
- `src/tokens.css`: the design tokens (light and dark). `src/app.css` and
  the views' CSS use only them.

## Development

From `web/` (corepack picks pnpm from `web/package.json`):

```sh
make build wasm                    # from the repository root, once
cd web && pnpm install --frozen-lockfile
cd app
pnpm dev                           # http://localhost:5173/app/
pnpm test                          # unit tests (Vitest); after a build, the size budget too
pnpm build && pnpm e2e             # Playwright on `vite preview`, under the CSP
pnpm exec playwright install chromium webkit firefox   # first time only
pnpm icons                         # re-render public/icons
```

`make web-test` from the repository root runs all of it, the e2e on all
three browsers included.

Browser and native editor gates share `127.0.0.1:43897` across the three tools
and their worktrees. Updated gates register in arrival order under
`~/.cache/uijig/browser-queue-v1/<port>`. A delayed older registered waiter keeps
its turn; nested commands verify and inherit their parent's lease. Mixed legacy
gates still exclude one another, but do not participate in ordered admission.

Let an owner finish, or normally interrupt a job you own. Never change the port
to run overlapping suites, or delete a live waiter's registration. Dead process
registrations are reclaimed automatically; malformed entries report their exact
file and recovery instructions. Cleanup closes only that gate's owned identity
connections, so an idle observer cannot keep a completed command alive. This is
coordination, not supervision of SIGKILL-orphaned children.

`make browser-gate-check` runs the process regressions and the queue module's
95% line coverage floor. The same command runs in the existing macOS, Linux and
Windows CI jobs without building the GUI or installing web dependencies.

The production build carries the deployment's Content-Security-Policy as a
meta tag, and `vite preview` also sends it as a header (`vite.config.ts`),
so the e2e tests prove that the app and the core's worker (which a meta tag
does not reach) run under it.

**Size budget** (`test/budget.test.ts`, on `dist/`): the main chunk with
what every start loads beside it (the core's worker, `wasm_exec.js` and the
service worker's registration) is at most 250 kB of JS gzipped. The app's
dynamic imports are a fixed list. The service worker precaches the shell and
`gantry.wasm`. Without a build the test skips and says so; with `CI` set it
fails instead. `gantry.wasm`'s own budget is `web/core`'s.

**Browsers.** Chromium edits in place. WebKit runs every spec. Firefox runs
what it is supported for: opening, the view-only download
(`readonly-download.spec.ts`), offline, axe on every route (`a11y.spec.ts`),
and the spec that pins `e2e/test.ts`'s workaround for a Gecko crash under
Playwright. `perf.spec.ts` (the ledger of a 300-ruling project in under 2 s)
runs on Chromium, throttled to the CI runner's speed (`e2e/cpu.ts`).

## Deploying

`pnpm build` writes `dist/`, built with base `/app/`. Serve it from any
static host at `/app/`; it needs no server. Serve `.wasm` as
`application/wasm`, and send the CSP from `vite.config.ts` as a header.
