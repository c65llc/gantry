---
title: "penpot-file-unknown"
description: "A Penpot reference names a file UUID not listed in gantry.yaml's penpot.files."
---

# penpot-file-unknown

Rung `refs` · quality · default `info`

## What it catches

A Penpot citation names a file UUID that is absent from the optional
`penpot.files` list in `gantry.yaml`.

## Why

The optional file inventory records the designs a project expects to cite, so a different UUID can indicate the wrong design.

## Fix

Check the file UUID and the project's configured Penpot instance. Add the
file UUID to the list if the reference is intentional. When the list is
empty or omitted, Gantry makes no offline inventory claim. This rule uses
only the project configuration and does not contact the instance.

## Example

```yaml
penpot:
  baseUrl: https://design.example.test
  files: [12345678-1234-1234-1234-123456789abc]
```
