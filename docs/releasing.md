# Releasing Gantry

A release is a `vX.Y.Z` tag on `main`. Pushing the tag runs
[`.github/workflows/release.yml`](../.github/workflows/release.yml), which
builds, checksums and publishes everything; nobody uploads anything by hand.

## The pieces

| Piece | What it does |
|-------|--------------|
| [`release-drafter.yml`](../.github/workflows/release-drafter.yml) + [config](../.github/release-drafter.yml) | On every push to `main`, keeps one **draft** release named after the next version (`vX.Y.Z`) with notes from the merged PRs, grouped by their Conventional Commit type. On PRs its `autolabel` job labels them from their Conventional Commit title (else their branch prefix, such as `feat/`), and its `release-label` job fails until the PR carries a label that picks the version bump: `enhancement` for minor; `bug`, `documentation`, `chore`, `ci`, `test`, `perf` or `dependencies` for patch; `breaking` (by hand) for major. |
| [`.goreleaser.yaml`](../.goreleaser.yaml) | GoReleaser v2.20.3 (`release.extra_files` uploads the `.vsix`, the desktop bundles and their checksums): builds `cmd/gantry` for darwin, linux and windows on amd64 and arm64 (`CGO_ENABLED=0`, version injected into `internal/version.Version`), archives them as `gantry_<version>_<os>_<arch>.tar.gz` (`.zip` on windows) and writes `checksums.txt` (SHA-256). Its own changelog is off. |
| [`release.yml`](../.github/workflows/release.yml) | On a `vX.Y.Z` tag push. Job `verify` (read-only token, no persisted credentials) checks the tag is on `main` and runs `make ci`. Job `vscode-package` (read-only token, after `verify`) builds the VS Code extension with `make vscode-package VERSION=<tag without the v>`, checks it with `scripts/check-vsix.sh`, and uploads the `.vsix` and its SHA-256 as an artifact: building it runs third-party JavaScript (pnpm's dependencies, esbuild, vsce), which therefore never runs beside the write token. Job `desktop-bundle` (read-only token, after `verify`, a matrix of macOS, Windows and Linux runners) builds the desktop app's bundle for its OS with `make desktop-bundle BUNDLES=<dmg|nsis|appimage> VERSION=<tag without the v>` (tauri's `--config` overrides the version, so nothing is committed to bump it; `make desktop-cli` first builds the `gantry` CLI the app carries, at that version), stages it as `Gantry_<version>_aarch64.dmg`, `Gantry_<version>_x64-setup.exe` or `Gantry_<version>_amd64.AppImage` (the macOS leg also tars the `.app` as `Gantry_<version>_aarch64.app.tar.gz`, the updater's macOS bundle), checks it with `scripts/check-desktop-bundles.sh` and that it carries the CLI at that version with `scripts/check-desktop-cli.sh`, and uploads it with its SHA-256 as an artifact. Job `desktop-notarize` (read-only token, a macOS runner, after `desktop-bundle`; the only job that sees the macOS signing secrets, and it builds nothing) checks the macOS bundles against their leg's SHA-256, signs the `.app` and the `.dmg` with the Developer ID, notarises and staples both (`scripts/sign-macos-bundle.sh`), checks them again and uploads them with a new SHA-256 (Desktop updates, below). Job `desktop-sign` (read-only token, after `desktop-notarize`; the only job that sees the `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` secrets, and it builds nothing) checks the bundles against their legs' SHA-256, installs only the Tauri CLI from the lockfile with install scripts off, signs the `.app.tar.gz`, the setup `.exe` and the AppImage with `tauri signer sign --app-version <version>`, checks each signature with minisign against `plugins.updater.pubkey` in `tauri.conf.json` and that it names the version, writes the update manifest `latest.json` (`scripts/desktop-latest-json.sh`) and uploads the `.sig` files and `latest.json` with their SHA-256. Job `release` (holds `contents: write`, needs all five, and runs no tests and no JavaScript) downloads the extension into `web/vscode/`, where `release.extra_files` globs it, checks it against its SHA-256, downloads the bundles and the updater's files into `web/desktop/bundles/`, checks each against its job's SHA-256, asserts the set (four bundles and three `.sig` files) is exactly the expected one (`scripts/check-desktop-bundles.sh`), writes `gantry-desktop.sha256` over it, and runs GoReleaser, which adopts the draft of the same name, keeps its notes, attaches the six archives and `checksums.txt` the VS Code extension (`gantry-vscode-<version>.vsix` and `gantry-vscode.sha256`) and the desktop bundles, the updater's `.sig` files and `latest.json`, with `gantry-desktop.sha256`, and publishes it; then it moves the floating tags, handing the token to git only for that push. The `.vsix` and the bundles are attached by GoReleaser in the same publish, because a published release is immutable and nothing can be attached after it. Job `site` then calls `publish.yml` with `contents: write` as its ceiling; only `publish.yml`'s `publish` job uses it, to push `live`. No Cloudflare secret is passed: Cloudflare deploys `live` itself. |
| [`publish.yml`](../.github/workflows/publish.yml) | Publishes the website, <https://gantry.uijig.com/>: builds it with [`site.yml`](../.github/workflows/site.yml) and moves the `live` branch, which Cloudflare Workers Builds deploys to the `gantry` Worker. `release.yml`'s `site` job calls it after a stable release; see [Publishing the website](#publishing-the-website). |
| [`website/deploy/`](../website/deploy/) | The `gantry` Worker's deploy project, copied to the root of `live`: [`wrangler.jsonc`](../website/deploy/wrangler.jsonc) (the static assets from `./public` behind the agent-markdown script in `./worker`, on the custom domain `gantry.uijig.com`) and wrangler, pinned with every dependency by its `pnpm-lock.yaml` (3-day `minimumReleaseAge`, no install scripts), so nothing is resolved at deploy time. |
| [`action.yml`](../action.yml) | The GitHub Action. It downloads a release's archive and `checksums.txt`, verifies the SHA-256 and only then runs the binary. |
| [`action-test.yml`](../.github/workflows/action-test.yml) | On pull requests, builds a snapshot release (as `v0.0.0`), runs the action against it from disk on Linux and macOS, and checks that `examples/minimal` passes and a copy with a blank ruling cell fails. |

## Floating tags

`v<major>` and `v<major>.<minor>` follow the latest stable release: `v0` and
`v0.1` point at `v0.1.0` until `v0.1.1` moves both. Floating tags never move
backward: `v<major>` moves only when the new tag is the highest stable
`v<major>.*.*`, and `v<major>.<minor>` only when it is the highest stable
`v<major>.<minor>.*` — so a `v0.1.5` patch released after `v0.2.0` moves
`v0.1` but leaves `v0` on `v0.2.0`. Throughout 0.x the major
tag is `v0`; at 1.0.0 it becomes `v1`. Users write `uses: c65llc/gantry@v0`
with `version: v0.1.0`. A pre-release tag (`v0.2.0-rc.1`, anything with a
`-`) is published as a GitHub pre-release and moves no floating tag.

## Cutting a release

A maintainer with push access to `c65llc/gantry` does this; agents never
push tags or publish releases.

1. **Check the draft.** Open the repository's Releases page. The draft at the
   top is named after the version release-drafter resolved from the PR labels
   (`feature` bumps the minor, `breaking`/`major` the major, anything else the
   patch). If you want a different version, edit the draft's **name** (the
   tag field is irrelevant; GoReleaser matches the draft by name) to the
   exact `vX.Y.Z` you will tag. Edit the notes if needed. **Do not publish
   the draft** — publishing it in the UI would create the tag without the
   `main` check and before the assets exist.
