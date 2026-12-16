---
title: "primer-line-id-duplicate"
description: "Two lines in one primer use the same ID."
---

# primer-line-id-duplicate

Rung `refs` · correctness · default `error`

## What it catches

Two lines in one primer use the same ID.

## Why

A citation or generated link can only identify a line reliably when the
primer has one line with that ID.

## Fix

Give each line its own ID. Update any defect owes and citations to match
the intended line, then run `gantry generate`.

## Example

```yaml
lines:
  - {id: safe-area, wrong: Pin to the edge, right: Inset the bar}
  - {id: safe-area, wrong: Ignore the notch, right: Respect the inset}
```
