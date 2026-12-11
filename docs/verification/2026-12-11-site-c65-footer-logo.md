# Site footer: monochrome C65 logo, coloured on hover

## What changed

The C65 credit in the site's footers (website/src/components/C65Credit.astro)
now draws the C65 mark monochrome, both shapes in the link's colour. Hovering
or keyboard-focusing the link turns the "65" ember (#b8653d), the coloured
C65 mark. The link still goes to https://c65llc.com.

## Verified

- `npm run build` in website/ succeeds.
- `npx playwright test e2e/footer.spec.ts --project=chromium` passes, on the
  landing page and the docs pages, in light and dark schemes: the mark is
  monochrome at rest with 3:1 contrast, ember on hover and on keyboard focus
  with 3:1 contrast.
- The landing page footer's text link "A tool from C65 LLC" is replaced by the
  same C65 credit, so the landing page carries the logo too. `e2e/landing.spec.ts`
  passes (keyboard order, no horizontal scroll down to 320px).

## Not verified

- Firefox and WebKit runs (left to CI).
- `npm run check` needs the CLI and web app built first; left to CI.
