# Releasing Gantry

A release is a `vX.Y.Z` tag on `main`. Pushing the tag runs
[`.github/workflows/release.yml`](../.github/workflows/release.yml), which
builds, checksums and publishes everything; nobody uploads anything by hand.

## The pieces

| Piece | What it does |
|-------|--------------|
| [`release-drafter.yml`](../.github/workflows/release-drafter.yml) + [config](../.github/release-drafter.yml) | On every push to `main`, keeps one **draft** release named after the next version (`vX.Y.Z`) with notes from the merged PRs, grouped by their Conventional Commit type. On PRs it labels them from their title. |
| [`.goreleaser.yaml`](../.goreleaser.yaml) | GoReleaser v2.20.3 (`release.extra_files` uploads the `.vsix` and its checksum): builds `cmd/gantry` for darwin, linux and windows on amd64 and arm64 (`CGO_ENABLED=0`, version injected into `internal/version.Version`), archives them as `gantry_<version>_<os>_<arch>.tar.gz` (`.zip` on windows) and writes `checksums.txt` (SHA-256). Its own changelog is off. |
| [`release.yml`](../.github/workflows/release.yml) | On a `vX.Y.Z` tag push. Job `verify` (read-only token, no persisted credentials) checks the tag is on `main` and runs `make ci`. Job `vscode-package` (read-only token, after `verify`) builds the VS Code extension with `make vscode-package VERSION=<tag without the v>`, checks it with `scripts/check-vsix.sh`, and uploads the `.vsix` and its SHA-256 as an artifact: building it runs third-party JavaScript (pnpm's dependencies, esbuild, vsce), which therefore never runs beside the write token. Job `release` (holds `contents: write`, needs both, and runs no tests and no JavaScript) downloads that artifact into `web/vscode/`, where `release.extra_files` globs it, checks it against its SHA-256, and runs GoReleaser, which adopts the draft of the same name, keeps its notes, attaches the six archives and `checksums.txt` and the VS Code extension (`gantry-vscode-<version>.vsix` and `gantry-vscode.sha256`), and publishes it; then it moves the floating tags, handing the token to git only for that push. The `.vsix` is attached by GoReleaser in the same publish, because a published release is immutable and nothing can be attached after it.|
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
   `gantry-vscode-0.1.0.vsix` with `gantry-vscode.sha256`, and `v0` and
   `v0.1` point at the tagged commit:

   ```bash
   gh release view v0.1.0 --json assets --jq '.assets[].name'
   git fetch --tags --force && git rev-parse v0.1.0^{commit} v0^{commit} v0.1^{commit}
   ```

5. **Smoke-test the published release.** Run it the way a user would, in a
   scratch repository: `uses: c65llc/gantry@v0` with `version: v0.1.0` and
   `args: version`. `Action test` covers the snapshot build, not the published
   assets.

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
gitignored). Publishing to the Visual Studio Marketplace is not set up: it
needs a publisher account and a token, and the `.vsix` is installed from the
release (`code --install-extension`).

Signing `checksums.txt` (cosign keyless) and publishing artifact attestations are a
follow-up: releases are verified by SHA-256 only.
