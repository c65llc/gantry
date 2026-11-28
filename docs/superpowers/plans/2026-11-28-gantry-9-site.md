# Gantry Step 9: The Website Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Publish gantry.c65llc.com the way Starboard publishes starboard.c65llc.com. That means:
- the landing page, built from PR #1's design;
- the docs: getting started, concepts, guides and reference;
- one page per lint rule at `/rules/<id>/`, where every finding's `docs` link already points;
- the JSON schemas at `/schema/v1/<kind>.json`, where every schema's `$id` already points;
- the web app at `/app/`.

The site is rebuilt on every stable release.

**Architecture:** This is a port of Starboard's `website/` (c65llc/starboard @ `800e098`): Astro with Starlight. A `sync-content.sh` prebuild copies the repository's own sources into the site, so nothing is written twice. A `csp-postbuild` step hashes inline scripts into a strict CSP. A `site-check` keeps the site in step with the binary, and `check-links` makes every internal link resolve. Playwright with axe covers the pages.

Publishing follows Starboard's `publish.yml`. On a stable release it builds the site and pushes the built tree as a single orphan commit to a `live` branch. Cloudflare Workers Builds deploys `live` to `gantry.c65llc.com` through `website/deploy/wrangler.jsonc`. GitHub holds no Cloudflare token.

**Tech Stack:** Astro, `@astrojs/starlight` and `starlight-blog`, at the exact versions in Starboard's `website/package.json`. Also pnpm, Node 24, Playwright and `@axe-core/playwright`.

**Spec:** `docs/specs/2026-11-27-gantry-design.md`. The CLI's docs links (`docs/rules/pages.go`: `gantry.c65llc.com/rules/<id>/`) and the schema `$id`s (`gantry.c65llc.com/schema/v1/<kind>.json`) are the contract this site fulfils.

**Design source:** `site/` from PR #1 (`index.html`, `style.css`, `copy.js`, and `assets/` with the logos, icons, Inter and JetBrains Mono plus their OFL licences). The landing page keeps PR #1's copy, layout and assets. Starboard supplies only the site's machinery: Starlight, sync, CSP, checks and publish.

## Global Constraints

