# Gantry

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](LICENSE)
[![Docs: gantry.uijig.com](https://img.shields.io/badge/docs-gantry.uijig.com-blue.svg)](https://gantry.uijig.com/)
[![Latest release](https://img.shields.io/github/v/release/c65llc/gantry?sort=semver)](https://github.com/c65llc/gantry/releases/latest)

Part of [UI Jig](https://uijig.com/), with [Airframe](https://airframe.uijig.com/)
(design tokens) and [Starboard](https://starboard.uijig.com/) (screens and flows).

**Design decisions, defects and the loop that connects them, kept as plain
text in your repo — so every platform follows one ruling per pattern, and CI
tells you when the loop's own rules are broken.**

Teams that ship one product on several platforms tend to run a loop: capture
the UI, read it, file a defect, fix it, and prevent the next one. The records
(a ledger of rulings, a defect log, platform primers, design passes) are
Markdown that people read before they touch the UI, held together by
discipline. Gantry puts that loop under enforcement:

- **Typed records** in your repo: rulings (the current answer for a pattern,
  per platform), defects, primers and design passes, with cross-references
  that must resolve.
- **A linter with stable rule IDs** for the rules a loop states in prose: a
  ruling has an answer on every platform and an assertion that holds it; a
  closed defect owes a gate, a primer line, an assertion or an amendment;
  published IDs are never renumbered.
- **Gates**: `gantry sweep` runs the project's own checks and fails when one
  finds something, reads nothing, or cannot prove itself.
- **Generated pages**: the ledger index people open first, the defect index
  and a page per platform, rewritten by `gantry generate`.

Everything is files in git. There is no server.

The website, [gantry.uijig.com](https://gantry.uijig.com), has the docs:
getting started, the concepts, the guides and the reference. Its source is
[`website/`](website/), built from [`docs/`](docs/) by `make site`.

> **Status:** pre-release. The design is in
> [`docs/specs/2026-11-27-gantry-design.md`](docs/specs/2026-11-27-gantry-design.md).
> Evidence (screenshots in Git LFS), agent skills, the MCP server, the web
> app, the VS Code extension and the desktop app are built, and `@component`
> and `@token` refs resolve against Airframe's tokens and components.

## Install

Gantry is one static binary for macOS, Linux and Windows, on amd64 and arm64.

**Binary download.** Each [release](https://github.com/c65llc/gantry/releases)
has `gantry_<version>_<os>_<arch>.tar.gz` (`.zip` for Windows) and a
`checksums.txt` of SHA-256 sums. Verify before you run it:

```bash
# The latest release (or set v to the one you want, without the "v").
v=$(curl -fsSL https://api.github.com/repos/c65llc/gantry/releases/latest | sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p')
os=linux arch=amd64   # os: linux | darwin | windows; arch: amd64 | arm64
base="https://github.com/c65llc/gantry/releases/download/v$v"
curl -fsSLO "$base/gantry_${v}_${os}_${arch}.tar.gz"
curl -fsSLO "$base/checksums.txt"
sha256sum -c --ignore-missing checksums.txt   # macOS: shasum -a 256 -c --ignore-missing checksums.txt
tar -xzf "gantry_${v}_${os}_${arch}.tar.gz" gantry && ./gantry version
```

**Go.** With Go installed:

```bash
go install github.com/c65llc/gantry/cmd/gantry@latest
```

## Use it

```bash
gantry init --profile minimal   # gantry.yaml, the content directories, .gitattributes, generated pages
gantry lint --strict            # check the project; warnings fail too
gantry generate                 # rewrite the generated pages (--check to verify only)
gantry --help                   # every command and flag
gantry rules                    # every lint rule: ID, rung, kind, default severity
gantry explain <rule-id>        # what a rule checks, why, and how to fix it
```

`gantry --help` and `gantry rules` are the reference for the commands and the
rules; this README does not repeat them. Each command exits 0 when clean, 1 on
findings and 2 on a usage error or when there is no project.

`lint` runs its rules in rung order, `schema`, `refs`, `assertions`, `owes`,
`history`, and then prints a tally naming every rule with what it examined and
what it found. A rule that did not run is shown as skipped, with the reason:
a clean result that read nothing is a failure, so it is never silent. The
`history` rules need `--base <ref>` (the base branch, with full history);
`gantry sweep` runs the `gates` rung.

Two projects to start from are in [`examples/`](examples/): `minimal` and
`reference-slice`.

## Shared rulings

Apps in one suite can follow one set of rulings: `extends` in `gantry.yaml`
pins a base Gantry project at a full commit, and its rulings load as
read-only base rulings that the app's own tests must hold. `gantry extends
status|fetch|vendor|update` manages the pin and the vendored copy the apps
read. See [Sharing rulings with a base](docs/guides/extends.md).

## Evidence

Screenshots live in the repository, in Git LFS, and every surface reads them
from the local checkout: no server, no bucket, no credentials. A frame is a
manifest entry (`docs/design/evidence/manifest.yaml`) plus a blob at
`docs/design/evidence/blobs/<sha256[0:2]>/<sha256>.<ext>`.

```bash
gantry doctor                                   # git-lfs installed, and its filter (git lfs install)
gantry evidence add shot.png --platform ios --device "iPhone 17 Pro" \
    --appearance dark --pass 037 --label 037-ios-01-places
git add docs/design                             # Git LFS stores the blobs
gantry lint                                     # reads at most 1024 bytes per blob
gantry evidence ls                              # each frame: pulled, pointer or missing
gantry evidence pull --pass 037                 # git lfs pull for the pointer frames
gantry evidence verify                          # re-hash every pulled file
```

A frame is in exactly one state. `pulled` is the real file. `pointer` is an
LFS pointer that has not been pulled: lint compares its oid and size with the
manifest and reports the frame by name as `evidence-not-pulled`, so a CI job
needs no LFS checkout and never reads a pointer as clean. `missing` is
`evidence-blob-missing`. Lint never hashes a whole file; `gantry evidence
verify` does, and `gantry evidence pull` prints `nothing to pull` when every
blob is already there. `evidence add` records a frame's `mime` from its first bytes (images, PDF, video, archives and fonts) and, for anything else, from its extension; an HTML or XML file is `text/plain` and audio is `application/octet-stream` unless its extension says otherwise. It refuses a file over 64 MiB. `evidence add` warns when the new blobs are not stored through LFS by the project's own `.gitattributes` (fix it with `git lfs track "docs/design/evidence/blobs/**"` run from the project directory). `evidence pull` passes the blob paths to `git lfs pull --include`, so a content directory whose path contains `,`, `*`, `?` or `[` is unsupported by it. `evidence add` refuses a symlink that points outside
the directory it sits in.

## Agents

Coding agents can read and edit the records through six skills (`gantry`,
`gantry-file`, `gantry-close`, `gantry-pass`, `gantry-amend` and
`gantry-adopt`) that ship inside the binary, and through an MCP server.

```bash
gantry skills install           # the skills, for every agent the project already uses
gantry skills hooks claude-code # a hook that lints each edit (prints it; edits nothing)
gantry skills mcp claude-code   # MCP client configuration (prints it; edits nothing)
gantry mcp --read-only          # the server: reads only, for CI and unattended agents
```

The server's tools read a ruling's rule for one platform with its primer
lines and open defects (`gantry_ruling_for_platform`), show a screenshot to the
model (`gantry_evidence_get`), and file a defect, close one, amend a ruling
and record a screenshot (an amendment cites its frames with `evidence`, as
`gantry amend --evidence` does; each write is previewed first, refused when
the record changed since it was read). Everything an agent reads from the records is fenced as
untrusted data. See [Working with coding agents](docs/guides/agents.md) and
the [MCP reference](docs/reference/mcp.md).

## App

The Gantry app opens a local project in four workspaces. **Ledger** shows
rulings by platform, with the selected ruling and its evidence in the Inspector.
**Defects** groups triage records in a list or board. **Passes** organizes
review captures. **Compare** offers side-by-side, split-wipe, onion-skin, and
pixel-diff views, with a direct action to file a discrepancy.

The app runs the same core as the CLI through WebAssembly. Amendments,
defects, and passes write the same files as the CLI. The web app works
locally and can open offline after its first visit. The PWA source is in
[`web/app/`](web/app/).

- **Chromium** opens the folder to edit in place.
- **Safari and Firefox** open it view only and queue changes as a download:
  one file, or a zip of project paths.
- For evidence capture from the browser workflow, the pass gives you the
  `gantry evidence add` command. Lint identifies history rules that need git
  as skipped.

`web/app/dist/` is built with the base `/app/`: serve it from any static host
at `/app/`. See [the app guide](docs/guides/app.md).

## Desktop

The desktop app is the web app in a window of its own, built with Tauri v2
([`web/desktop/`](web/desktop/)). It opens a project by path, so edits
happen in place. Import captures from a pass, drop them into the window, or
watch a folder. Confirm their platform and appearance, then open the saved
pass or compare the recorded frames. The app badge counts open blocking
defects. Each release
attaches `Gantry_<version>_aarch64.dmg`, `Gantry_<version>_x64-setup.exe` and
`Gantry_<version>_amd64.AppImage` with `gantry-desktop.sha256`. **The bundles
are unsigned**; the guide says how to open one on each OS. See
[the desktop guide](docs/guides/desktop.md).

## Editor

The VS Code extension, in [`web/vscode/`](web/vscode/), lints the records as
you type, with the same findings as `gantry lint`. It gives hover,
go-to-definition and completion for `@ruling:` and defect references in any
file, a CodeLens over each test a record names, the New Defect, Amend Ruling,
Close Defect and Add Evidence commands, and the web app's Ruling and Pass
views in a panel. It runs the same core as WebAssembly, so it needs no
server. Add Evidence needs the CLI and a trusted workspace.

Each release attaches `gantry-vscode-<version>.vsix` and its checksum:
install it with `code --install-extension gantry-vscode-<version>.vsix`. The
extension is not on the Marketplace. See [the editor guide](docs/guides/vscode.md).

## In CI

The recommended pull-request job:

```yaml
- uses: actions/checkout@v7
  with: { fetch-depth: 0 }      # --base needs history; LFS not needed for lint
- uses: c65llc/gantry@v0
  # version: the exact release to download (the latest is on the badge above)
  with: { version: vX.Y.Z, args: "lint --format github --base origin/${{ github.base_ref }}" }
```

With `--format github` the findings become annotations on the pull request,
and the action also appends the output to the job's step summary. The action
downloads the release, verifies its SHA-256 against `checksums.txt` and runs
the binary; see [`docs/reference/github-action.md`](docs/reference/github-action.md).

## Using the core from JavaScript

The core (lint, format, generate, the read model, queries and edits) is also
`gantry.wasm`, a WebAssembly module that works on files held in memory. The
private `@c65llc/gantry-core` package in [`web/core/`](web/core/) runs it in a
module Worker behind a typed, promise-based client:

```ts
import { createCore } from "@c65llc/gantry-core";

const core = createCore({ wasmUrl: new URL("/gantry.wasm", location.href) });

// listing: every path in the folder, contents "" except gantry.yaml.
const listing = Object.fromEntries(paths.map((p) => [p, ""]));
listing["gantry.yaml"] = await readText("gantry.yaml");
let scope = await core.scope(listing); // which files the project uses
// The evidence manifest lives under the content directory scope names:
// read it, then scope again so heads lists the frames' blobs.
const manifest = `${scope.content}/evidence/manifest.yaml`;
if (manifest in listing) {
  listing[manifest] = await readText(manifest);
  scope = await core.scope(listing);
}

// files: read in full, plus the first 1024 bytes of each evidence blob.
const files = Object.fromEntries([
  ...(await Promise.all(scope.read.map(async (p) => [p, await readText(p)]))),
  ...(await Promise.all(scope.heads.map(async (p) => [p, await readHead(p, 1024)]))),
]);
const result = await core.lint(files, { strict: true }); // as gantry lint --json
```

`paths`, `readText` and `readHead` are the host's: how it lists and reads the folder.
[Reading a project](docs/reference/core.md#reading-a-project-list-scope-read-call)
walks through the list → scope → read steps.

For the same files it gives the same findings as the CLI. See
[`docs/reference/core.md`](docs/reference/core.md) for every function, its
arguments and result, and the bridge underneath.

## Documentation

- [`docs/getting-started/`](docs/getting-started/): install, a first
  project, and Gantry in CI.
- [`docs/concepts/`](docs/concepts/): rulings and cells, defects and owes,
  passes and evidence, primers, lint rungs and gates, and the siblings.
- [`docs/rules/`](docs/rules/): one page for every lint rule, named by its ID.
  `gantry explain <rule-id>` prints the same page.
- [`docs/reference/github-action.md`](docs/reference/github-action.md): the
  GitHub Action.
- [`docs/reference/core.md`](docs/reference/core.md): the core from
  JavaScript, `@c65llc/gantry-core` and `gantry.wasm`.
- [`docs/guides/agents.md`](docs/guides/agents.md): skills, hooks and the MCP
  server for coding agents.
- [`docs/guides/app.md`](docs/guides/app.md): the web app, its views,
  view-only browsers, offline use and deploying it.
- [`docs/guides/desktop.md`](docs/guides/desktop.md): the desktop app,
  installing its unsigned bundles, capture ingestion and the badge.
- [`docs/guides/vscode.md`](docs/guides/vscode.md): the VS Code extension,
  its commands and settings, and installing it from a release.
- [`docs/reference/mcp.md`](docs/reference/mcp.md): every MCP tool, its
  arguments and its result.
- [`docs/specs/2026-11-27-gantry-design.md`](docs/specs/2026-11-27-gantry-design.md):
  the design.
- [`docs/releasing.md`](docs/releasing.md): how a release is cut.

## Development

```bash
make ci        # format, SPDX headers, lint, tests with the race detector, the 95% per-package coverage floor, tidy go.mod, and the examples
make web-test  # the web/ workspace against gantry.wasm and the CLI (Node 24, corepack enabled)
make site-test # build the website into website/dist, then its checks and Playwright e2e
```

`make help` lists every target.

## Working on Gantry’s design and website

The repository uses all three tools for its own website design. The
[Starboard registry](docs/flows/screens.yaml) maps the homepage, web app and
404 page. [Airframe](airframe.yaml) generates the homepage button tokens.
The [Gantry ruling](docs/design/rulings/site-entry.md) links those records and
the Playwright tests that check the navigation.

Install Airframe and Starboard at the versions used by CI, then run the
design checks from the repository root.

```sh
go install github.com/c65llc/airframe/cmd/airframe@v0.25.0
go install github.com/c65llc/starboard/cmd/starboard@v0.11.0
make design-check
```

After a design change, run `airframe fmt && airframe build`,
`starboard fmt && starboard generate`, or `bin/gantry fmt && bin/gantry generate`
for the records you edited. Commit the generated files with their sources.

Edit the homepage copy in [website/content/site/landing/index.md](website/content/site/landing/index.md).
The website's [Sagegrouse config](website/sagegrouse.config.ts) validates the
homepage and synced documentation before Astro starts or builds. Edit
documentation in `docs/`; the build prepares the published files for
Sagegrouse and Starlight. Run `make site-test` with Node 24 and Corepack
enabled to build and check the website.

## License

[AGPL-3.0-only](LICENSE). Copyright 2026 C65 LLC.