2. **Check `main` is green.** CI (and its `CI Gate` check) passed on the commit
   you are releasing.
3. **Tag and push** from an up-to-date `main`:

   ```bash
   git switch main && git pull --ff-only
   git tag -a v0.1.0 -m "v0.1.0"
   git push origin v0.1.0
   ```

4. **Watch `Release`.** When it finishes, the release `v0.1.0` is published
   with the draft's notes, six archives, `checksums.txt`, and
   `gantry-vscode-0.1.0.vsix` with `gantry-vscode.sha256`, the three desktop
   bundles (`Gantry_0.1.0_aarch64.dmg`, `Gantry_0.1.0_x64-setup.exe`,
   `Gantry_0.1.0_amd64.AppImage`) with `gantry-desktop.sha256`, and `v0` and
   `v0.1` point at the tagged commit:

   ```bash
   gh release view v0.1.0 --json assets --jq '.assets[].name'
   git fetch --tags --force && git rev-parse v0.1.0^{commit} v0^{commit} v0.1^{commit}
   ```

5. **Smoke-test the published release.** Run it the way a user would, in a
   scratch repository: `uses: c65llc/gantry@v0` with `version: v0.1.0` and
   `args: version`. `Action test` covers the snapshot build, not the published
   assets.

6. **Check the website.** `release.yml`'s `site` job (`publish.yml`) built
   the tagged commit's site and moved `live`; Cloudflare Workers Builds then
   deploys `live` to the `gantry` Worker. **A green `Release` run does not
   mean the site deployed**: check the build in Cloudflare (Workers & Pages →
   `gantry` → Deployments), then run [the checks](#after-a-release-check-the-site).

If the draft's name did not match the tag, GoReleaser creates a new release
with an empty body and the draft is left behind: paste the draft's notes
into the published release and delete the draft.

## A failed release

- **`make ci` or GoReleaser failed before publishing:** fix on `main`, delete
  the tag (`git push --delete origin v0.1.0 && git tag -d v0.1.0`), and tag
  the fixed commit. Nothing was published.
- **Published, but broken:** never move or reuse a published version tag —
  the action's users pin exact versions and their checksums. Release the fix
  as the next patch version.

## Publishing the website

<https://gantry.uijig.com/> is the landing page, the docs (getting started,
concepts, reference, a page per lint rule at `/rules/<id>/`, guides and the
examples), the JSON Schemas at their `$id` (`/schema/v1/<kind>.json`) and the
web app at `/app/`. [`website/`](../website/) builds it; `make site` builds
it locally into `website/dist`, and `make site-test` also runs every check
CI runs.

