---
id: review-the-ledger
title: Open the example and review its rulings and defects
status: shipped
entry: app.open
---

The example project opens on the ledger; the toolbar's view switcher moves
between the ledger, the defects board and Compare, and each view's filters
are in the sidebar.

```mermaid
flowchart TD
  start["@app.open"] --> ledger["@app.ledger"]
  ledger --> defects["@app.defects"]
  defects --> compare["@app.compare"]
```

## Steps

1. Choose @app.open#example to open the example project on @app.ledger.
2. Pick a status in @app.ledger#filters and read the selected ruling in @app.ledger#detail.
3. Use the view switcher in @app.ledger#toolbar to open @app.defects, and filter it from @app.defects#filters.
4. Switch to @app.compare and put two frames side by side in @app.compare#frames.
