---
title: "path-invalid"
description: "The content directory in gantry.yaml is not a relative path inside the project."
---

# path-invalid

Rung `schema` · correctness · default `error`

## What it catches

The content directory in gantry.yaml is not a relative path inside the project.

## Why

Gantry reads and writes files inside the project, and `content` decides where. A path that escapes the project root would let a configuration file point generation and formatting at files that are not the project's. Keeping the content directory relative and inside the root keeps every command's reach where a reviewer expects it.

## Fix

Set `content` to a relative path inside the project, such as `docs/design`.

## Example

```yaml
content: ../shared/design   # path-invalid: outside the project
```