### `live`

The site is served by a Cloudflare **Worker with static assets** named
`gantry`. It serves the built site on the custom domain
`gantry.uijig.com`, with `workers.dev` off. A small script runs in front of
the pages: a request whose `Accept` header prefers `text/markdown` gets the
page's markdown copy (written at build time by Sagegrouse's
`agentMarkdown`) at the page's own URL, with `Vary: Accept`; every other
request gets the static asset. This replaces Cloudflare's zone-level
"Markdown for Agents". Static folders that hold no markdown copy
(`/_astro/`, `/pagefind/`, `/app/` and so on) skip the script
(`run_worker_first` in `wrangler.jsonc`); the build fails if one of them
holds a copy. The script is
[`website/scripts/agent-worker.mjs`](../website/scripts/agent-worker.mjs)'s
output: `@uijig/site-kit`'s two-line entry and the `@sagegrouse/astro`
worker modules it imports, copied as plain ES modules, because `live` has
no `node_modules` beyond wrangler. The Worker is connected to this
repository with **Workers Builds**, whose production branch is `live`.
`live` holds **one orphan commit** whose tree is a complete Wrangler
project:

| Path in `live` | From |
|----------------|------|
| `wrangler.jsonc`, `package.json`, `pnpm-lock.yaml`, `pnpm-workspace.yaml` | [`website/deploy/`](../website/deploy/) at the published commit |
| `.nvmrc` | [`website/.nvmrc`](../website/.nvmrc) at the published commit (the Node version Cloudflare installs) |
| `public/` | the built site (`website/dist`) |
| `worker/` | the built agent-markdown script (`website/dist-worker`) |

