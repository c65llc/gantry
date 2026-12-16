---
title: "unruled-without-stub"
description: "A defect of class unruled cites no ruling with status proposed."
---

# unruled-without-stub

Rung `refs` · correctness · default `error`

## What it catches

A defect of class unruled cites no ruling with status proposed.

## Why

A defect of class `unruled` says there was no ruling to break. Fixing it without writing one just moves the gap, so the defect must cite a `proposed` stub ruling that holds the question open. A surface may build behind a stub, and the ledger shows the pattern as asked and not yet answered.

## Fix

Create a ruling with `status: proposed` for the pattern and cite it in the defect's `rulings`.

## Example

```yaml
class: unruled
rulings: [mobile-tab-bar]   # unruled-without-stub unless this ruling is proposed
```
