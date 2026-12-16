---
title: Sharing rulings with a base
description: Pin a base Gantry project with extends, so that several apps follow one set of rulings with nothing copied, and move the pin when the base changes.
---

Several apps in one suite often follow the same rulings: the chrome is
grey, the footer is the system's, a destructive action asks twice. Without
help, each app's `docs/design/rulings/` holds its own copy, and the copies
drift. With `extends`, an app's `gantry.yaml` names another Gantry project,
the **base**, pinned at one commit, and reads its rulings as read-only
**base rulings** beside its own. Nothing is copied by hand. `lint` holds the
app's own tests to every base ruling, `generate` lists them in the ledger and
on the platform pages, and the pin can be verified.

The model is the one [Airframe](https://airframe.uijig.com/guides/extends/)
uses for shared tokens: a base at a full commit, a cache of its repository,
an optional vendored copy with a digest in a lock file, and explicit
overrides and exemptions.

- [The base](#the-base)
- [A base with no tests of its own](#a-base-with-no-tests-of-its-own)
- [The app](#the-app)
- [What a base ruling asks of the app](#what-a-base-ruling-asks-of-the-app)
- [Overriding a base ruling](#overriding-a-base-ruling)
- [Exempting a base ruling](#exempting-a-base-ruling)
- [The commands](#the-commands)
- [The vendored copy and the lock file](#the-vendored-copy-and-the-lock-file)
- [Moving the pin](#moving-the-pin)
- [A base in the same repository](#a-base-in-the-same-repository)
- [Developing the base and an app together](#developing-the-base-and-an-app-together)
- [Fetching, the cache and CI](#fetching-the-cache-and-ci)
- [In the web, desktop and VS Code apps, and the MCP server](#in-the-web-desktop-and-vs-code-apps-and-the-mcp-server)
- [What lint reports](#what-lint-reports)
- [Limits](#limits)

## The base

A base is an ordinary Gantry project: a `gantry.yaml` at the root of a git
repository, or in a folder of one (`path`, below), and rulings under its
`content` directory (default `docs/design/`). It needs nothing to be
extended, and its own CI lints it as any project. Only its **rulings** are
shared: its defects, passes, primers and evidence stay its own.

**Base: `app-design/gantry.yaml`**

```yaml
version: 1
base: true
platforms:
  web: {}
  ios: {}
  android: {}
```

**Base: `app-design/docs/design/rulings/no-accent.md`**

```markdown
---
id: no-accent
noun: No accent colour in chrome
status: ruled
cells:
  web: "Chrome is grey; accent is for content."
  ios: "Chrome is grey; accent is for content."
  android: "Chrome is grey; accent is for content."
assertions:
  - {kind: unit-test, ref: chrome is grey, platform: web}
  - {kind: ui-test, ref: ChromeTests.testGrey, platform: ios}
---
Colour is for content, so that the user can find it.
```

A base ruling is read under the base's own `gantry.yaml`: its required
fields, owners, apps and profile fields are the base's, not the app's.

## A base with no tests of its own

A base that is only shared rulings has no tests: its assertions name the
apps' tests. Linted as an app, each of them would be
[`assertion-unresolved`](../rules/assertion-unresolved.md), a correctness
rule that cannot be turned off. `base: true` says the project is such a
base:

- `lint` checks each assertion's **shape** and does not resolve it: a
  `ui-test`, `unit-test` or `geometry-fn` names one of the base's platforms
  (or `core`), and a `gate-check` ref is `<gate>#<check>`. Every app that
  extends the base resolves the assertions against its own tests, as
  [below](#what-a-base-ruling-asks-of-the-app).
  A defect's `assertion` owe in the base
  ([`owes-unresolved`](../rules/owes-unresolved.md)) is checked the same
  way.
- The tally says so:

  ```console
  assertions assertion-unresolved: examined 12, findings 0 (note: base: true; checked for shape only, resolved by the apps that extend this base)
  ```

  `--json` gives the same text as the row's `note`.
- Every other rule runs as in any project: a ruled ruling still needs an
  assertion, a cell still needs one on its platform, and so on.

`base: true` is for a project that has nothing to resolve an assertion
against, so it cannot be used to quiet an app. With it, gantry.yaml may not
also set a platform's `tests`, `core` or `gates`
([`config-invalid`](../rules/config-invalid.md)), or `extends`, since a
base may not extend another project
([`extends-invalid`](../rules/extends-invalid.md)). A base that has tests
of its own leaves `base` out and is linted as any project.

`base` changes nothing for the apps: an app reads the base's rulings under
the base's `gantry.yaml`, whether or not it sets `base: true`, and resolves
their assertions against its own tests.

## The app

The app names the base, the repository to fetch it from and the **full
commit** it follows (40 hex digits, or 64 for a SHA-256 repository). A short
SHA, a branch and a tag are errors: the pin is a content address, so what
the app reads is exactly what that commit holds.

**`gantry.yaml`**

```yaml
version: 1
extends:
  name: suite
  repo: https://github.com/example/suite.git
  commit: 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6
  path: app-design
platforms:
  web:
    tests: ["web/**/*.test.ts"]
  ios:
    tests: ["ios/**/*Tests.swift"]
```

- **`name`** is lowercase letters, digits and `-`. It labels the base in
  messages, in the generated pages, in base rulings' paths
  (`extends/<name>/…`) and in the vendored copy's folder.
- **`repo`** is anything git can fetch over `https`, `ssh` or `file`: a URL,
  a local path (relative paths are from the project's root), or `.` for the
  repository the app is in.
- **`commit`** is the pin.
- **`path`** (optional) is the folder of the repository that holds the
  base's `gantry.yaml`, when it is not the root. It is a clean relative
  path, never `.`.
- **`overrides`** and **`exempt`** (optional) are below.

A base may not extend another project, and only one base is allowed.

## What a base ruling asks of the app

A base ruling is enforced against the **app's own sources**, on the app's
own platforms:

- Each of its assertions on a platform the app configures (or `core`) must
  resolve in the app's tests, as an app ruling's must
  ([`assertion-unresolved`](../rules/assertion-unresolved.md)). The
  message starts `base ruling <id>:` and names the base.
- A ruled base ruling needs a cell for each of the app's platforms
  ([`ruling-cell-blank`](../rules/ruling-cell-blank.md)). A cell for a
  platform the app does not have is not the app's concern.
- Everything that is the base's own business (its owners, apps, profile
  fields, `refs`, links, formatting) is checked by the base's CI, not the
  app's.

The ledger and the platform pages list base rulings with `(base suite)`
after their noun, and link to the vendored copy when there is one.

A base ruling is **read-only** in the app. `gantry amend` refuses it, as do
the MCP server's `gantry_ruling_amend` and the apps' editors: it changes in
the base's repository, and reaches the app when the pin moves.

## Overriding a base ruling

An app that must rule a pattern differently writes its own ruling with the
base ruling's ID, and lists it under `overrides` with the reason. The app's
ruling then replaces the base's.

```yaml
extends:
  name: suite
  repo: https://github.com/example/suite.git
  commit: 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6
  overrides:
    - ruling: no-accent
      reason: The kiosk build has a branded header.
```

A ruling with a base ruling's ID and no override is an error
([`extends-override-missing`](../rules/extends-override-missing.md)), so an
app cannot shadow a base ruling by accident. An override that names no base
ruling, or that no app ruling restates, is
[`extends-invalid`](../rules/extends-invalid.md).

## Exempting a base ruling

An app that follows a base ruling on some platforms but not others, or not
at all, says so under `exempt`, with the reason:

```yaml
extends:
  name: suite
  repo: https://github.com/example/suite.git
  commit: 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6
  exempt:
    - ruling: no-accent
      platforms: [ios]
      reason: iOS uses the system tint in navigation bars.
    - ruling: no-footer
      reason: The app has a status bar in its place.
```

With `platforms`, the ruling is not followed on those platforms: no cell or
assertion is needed there. Without it, it is not followed anywhere. The
platform pages say "Not followed here" with the reason. An exemption that
names no base ruling, an overridden one, or a platform `gantry.yaml` does not
configure is [`extends-invalid`](../rules/extends-invalid.md).

## The commands

| Command | Does |
| --- | --- |
| `gantry extends status` | Prints the pin, the cache and whether it holds the pin, the vendored copy and its digest, and any working tree read in its place. |
| `gantry extends fetch` | Fetches the pinned commit into the cache, so that `lint` works offline. |
| `gantry extends vendor` | Writes the base at the pin into `.gantry/base/<name>/`, and `gantry.lock.json`. |
| `gantry extends update [--to REF] [--dry-run]` | Moves the pin to `REF` (default: the base repository's `HEAD`), reports the base rulings added, removed and changed, and refreshes the vendored copy if there is one. |

## The vendored copy and the lock file

The apps (web, desktop and VS Code) have no git, so they cannot read the
pin. `gantry extends vendor` copies the base, as the loader reads it at the
pin, into `.gantry/base/<name>/`, and writes `gantry.lock.json`:

```json
{
  "version": 1,
  "extends": {
    "name": "suite",
    "repo": "https://github.com/example/suite.git",
    "commit": "254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6",
    "path": "app-design",
    "digest": "sha256:…"
  }
}
```

The copy holds only what the loader reads: the base's `gantry.yaml` and its
rulings. The digest is the SHA-256 of a `sha256sum`-style listing of those
files, with CRLF counted as LF, so a checkout that converts line endings
does not change it. Commit both.

The copy is checked on every load
([`extends-vendor-stale`](../rules/extends-vendor-stale.md)): the CLI, which
reads the pin with git, checks that the copy is the pin's files; the apps,
which read the copy, check it against the lock, and the lock against the
pin. An edit to the copy, or a pin moved by hand, is stale until
`gantry extends vendor` runs again. The copy is never one of the app's own
records: `.gantry/` is outside discovery, the content directory may not be
inside it, and the apps refuse to write there.

Run `gantry generate` after vendoring: the generated pages link base rulings
to their file in the copy when there is one.

## Moving the pin

```sh
gantry extends update --dry-run       # what would change
gantry extends update --to v2.3.0     # move it
gantry generate && gantry lint
```

`update` resolves the ref in the base repository (a branch, a tag, or a
commit), loads the project at the new pin before writing anything, lists the
base rulings it adds, removes and changes, then rewrites `extends.commit` in
`gantry.yaml` with every other byte as it was, and re-vendors the copy if
the project has one. A project whose base does not load at the new pin
exits 1 and writes nothing.

## A base in the same repository

`repo: .` reads the base from the repository the app is in, at the pinned
commit, from its local object store: nothing is fetched. A monorepo with
the suite's base in `app-design/` and each app in its own folder can pin
`app-design` this way and move every app's pin when the base changes.

If the local repository does not have the pinned commit (a shallow clone,
say), the base is read from the working tree instead, with a warning
([`extends-local`](../rules/extends-local.md)). A project may not extend
itself.

## Developing the base and an app together

To try a change to the base in an app before committing it, point
`GANTRY_EXTENDS_DIR` at the base's folder:

```sh
GANTRY_EXTENDS_DIR=../suite/app-design gantry lint
```

The base is read from that folder in place of the pin, with an
[`extends-local`](../rules/extends-local.md) warning, and the vendored copy
is not checked. `fetch`, `vendor` and `update` refuse to run while it is set,
since the pin is not in use.

## Fetching, the cache and CI

The CLI keeps one bare repository per base URL in a cache (the user cache
folder's `gantry/extends/`, or `GANTRY_CACHE`), fetches only the pinned
commit (falling back to a full fetch for a server that does not serve a
commit by SHA), and reads files from it with git. Fetches time out, run no
hooks, and allow only the `https`, `ssh` and `file` protocols.

- `GANTRY_OFFLINE=1` forbids fetching: a pin the cache lacks is
  [`extends-unavailable`](../rules/extends-unavailable.md).
- `UIJIG_DENY_GIT=1` (what the desktop app sets when Git access is off in
  Settings) stops every git command: nothing is fetched or read from git.
- In CI, a private base needs the job's credentials to reach its
  repository, as any git fetch does. A project with a vendored copy lints
  the same either way, since the copy is checked against the pin.

## In the web, desktop and VS Code apps, and the MCP server

The apps run Gantry's core as WebAssembly, which has no git. They read the
base from the vendored copy: the files they read include
`.gantry/base/<name>/` and `gantry.lock.json`, and they show a base ruling
with a `base` tag, its file in the copy, any exemption, and no amend form.
They refuse to write into `.gantry/base/`. With no copy, the base is
[`extends-unsupported`](../rules/extends-unsupported.md): run
`gantry extends vendor` and commit the result. The desktop app runs
`gantry extends status`, `update --dry-run`, `vendor` and `update` for you
from its Project menu (Base Status…, Check Base for Updates…, Vendor Base…,
Update Base…), asking first each time, and reads the project again after
the two that write ([Desktop app](desktop.md)).

The MCP server (`gantry mcp`) reads the base as the CLI does. A ruling it
returns carries `base` (the base's name, empty for the project's own),
`source` (its file in the vendored copy) and `exempt` when the app does not
follow it everywhere; `gantry_ruling_amend` refuses a base ruling.

## What lint reports

| Rule | When |
| --- | --- |
| [`extends-invalid`](../rules/extends-invalid.md) | The extends block, or the base it names, is wrong: a bad shape, no `gantry.yaml` or folder at the pin, a base that extends another, an override or exemption that names nothing. |
| [`extends-unavailable`](../rules/extends-unavailable.md) | The pin cannot be read: no such commit, the repository is unreachable, or offline with a cold cache. |
| [`extends-unsupported`](../rules/extends-unsupported.md) | A build with no git has no vendored copy to read. |
| [`extends-vendor-stale`](../rules/extends-vendor-stale.md) | The vendored copy or the lock is not the pin's. |
| [`extends-override-missing`](../rules/extends-override-missing.md) | An app ruling has a base ruling's ID with no override. |
| [`extends-local`](../rules/extends-local.md) | The base was read from a working tree, not the pin (warning). |

In a base itself (`base: true`), `assertion-unresolved` checks shape only
and says so in the tally ([above](#a-base-with-no-tests-of-its-own)).

## Limits

- One base per project, and a base may not extend another.
- Only rulings are shared. A base's defects, passes, primers, evidence and
  generated pages are its own.
- The history rules (`lint --base`) compare the app's own records only.
- `gantry extends` needs git; the apps need a vendored copy.
