---
id: review-the-ledger
title: Review rulings, defects, and evidence
status: shipped
entry: app.open
---

The example project opens in Ledger. The toolbar also leads to Defects,
Passes, and Compare. Choose a project with captured evidence to compare frames.

```mermaid
flowchart TD
  start["@app.open"] --> ledger["@app.ledger"]
  ledger --> defects["@app.defects"]
  defects --> passes["@app.passes"]
  passes --> pass["@app.pass"]
  pass --> compare["@app.compare"]
  pass --> capture["@app.capture-intake"]
  capture --> compare
  compare --> defect["@app.defect-new"]
```

## Steps

1. Choose @app.open#example to open the example project on @app.ledger.
2. Pick a status in @app.ledger#filters and read the selected ruling in @app.ledger#inspector.
3. Use @app.ledger#toolbar to open @app.defects and narrow the list with @app.defects#filters.
4. Open @app.passes, then select a pass in @app.passes#passes to review @app.pass#frames.
5. In the desktop app, choose @app.pass#import to open @app.capture-intake. Confirm @app.capture-intake#platform and @app.capture-intake#appearance before recording two captures. Choose @app.capture-intake#compare-now to inspect the recorded pair.
6. In @app.compare, you can also select an existing pair in @app.compare#pickers. Check @app.compare#match and select Split wipe in @app.compare#modes to inspect @app.compare#frames.
7. If the captures reveal a discrepancy, select @app.compare#flag to open @app.defect-new with both captures attached.