- Every new `.ts`, `.mjs`, `.astro`, `.css` and `.sh` file starts with the AGPL SPDX header and `Copyright 2026 C65 LLC`.
- The repo is public. Nothing committed may carry private names, local paths or usernames.
- `website/` is its own pnpm project, like Starboard's (not in the `web/` workspace). It has `minimumReleaseAge: 4320`, and every dependency is pinned to the exact version Starboard uses. Anything new is pinned to an exact version at least 3 days old.
- **Nothing synced is committed.** `.gitignore` covers it: docs, rules, schemas, the app and community pages are copied at build time. Only `website/src` (pages, components, styles and config), `website/scripts`, `website/e2e` and `website/deploy` are committed.
- **CSP:** no `unsafe-inline` and no `unsafe-eval`. Inline scripts are hashed by `csp-postbuild`. `/app/` keeps its own CSP (`wasm-unsafe-eval` for core) as a per-path header.
- **Accessibility:** axe passes on the landing page and on one page of each docs section, in light and dark, with keyboard navigation.
- **Gate for every task:** `make ci`, plus `make site-test` (build, `site-check`, `check-links`, unit tests and e2e on Chromium). Run `export PATH=/opt/homebrew/opt/node@24/bin:/opt/homebrew/bin:$PATH` first.
- **Commits:** use the global noreply author, end each with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`, and stage files by name.

## Review Focus

1. **A lint rule with no page.** Every ID in `gantry rules --json` has a built page at `/rules/<id>/` whose title is the ID, and no page exists for a rule that isn't there. A rule added later without a page fails `site-check`. Owner: Task 2.
2. **A schema `$id` that 404s.** For every `internal/schema/*.schema.json`, its `$id` path exists in `dist/` byte for byte. Owner: Task 2.
3. **The version shown drifting from the release.** The landing page and docs show `GANTRY_VERSION`, falling back to the newest stable tag and then `dev`. The install snippet's URLs name that version. `site-check` asserts both. Owner: Task 1.
4. **A broken internal link or image.** `check-links` fails the build on any of them, including links into `/app/` and anchors. Owner: Task 1, and later tasks keep it green.
5. **A publish from a non-stable or non-newest tag.** `publish.yml` skips it with a notice. The `live` commit holds only the built site and the copied `website/deploy` files, and its guards refuse a `wrangler.jsonc` routing anywhere but `gantry.c65llc.com`. Owner: Task 3.

---

### Task 1: The site, its landing page and its machinery

**Files:**
- Create `website/`, ported from Starboard:
  - `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `.nvmrc`, `astro.config.mjs`, `tsconfig.json`;
  - `src/pages/index.astro` (the landing page);
  - `src/components/{Footer,C65Credit}.astro`, `src/styles/{landing,starlight}.css`, `src/content.config.ts`, `src/agpl.md`;
  - `scripts/{sync-content.sh,version.mjs,csp-postbuild.mjs,check-links.mjs,site-check.mjs,test-csp-postbuild.sh,test-check-links.sh}`;
  - `e2e/` (with `server.mjs`), `playwright.config.ts`.
- Create `docs/getting-started/{install,first-project,ci}.md` and `docs/concepts/*.md`. These are new prose. Gantry has neither section yet. Write them from the spec and README, short and accurate, and check every command they show against the real CLI.
- Move the brand assets to `docs/brand/`, which `sync-content` copies. Remove `site/` once the landing page reproduces it. Its README content moves to `docs/brand/README.md`.
- Modify the root `Makefile` (`site`, `site-test`), `.gitignore`, and `README.md` (a link to the site).

**Interfaces:**
- **The landing page** (`index.astro`) renders PR #1's `site/index.html` content and sections with its CSS, ported into `landing.css`. `copy.js` becomes a small hashed inline script, or a module from `/_astro`. The fonts are self-hosted from the brand assets.
- **The install snippet** names the shown version.
- **Navigation** links into the docs and `/app/`.
- **The Starlight sidebar:** Getting Started; Concepts; Reference; Rules (collapsed, autogenerated); Guides (agents, app, vscode, desktop when present, evidence); Examples, if any generated pages exist; then contributing, security, code of conduct and licence, synced from the repo's files where they exist. Leave the blog out: Gantry has no posts.
- **`version.mjs`:** `GANTRY_VERSION`, else the newest `v*.*.*` stable tag, else `dev`. It writes `src/generated/version.json`.

- [ ] **Step 1:** Write `site-check` assertions for the version (Review Focus 3) and the brand assets, port `check-links` and its test, and port the e2e specs (landing page, docs page, axe, light and dark, keyboard).
- [ ] **Step 2:** Run `make site-test`. Expected: FAIL.
- [ ] **Step 3:** Implement. Write the getting-started and concepts pages.
- [ ] **Step 4:** Run `make ci site-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(site): the Gantry website, its landing page and its docs`.

### Task 2: Rule pages, schemas and the app

**Files:**
- Modify `website/scripts/sync-content.sh` and `site-check.mjs`, and add e2e specs.

**Interfaces:**
- **Rules:** `sync-content` copies `docs/rules/*.md` to `/rules/<id>/`, giving each page a title of its ID and a description of the rule's summary from `gantry rules --json`, which the build runs on the built binary.
  - `site-check` asserts that the set of rule pages equals the set of rule IDs (Review Focus 1).
  - It also asserts that `docs/rules/pages.go`'s base URL is the site's `/rules/`.
- **Schemas:** `internal/schema/*.schema.json` goes to `public/schema/v1/<kind>.json` byte for byte. `site-check` asserts each `$id` resolves to its file (Review Focus 2).
- **The app:** `web/app/dist` goes to `public/app/`, without source maps or `.vite`.
  - The app's own CSP and its `/app/*` cache rules travel as Workers static-asset `_headers`, so it keeps `wasm-unsafe-eval`, and only under `/app/`.
  - The app's service worker scope must stay `/app/`.
  - An e2e test opens `/app/`, runs "Try the example" and sees the ledger.
- **Examples:** if `gantry generate` writes pages for `examples/reference-slice`, show them as an Examples section. If not, skip it.

- [ ] **Step 1:** Write the tests: `site-check` for rules and schemas, plus e2e for a rule page and for `/app/`.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make ci site-test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(site): a page per rule, the schemas and the app at /app/`.

### Task 3: Publishing

**Files:**
- Create `.github/workflows/site.yml` (build and check, a reusable workflow) and `.github/workflows/publish.yml` (release, then site, then the `live` branch), both ported from Starboard.
- Create `website/deploy/{wrangler.jsonc,package.json,pnpm-workspace.yaml,pnpm-lock.yaml}`, with `name: gantry` and the route `gantry.c65llc.com` as a custom domain.
- Modify:
  - `.github/workflows/ci.yml`: add a `site` job that calls `site.yml` on PRs touching `website/**`, `docs/**`, `internal/schema/**`, `web/app/**` or `site/` (the paths-filter pattern from step 7's `changes` job), and add it to the CI Gate.
  - `release.yml`: after the release publishes, call `publish.yml` with the tag, as Starboard does.
  - `docs/releasing.md`: the site section, `live`, and the one-time Cloudflare setup.

**Interfaces:**
- **Permissions:** `publish.yml`'s `publish` job alone has `contents: write`, and only to push `live`. It runs no JS from the build: the site is built in the `contents: read` `site.yml` job and handed over as an artifact.
- **Guards:** keep Starboard's guards in full. Stable, newest-tag-only publishing; `website/deploy/` tracking only the expected files; no `scripts` key in the deploy `package.json`; the route pinned to `gantry.c65llc.com`.
- **Cloudflare:** the one-time setup is a user step, documented in `docs/releasing.md`. Create the Workers project `gantry` connected to `c65llc/gantry`'s `live` branch, with the deploy command `npx --no wrangler deploy` and no build command. Add `gantry.c65llc.com` as its custom domain, and grant the Workers Builds GitHub app access to the repository.

- [ ] **Step 1:** Write the tests: a dry-run script, `scripts/test-publish-guards.sh`, that runs the guard logic against fixture trees and covers each guard's refusal. Then actionlint.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make ci site-test`, the guard test and actionlint. Expected: PASS.
- [ ] **Step 5:** Commit `ci(site): publish the website to live on every stable release`.

---

## Done means

- Every Review Focus test exists and passes.
- `make site` builds `website/dist` with:
  - the landing page;
  - the docs;
  - every rule at `/rules/<id>/`;
  - every schema at its `$id`;
  - the app at `/app/`.
- axe passes, and `check-links` is clean.
- CI's `site` job is green on the PR.
- After merge and the next release, `publish.yml` pushes `live`. The site goes live once the user completes the one-time Cloudflare setup, which can't be done from here.
