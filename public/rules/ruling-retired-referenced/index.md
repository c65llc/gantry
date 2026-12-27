---
title: "ruling-retired-referenced"
description: "A live record cites a ruling that is retired or superseded."
---

# ruling-retired-referenced

Rung `refs` · quality · default `warn`

## What it catches

A live record cites a ruling that is retired or superseded.

## Why

A retired or superseded ruling is no longer the answer. If live records keep citing it, new work is built against a pattern the team has already left. The warning asks the citing record to move to the current ruling, or to say why it still points at the old one.

## Fix

Cite the ruling that replaced it (its `supersededBy`), or amend the citing record.

## Example

```yaml
rulings: [old-tab-bar]    # warn: old-tab-bar is superseded by mobile-tab-bar
```
