---
title: "yaml-alias-not-allowed"
description: "A YAML file or a record's front matter uses an anchor, an alias or a merge key."
---

# yaml-alias-not-allowed

Rung `schema` · correctness · default `error`

## What it catches

A YAML file or a record's front matter uses an anchor, an alias or a merge key.

## Why

YAML anchors, aliases and merge keys let one value stand in for another somewhere else in the file. For records that people and tools edit line by line, that means a change in one place alters meaning in another, and a tool that rewrites a single field can break the alias. Gantry reads records as plain data so that what a line says is what it means.

## Fix

Write the value out where it is used. Remove the `&anchor`, `*alias` and `<<` merge key.

## Example

```yaml
cells:
  ios: &answer "Five items."
  android: *answer     # yaml-alias-not-allowed
```
