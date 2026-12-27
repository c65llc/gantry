---
title: "defect-ruling-missing"
description: "A defect cites no ruling, and its class is not unruled."
---

# defect-ruling-missing

Rung `refs` · correctness · default `error`

## What it catches

A defect cites no ruling, and its class is not unruled.

## Why

A defect is a gap between what was built and what the ledger says. A defect that cites no ruling has no statement of what was right, so it cannot be fixed by the ledger and cannot add to it. Only a defect of class `unruled`, which exists because there is no ruling yet, may start without one.

## Fix

Cite the ruling the defect breaks in `rulings`. If none exists, set the class to `unruled` and file a stub ruling first.

## Example

```yaml
id: D-042
class: mistranslated
rulings: []          # defect-ruling-missing
```
