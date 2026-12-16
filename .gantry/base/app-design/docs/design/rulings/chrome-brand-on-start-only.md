---
id: chrome-brand-on-start-only
noun: Brand on the start screen only
status: ruled
owner: system
cells:
  web: "The start screen shows the full brand header. Each desktop app has its own project window. The palette can identify a linked record with its app glyph. Close Project (Shift+Cmd+W) returns to the start screen."
assertions:
  - kind: ui-test
    ref: "the start screen alone shows the app's icon, name and tagline"
    platform: web
  - kind: ui-test
    ref: "Close Project, in the project menu, goes back to the start screen"
    platform: web
amendments:
  - date: "2026-12-15"
    summary: Allow compact app identity glyphs and names for suite navigation.
    change: answer
    replaces: none
  - date: "2026-12-15"
    summary: Keep one window per desktop app and reserve app glyphs for contextual links and related search results.
    change: answer
    replaces: none
---

The project name anchors the workspace bar. The full icon, wordmark, and tagline belong to the start screen.

A contextual link can open a matching record in an installed sibling app when both records belong to the same checkout. A reference stays readable as text when the linked project or record is unavailable.
