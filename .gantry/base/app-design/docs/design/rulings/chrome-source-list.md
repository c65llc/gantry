---
id: chrome-source-list
noun: Source lists
status: ruled
owner: system
cells:
  web: "A view's list of items (the app's records, its filters, recent projects) is a source list in the sidebar: rows of the row height, an icon or a status glyph, a one-line or two-line label, and a grey selected row."
assertions:
  - kind: ui-test
    ref: "the sidebar is a source list: the view's navigator, its selected row grey, and it hides and shows"
    platform: web
---

The recent projects on the start screen are a source list, and so is each view's list in the project window's sidebar.
