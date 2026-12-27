---
title: "superseded-without-successor"
description: "A superseded ruling does not name the ruling that replaced it in supersededBy."
---

# superseded-without-successor

Rung `schema` · correctness · default `error`

## What it catches

A superseded ruling does not name the ruling that replaced it in supersededBy.

## Why

A superseded ruling says that a different pattern now answers the question. If it does not name the replacement, a reader who lands on the old page is told it is dead and not told where to go, and the live answer can be rebuilt from scratch in a third place. `supersededBy` keeps the chain of replacements walkable.

## Fix

Set `supersededBy` to the ID of the ruling that replaced it. A change to the same pattern is an amendment, not a supersession.

## Example

```yaml
status: superseded
supersededBy: mobile-shell   # required
```
