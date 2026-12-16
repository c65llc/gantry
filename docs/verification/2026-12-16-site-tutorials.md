# Site tutorials verification

The site gains a **Tutorials** section: one GUI tutorial per major feature of
the app (the ledger, proposing a ruling, amending one, design passes,
comparing captures, defects, gates), each with screenshots of the redesigned
app replayed from `website/tours/<slug>/tour.yaml` against Ninefold, the
sudoku example on uijig.com, pinned by commit. Tutorials and four guides carry
a header graphic and a thumbnail drawn by the shared site kit; the tutorial
overview lists them as thumbnail cards, and each page's `og:image` is its card.

## Automated checks (run on the branch head)

- `pnpm build` in `website/` (the prebuild runs `content-art.mjs --check`,
  which needs no browser), then `pnpm run check` (site-check and
  check-links), `test:unit`, `test:csp`, `test:links`, `test:site-check`:
  all pass.
- `go test ./cmd/gantry/ ./skills/ ./core/`, the packages that read `docs/`:
  pass.
- `pnpm run tours` recaptures every screenshot from the built web app
  (`web/app/dist`); `pnpm run content-art` redraws the art from them.

## Checked by eye

`/tutorials/`, `/tutorials/amend/` and `/tutorials/gates/` in a desktop
browser: art, screenshots (none broken), code blocks and the sidebar.

## Not verified

- `pnpm exec playwright test` (Chromium): all pass except the two release-history specs, which fail locally because this sandbox's GitHub API call returns 401 and the build writes an empty history; CI has a token.
- Phone widths and the dark theme were not checked by eye.
- The Cloudflare build itself; it runs `content-art.mjs --check` against the
  committed art, which passes locally.
