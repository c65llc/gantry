---
title: "record-platform-unknown"
description: "A defect or pass names a platform that gantry.yaml does not configure."
---

# record-platform-unknown

Rung `schema` · correctness · default `error`

## What it catches

A defect or pass names a platform that gantry.yaml does not configure.

## Why

The per-platform pages that `gantry generate` writes list a defect under each platform it names, by exact match against the configured platforms. A misspelled platform therefore puts the defect on no page at all, while every other rule still passes, so an open defect quietly disappears from the view people read for that platform. Rejecting the name keeps every defect on the pages it belongs to.

## Fix

Correct the name, or add the platform under `platforms` in gantry.yaml.

## Example

```yaml
platforms: { web: {}, ios: {} }
---
platforms: [ios, iso]   # record-platform-unknown: iso
```
