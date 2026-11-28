---
id: site-entry
noun: Website entry points
status: ruled
owner: system
cells:
  web: The main navigation links to the install guide and web app. Both Get started buttons open the on-page quick start.
assertions:
  - {kind: ui-test, ref: "the main navigation links into the docs and the web app", platform: web}
  - kind: ui-test
    ref: "both Get started buttons open the quick start, as the design has them"
    platform: web
---
The @screen:site.home#navigation links to the docs and to @screen:site.app.
The @component:site-button takes visitors to the quick start. Its compact header
variant keeps the @token:site-button-compact-height minimum target.
