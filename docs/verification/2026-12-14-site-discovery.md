# Site discovery links and suite graph: verification

The site now uses the uijig site kit's `discovery('gantry')` integration
(c65llc/ui-jig#31). Checked locally on 2026-12-14, with the site built from
this branch (`pnpm build` in website/, release fixture, version from the
latest tag):

- The build ran the kit's discovery check after the build, and it passed.
  The home page's `<head>` has `<link rel="alternate" type="text/plain"
  href="/llms.txt">` and a schema.org SoftwareApplication with `@id`
  `https://gantry.uijig.com/#software`, `isPartOf` `https://uijig.com/#software`,
  `sameAs` the repository and `softwareVersion` from the release tag. The
  footer links `/llms.txt`. Every docs page has the same head link, and the
  shared docs footer shows the llms.txt link.
- `sitemap-0.xml` lists `https://gantry.uijig.com/llms.txt`. `robots.txt` is
  generated and names the sitemap index.
- The e2e footer, site-design and landing specs pass. `site-check` shows
  only the web-app problems it reports when web/app/dist is not built.
- The README links uijig.com under its badges, has a latest-release badge,
  and no longer pins a release in its install snippets: `go install …@latest`,
  the binary download reads the latest tag from the GitHub API, and the
  Action's `version:` reads `vX.Y.Z` and points at the badge.

Not verified here: the live site. It changes at this tool's next release,
when the site is published. The daily suite audit in ui-jig checks it from
then on.

The landing footer spec now expects the llms.txt link last. The README's
design-check install line moves to Airframe v0.25.0, the version CI uses.
