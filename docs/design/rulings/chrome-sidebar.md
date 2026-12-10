---
id: chrome-sidebar
noun: The sidebar
status: ruled
owner: system
cells:
  web: "The window's left column, on the sidebar material, holds the current view's navigator and can be hidden and shown from the toolbar; it collapses on narrow windows."
assertions:
  - kind: ui-test
    ref: "the sidebar is a source list: the view's navigator, its selected row grey, and it hides and shows"
    platform: web
---

Every view of @screen:app.project-window puts its list or filters in the sidebar; on @screen:app.open it lists the recent projects.