On every new `live` commit, Cloudflare installs wrangler from
`pnpm-lock.yaml` (pnpm at the version `package.json`'s `packageManager`
names, through corepack; Cloudflare sets `CI`, so pnpm refuses to change the
lockfile), runs no build command, and runs `npx --no wrangler deploy`, which
uses the wrangler just installed (`--no`: never download one). **Cloudflare
never builds the site**: it cannot (the build needs the Go binary, the web
app's build and Playwright). GitHub Actions builds it and pushes it to
`live`, and holds no Cloudflare token.

**A green Publish site (or Release) run means `live` moved, not that the
site deployed.** The deploy's status and logs are in Cloudflare: Workers &
Pages → `gantry` → Deployments.

### What CI does

- **On pull requests**, `ci.yml`'s `changes` job decides whether the change
  touches anything the site is built from or checks against (`website/`,
  `docs/`, `examples/`, `web/`, `internal/`, `cmd/`, `core/`, `skills/`,
  `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`,
  `Makefile`, `go.mod`/`go.sum`, `ci.yml`, `site.yml`, `publish.yml` or
  `scripts/test-publish-guards.sh`). If so,
  its `site` job runs [`site.yml`](../.github/workflows/site.yml): the build
  and every check `make site-test` runs (`site-check`, `check-links`, the
  CSP and link-checker tests, the unit tests, and Playwright with axe in
  Chromium). `CI Gate` accepts the site job skipped only when `changes` said
  it was not needed.
- **On a stable release**, [`publish.yml`](../.github/workflows/publish.yml)
  has three jobs:
  1. `resolve` (read-only) decides whether to publish, which commit to build
     and which version the site shows. It skips, with a notice, a
     pre-release (`v0.9.0-rc.1`), a tag that is not the newest stable
     release (a `v0.7.5` patch after `v0.8.0` does not take the site back),
     a run by hand from a branch other than `main`, with or without a tag,
     and anything before the first stable release.
  2. `build` is `site.yml` with a read-only token. It uploads `website/dist`
     and `website/dist-worker` as artifacts only when every check passed.
  3. `publish`, the only job with `contents: write`, runs no project code
     and no JavaScript. It takes `website/deploy/` and `website/.nvmrc` from
     the published commit as data (a sparse checkout that leaves no
     credentials behind), puts the site artifact in `public/` and the
     Worker artifact in `worker/`. It refuses:
     - a version that is not `vX.Y.Z`;
     - a `website/deploy/` that tracks anything but `wrangler.jsonc`,
       `package.json`, `pnpm-lock.yaml` and `pnpm-workspace.yaml` (each a
       regular file, not a symlink), or lacks one of them, or a missing
       `website/.nvmrc`;
     - any deploy file that strays from its **allow-list**, since
       Cloudflare runs or serves whatever they say: a `package.json` with a
       key beyond its seven (`scripts` above all: Cloudflare's install would
       run lifecycle scripts) or any dependency but the pinned wrangler; a
       `pnpm-workspace.yaml` or `pnpm-lock.yaml` that is not byte for byte
       the reviewed file (both SHA-256s are pinned in `publish.yml`); a `.nvmrc` that is not a
       Node version; a `wrangler.jsonc` with any key but `name`,
       `compatibility_date`, `routes`, `workers_dev`, `main` and `assets`
       (`directory`, `binding`, `run_worker_first`, `not_found_handling`,
       `html_handling`), so no `build` and no script but
       `./worker/index.js`, no binding but `ASSETS`, and `run_worker_first`
       only `"/*"` and exclusions; or one that does not name the `gantry` Worker,
       serves assets from anywhere but `./public`, routes anywhere but the
       one custom domain `gantry.uijig.com`, or turns on `workers.dev`;
     - a Worker artifact without `index.js`, or holding anything but
       regular `.js` files;
     - anything at `live`'s root but those files, `public/` and `worker/`;
     - any `.git*` path in the tree, in any case;
     - a site lacking a file it needs (`index.html`, `404.html`, a rendered
       `_headers`, `app/index.html`, `app/sw.js`, `app/core/gantry.wasm`, a
       rule page, every `schema/v1/*.json`).

     It then replaces `live` with one orphan commit holding exactly that
     tree, recording its version in a `Gantry-Version:` trailer, pushed with
     `--force-with-lease` against the `live` head it read. It refuses to
     publish a version that is no longer the newest stable tag, or to
     replace a `live` that records a newer version; a `publish-live`
     concurrency group runs one publish at a time. An unchanged tree is not
     pushed, so Cloudflare deploys nothing.

  `release.yml` calls `publish.yml` directly because GoReleaser publishes the
  release with the `GITHUB_TOKEN`, and an event the `GITHUB_TOKEN` raises
  starts no workflow, so `release: published` alone would never fire for a
  normal release. [`scripts/test-publish-guards.sh`](../scripts/test-publish-guards.sh)
  runs `resolve`'s and `publish`'s guards, cut from `publish.yml` as they
  stand, against fixture trees: each guard must refuse its bad fixture, and
  the repository's own `website/deploy/` must pass. **Raising wrangler
  means updating both of its pins at the top of `publish.yml`'s guards in
  the same pull request**: `wrangler_version` and `lockfile_sha256` (the
  new `pnpm-lock.yaml`'s SHA-256); editing
  `website/deploy/pnpm-workspace.yaml` means updating `workspace_sha256`.
  That test fails until you do.

A push to `main` that touches a blog post (`website/blog/`) publishes
`main` too, under the newest stable release's version, so a post goes live
when it merges (and carries whatever else `main` holds since the release).

Nothing else moves `live` but **Publish site** run by hand (Actions →
Publish site → Run workflow, on `main`; from any other branch it is
skipped, tag or not): with `tag` empty it publishes `main`
under the newest stable release's version; with a tag, that release's
commit, which must be the newest stable release.

### Who can deploy

`live` is a **deploy trigger**: Cloudflare checks out every new `live`
commit and runs what its root holds with the Workers Builds API token. So
**write access to `live` is deploy access to gantry.uijig.com.**
`publish`'s guards cover only the path through `publish.yml`; anyone who can
push to `live` another way bypasses them. No ruleset may block the bot's
forced push to `live`: the `main` ruleset must target `main` only. In
Cloudflare, **Settings → Builds → API token** can replace the default token
with a narrower one (Account → Workers Scripts → Edit, and Zone → Workers
Routes → Edit and Zone → Read on `c65llc.com`).

### Cloudflare setup (once, by a human)

Nobody can do this from the repository; until it is done, `live` moves on
each release and nothing serves it.

1. In the Cloudflare dashboard, **create a Workers project named `gantry`**
   (Workers & Pages → Create → import a repository), connected to the
   GitHub repository **`c65llc/gantry`** with **production branch `live`**.
   The name must equal `name` in
   [`website/deploy/wrangler.jsonc`](../website/deploy/wrangler.jsonc), or
   every build fails.
2. **Give the Workers Builds GitHub app access to `c65llc/gantry`**
   (install or authorise the Cloudflare app when asked; it needs this
   repository only).
3. **Build command:** leave it **empty**. **Deploy command:**
   `npx --no wrangler deploy`. **Root directory:** `/`. Turn
   **non-production branch builds off**: only `live` has a `wrangler.jsonc`
   at its root.
4. **Build variables:** at most `WRANGLER_SEND_METRICS` = `false`. Do not
   set `NODE_VERSION`, `PNPM_VERSION` or `SKIP_DEPENDENCY_INSTALL`: `live`'s
   `.nvmrc` and `packageManager` decide them.
5. **Add the custom domain `gantry.uijig.com`** to the Worker (Settings →
   Domains & Routes). `wrangler.jsonc` declares the same route, so the first
   deploy claims it too.

The first `live` exists after the first stable release that carries
`publish.yml` (or a by-hand **Publish site** from `main`). Read that first
build's log in Cloudflare: Node is the version in `website/.nvmrc`, pnpm is
the `packageManager` version, the install reports the lockfile up to date,
and the deploy ran the wrangler the lockfile pins.

**A failed deploy** (Publish site green, the Cloudflare build red): read its
log in Cloudflare, fix the cause, and retry that build there. Running
Publish site again does not help: the tree is unchanged, so it pushes
nothing. To roll back, use the Worker's **Deployments** tab, then fix
forward with a release.

### After a release: check the site

```bash
site=https://gantry.uijig.com
for p in / /app/ /getting-started/install/ /rules/ruling-cell-blank/ /schema/v1/ruling.json /blog/ /releases/ /releases/rss.xml; do
  printf '%s %s\n' "$(curl -s -o /dev/null -w '%{http_code}' "$site$p")" "$p"
done
curl -sI "$site/" | grep -i '^content-security-policy'
curl -sI "$site/app/" | grep -i '^content-security-policy'
curl -sI "$site/app/core/gantry.wasm" | grep -i '^content-type'
```

Every path answers `200`, the landing page's quick start names the new
release, and `/releases/` lists it first, linking to its GitHub release (the
site reads the release history from the GitHub releases API when it is built,
`website/scripts/releases.mjs`). `/` has one `Content-Security-Policy`, with hashes in `script-src`
and no `'unsafe-inline'` there. `/app/` has one policy, the app's own
(`img-src` with `blob:`, `worker-src 'self'`). The wasm is
`application/wasm`.

## Local dry run

```bash
goreleaser check
goreleaser release --snapshot --clean   # writes dist/ (gitignored); publishes nothing
dist/gantry_$(go env GOOS)_$(go env GOARCH)*/gantry version
```

The extension's CI check is the `vscode` job, which runs `make vscode-package`
and `scripts/check-vsix.sh` on every pull request, so the release path is
exercised before a tag. A dry run of the package alone is
`make vscode-package` (it writes `web/vscode/gantry-vscode-0.0.0-dev.vsix`,
gitignored). A dry run of a desktop bundle is `make desktop-bundle BUNDLES=dmg VERSION=0.0.0` (macOS; `nsis` on Windows, `appimage` on Linux), which writes under `web/desktop/src-tauri/target/release/bundle/`. CI's `desktop-bundle` job builds the macOS `.dmg` this way on every pull request and runs `scripts/check-desktop-bundles.sh`; the Windows and Linux bundles are built only by a release, so a break there shows at the tag (see A failed release).

Publishing to the Visual Studio Marketplace is not set up: it
needs a publisher account and a token, and the `.vsix` is installed from the
release (`code --install-extension`).

**The macOS bundles are signed and notarised; the Windows bundle is not code signed yet.** `desktop-notarize` signs the macOS app and dmg with the Developer ID and notarises them (Desktop updates, below); a Windows Authenticode certificate is not part of this pipeline yet, and [the desktop guide](guides/desktop.md) tells users how to get past SmartScreen. There is no Intel macOS bundle: GitHub retired its Intel macOS runners, so the macOS leg builds on Apple silicon only.

## Desktop updates

The desktop app updates itself (`web/desktop/src-tauri/src/update.rs`, which
runs the updater shared from [tarmac](https://github.com/c65llc/tarmac)): at
launch and from **Check for Updates…** (the Gantry menu on macOS, Help elsewhere) it reads
`https://github.com/c65llc/gantry/releases/latest/download/latest.json`,
which is the newest stable release's (a pre-release is never "latest"), and
asks before it downloads anything and again, once the download is verified,
before it closes to install it. It installs only a bundle whose signature
checks against `plugins.updater.pubkey` in `tauri.conf.json` and names the
version `latest.json` announces (`requireSignedVersion`). Development builds
(`0.0.0…`) and Linux builds other than the AppImage do not check;
`GANTRY_NO_UPDATE_CHECK=1` turns the launch check off.

- **The key.** The private key and its password are the repository secrets
  `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`; the
  maintainer keeps the only other copy offline. A release without them
  fails in `desktop-sign`, before anything is published.
- **Never lose it.** Installed apps trust only the public key they were
  built with. A release signed with a new key is refused by every app
  installed before it, whose users then have to download the new release
  by hand. To rotate the key, ship one release that carries the new public
  key, signed with the old one, and switch the secrets after it.
- **macOS code signing.** `desktop-notarize` (after `desktop-bundle`,
  before `desktop-sign`) signs the `.app` and the `.dmg` with the Developer
  ID Application certificate, with the hardened runtime and a secure
  timestamp, notarises both with Apple and staples the tickets
  (`scripts/sign-macos-bundle.sh`); the updater's signature then covers the
  file exactly as published. It reads four organization secrets, which must
  list this repository under **Repository access**:
  `MACOS_DEVELOPER_ID_CERT_BASE64` (the certificate and key as a base64
  `.p12`), `MACOS_DEVELOPER_ID_CERT_PASSWORD`, `MACOS_NOTARY_APPLE_ID`
  and `MACOS_NOTARY_APP_PASSWORD` (an app-specific password for that Apple
  ID); the team ID comes from the certificate. A release without them, or whose notarisation Apple
  rejects (the job prints Apple's log), fails there, before anything is
  published. The Windows bundle is not code signed yet; when it is, that
  also happens before `desktop-sign`.
- **What works unsigned.** The updater downloads with its own HTTP client,
  so the file carries no Mark of the Web (Windows), and runs the setup or
  swaps the AppImage without a SmartScreen prompt. The first download from
  the website still gets that prompt on Windows until the setup is code
  signed.

## Future

Signing `checksums.txt` (cosign keyless) and publishing artifact attestations are a
follow-up: releases are verified by SHA-256 only.
