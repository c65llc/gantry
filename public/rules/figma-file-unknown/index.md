---
title: "figma-file-unknown"
description: "A Figma reference names a file key not listed in gantry.yaml's figma.files."
---

# figma-file-unknown

Rung `refs` · quality · default `info`

## What it catches

A Figma reference names a file key not listed in gantry.yaml's figma.files.

## Why

A configured file list describes the Figma files a project expects to cite.
An unfamiliar key can mean a file was duplicated or the wrong design was cited.
Gantry checks the list and address shape locally; it does not check that a node
exists in Figma.

## Fix

Correct the citation or add the intended file key to `figma.files` in `gantry.yaml`.
The finding is informational by default. Omit the list when the project does not
maintain an inventory of Figma file keys.

## Example

```yaml
figma:
  files: [ExampleKey]
```

A citation such as `@figma:DifferentKey/1:2` produces the finding.
