---
title: "unknown-owner"
description: "A ruling's owner is not one of rulings.owners."
---

# unknown-owner

Rung `schema` · correctness · default `error`

## What it catches

A ruling's owner is not one of rulings.owners.

## Why

The owner of a ruling says who decides when the answer changes: the operating system, the design system, or a split between them. Naming owners from a closed list keeps "who can change this?" answerable, and stops a typo from creating a third party nobody has agreed to.

## Fix

Use one of `rulings.owners`, or add the owner to gantry.yaml.

## Example

```yaml
rulings:
  owners: [os, system, split]
---
owner: designer    # unknown-owner
```
