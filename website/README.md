# Gantry website

Astro/Starlight marketing site, documentation and local-first app for Gantry.
Use Node 24 and the pinned pnpm version from this directory.

```sh
pnpm install --frozen-lockfile
pnpm dev
pnpm test:unit
```

From the repository root, `make site-test` builds the CLI, WebAssembly,
app and site, then runs the complete website gate. Configuration lives in
`astro.config.mjs`, `sagegrouse.config.ts` and `content/site/landing/index.md`.

## Home page visuals

`src/components/HomeVisual.astro` owns the layered screenshot, foreground
preview and icon. Replace files under `public/showcase/` to refresh captures;
keep their dimensions or update the image dimensions in the component.
`RelatedTools.astro` owns the linked toolkit below the hero. Its current-app
mark comes from the site kit, and the hero shows docs/brand/gantry-icon.svg,
the icon on its solid tile;
peer marks live in `public/showcase/suite/`. Replace those SVGs in place when
the suite icons change. Source peer marks are UI Jig’s `public/assets/*-mark.svg`.

The hero plays once, then replays on mouse/pen or keyboard entry. Reduced motion
prevents playback and stops an active animation. The app screenshot remains a
normal link if JavaScript is unavailable. No canvas content is simulated in CSS.

Open UI Jig’s Model Shop project in the Gantry desktop app. Capture its
Compare view with the storefront in light and dark for
`public/showcase/editor.webp`, and its Ledger for
`public/screens/ledger.webp`. Save each full desktop window at
1600 × 1075. Capture the storefront evidence at the same viewport in
both appearances and save it under `public/showcase/`.

Related: https://github.com/c65llc/gantry/issues/123
