---
id: site-entry
noun: Website entry points
status: ruled
owner: system
cells:
  web: The main navigation links to the install guide and web app. The hero opens the app; its secondary Get started action opens the install guide. The compact header action opens the on-page quick start.
assertions:
  - {kind: ui-test, ref: "the main navigation links into the docs and the web app", platform: web}
  - kind: ui-test
    ref: "the hero opens the app and keeps the install and quick-start routes"
    platform: web
amendments:
  - date: "2026-12-12"
    by: Codex
    summary: The hero opens the app, its secondary action opens the install guide, and the compact header action retains the quick start.
    change: answer
    replaces: none
---
The @screen:site.home#navigation links to the docs and to @screen:site.app.
The hero uses @component:site-button to open @screen:site.app. Its secondary
action opens the install guide. The compact header variant keeps the quick-start
route and the @token:site-button-compact-height minimum target.
