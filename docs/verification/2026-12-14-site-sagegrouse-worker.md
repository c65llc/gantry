# Website: site-kit scripts and the agent-markdown Worker

- **Date:** 2026-12-14
- **Related:** c65llc/ui-jig#34 (the kit's `agent-worker` export)

The site now takes its release history, landing markdown and llms.txt check
from `@uijig/site-kit` (pinned at ui-jig `1c2ea7e`), and its Worker runs a
script in front of the static assets that answers `Accept: text/markdown`
with the page's Sagegrouse markdown copy.

Checked locally (Node 24, `pnpm build` with `bin/gantry` built from this
branch):

- `bash scripts/test-publish-guards.sh`: 67 passed. New cases refuse a
  `main` other than `./worker/index.js`, a binding other than `ASSETS`, a
  `run_worker_first` entry that is not an exclusion, a Worker artifact with
  no `index.js`, with a non-.js file, with a symlink, or missing; the good
  tree (with `worker/`) passes.
- `pnpm build` runs `scripts/agent-worker.mjs`, which wrote
  `dist-worker/index.js` and the vendored `@sagegrouse/astro` worker modules,
  and checked that no excluded folder holds a markdown copy.
- A `live`-shaped tree under `wrangler dev --local`:
  `/getting-started/install/` is HTML by default and `text/markdown` with
  `Accept: text/markdown`, both with `Vary: Accept`, the markdown one with
  `Content-Signal`; `/` gives the landing markdown.
- `pnpm test:unit` passes (26). `site-check.mjs` reports only the web app
  checks (the app was not built locally). Playwright: 139 pass; the
  `site-app` specs need the app and the release specs need `GITHUB_TOKEN`
  at build, both of which CI has.

Not verified: `publish.yml`'s new download step on GitHub (it runs only on a
release or dispatch), and the Cloudflare deploy itself, which goes live with
the next stable release. A tag cut before this change builds no
`website/dist-worker`, so republishing it fails at the Worker upload.
