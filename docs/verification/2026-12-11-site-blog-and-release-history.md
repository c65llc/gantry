# Verification: the site's blog, release history and their feeds

- **Date:** 2026-12-11
- **Change:** gantry.uijig.com gets a blog (`website/blog/`, published by starlight-blog at `/blog/` with `/blog/rss.xml`) with a first post, and a release history at `/releases/` with `/releases/rss.xml`, read from the GitHub releases API at build time, each release linking to GitHub. A push to `main` that touches a post publishes the site.
- **Code:** `website/blog/`, `website/scripts/{releases,blog-sidebar}.mjs`, `website/scripts/sync-content.sh`, `website/src/pages/releases/`, `website/astro.config.mjs`, `website/src/content.config.ts`, `website/src/pages/index.astro`, `website/src/styles/landing.css`, `.github/workflows/{site,publish}.yml`

## Verified

| Check | How | Result |
|-------|-----|--------|
| The Blog sidebar group lists published posts newest first and leaves out drafts | `website/scripts/blog-sidebar.test.mjs` | pass |
| Release parsing: drafts dropped, ordering, name fallback, notes cleaned, fixture override | `website/scripts/releases.test.mjs` | pass |
| The built sidebar lists every post; each post's Edit page link opens `website/blog/<slug>/index.md`; the blog feed has an item per post | `website/e2e/blog.spec.ts` | pass |
| `/releases/` and its feed link every release to its GitHub release, newest first; both feeds are advertised | `website/e2e/releases.spec.ts` | pass |
| `/blog/`, the first post and `/releases/` have no axe violations in light and dark | `website/e2e/a11y.spec.ts` | pass |
| The landing footer's two new links wrap instead of overflowing at 320px and 375px | `website/e2e/landing.spec.ts` | pass |
| `publish.yml`'s guards still pass their fixture tests | `scripts/test-publish-guards.sh` (61 passed) | pass |
| The CI build with the read-only token passes every site check | CI `site / site` job on this PR | pass |

## Not verified

- The blog-push trigger in `publish.yml`: it runs only on a push to `main`, so it is first exercised when this PR merges.
- The deployed pages on gantry.uijig.com.
- A CI build when the GitHub API is unavailable: by design it fails; no test covers that path.
- Release notes holding images (none of the current releases have any).
