---
title: "primer-line-without-defect"
description: "A primer line names no defect, a defect that does not exist, or one whose owes do not name that line."
---

# primer-line-without-defect

Rung `refs` · correctness · default `error`

## What it catches

A primer line names no defect, a defect that does not exist, or one whose owes do not name that line.

## Why

A primer is where a platform's recurring mistakes are written down for the next person. A line is only admitted if a real defect caused it and that defect owes the line, so every sentence in the primer traces to something that went wrong. Lines that cite nothing are opinions, and opinions in a primer crowd out the ones that earned their place.

## Fix

Cite the defect in the line's `defect` field, and add an `owes` entry of kind `primer` naming the line to that defect.

## Example

```yaml
lines:
  - id: tab-bar-safe-area
    wrong: Pin the tab bar to the screen edge.
    right: Pin it to the safe area.
    defect: D-042     # D-042 must owe primer ios#tab-bar-safe-area
```
