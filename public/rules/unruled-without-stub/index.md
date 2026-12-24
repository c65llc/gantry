---
title: "unruled-without-stub"
description: "An open defect of class unruled cites no ruling with status proposed, or a closed one cites no ruling."
---

# unruled-without-stub

Rung `refs` · correctness · default `error`

## What it catches

An open defect of class unruled cites no ruling with status proposed, or a closed one cites no ruling.

## Why

A defect of class `unruled` says there was no ruling to break. Fixing it without writing one just moves the gap, so the defect must cite a `proposed` stub ruling that holds the question open. A surface may build behind a stub, and the ledger shows the pattern as asked and not yet answered.

## Fix

Create a ruling with `status: proposed` for the pattern and cite it in the defect's `rulings`.

Once the question is answered, the stub is ruled and the defect closes owing that amendment (`gantry close <defect> --owes amendment:<ruling>@<date>`). A closed defect keeps citing the ruling, now `ruled`, which is no longer a finding; it must still cite a ruling that exists.

## Example

```yaml
class: unruled
rulings: [mobile-tab-bar]   # unruled-without-stub unless this ruling is proposed
```
