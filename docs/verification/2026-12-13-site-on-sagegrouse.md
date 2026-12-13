# Website on Sagegrouse and the uijig site kit: verification

Local build (`pnpm build` in website/, with the Sagegrouse packages packed
from source and the site kit from ui-jig at fb2ccfb): built, markdown
written for 104 pages (the 404, the web app and the blog's listing pages
are excluded on purpose).

- Screenshots against a build of main (1280 px, dark and light, reduced
  motion): the docs pages, the blog and the 404 match apart from
  anti-aliasing. The one visible change is on the landing page: the
  related-tools card for Gantry now draws the Gantry mark on its dark tile,
  like the Airframe and Starboard cards, instead of the bare blue mark.
- `pnpm test:unit`: 30 of 30 pass.
- e2e: site-design 6 of 6, plus a11y, blog, contrast, csp, docs, download,
  examples, footer, home-visual, landing, license, responsive and rules
  all pass. contrast and footer now resolve colours through a canvas, since
  the tokens are OKLCH; docs' font check accepts the shared stack, which
  names "Inter Variable" before the brand's self-hosted "Inter".
  releases.spec needs the GitHub API and site-app needs web/app/dist, so
  neither ran locally.
- `airframe --root website lint --strict` and `build --check`, `gantry
  --dir website lint --strict` and the root `gantry lint --strict` are
  clean. Root gantry.yaml now names `airframe: [website]`, so the
  site-entry ruling's @component and @token refs still resolve.
  The website lint needs Airframe with c65llc/airframe#258 (base
  rulings); CI's Airframe pin moves once that is released.

Not yet possible: a frozen-lockfile install. @sagegrouse/docs 0.1.0 and
@sagegrouse/astro 0.3.0 are not on npm yet, so pnpm-lock.yaml is main's and
is regenerated once they publish.

Re-pinned 2026-12-13 to ui-jig d2b9c69 (the squash merge of ui-jig#29) for the site-design base, the vendored Gantry base and the site kit; `airframe build`, `airframe lint` and a frozen install pass with no other changes.

Airframe pin moved to v0.25.0 (3e5c951, includes airframe#258); `make design-check` passes locally with it.
