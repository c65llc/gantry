---
title: "content-missing"
description: "The content directory gantry.yaml names does not exist."
---

# content-missing

Rung `schema` · correctness · default `error`

## What it catches

The content directory gantry.yaml names does not exist.

## Why

Records are the project's memory, and the content directory is where they live. A project whose content directory is absent has no rulings, no defects and nothing for any rule to examine, which would lint clean. Gantry treats the missing directory as a failure so that an empty result always means "examined and found nothing", never "looked in the wrong place".

## Fix

Create the directory, or correct `content` in gantry.yaml. `gantry init` creates the standard layout.

## Example

```yaml
version: 1
content: docs/design   # content-missing: docs/design does not exist
```
