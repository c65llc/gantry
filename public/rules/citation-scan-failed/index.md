---
title: "citation-scan-failed"
description: "A configured citation or retired-path scan failed or matched no eligible text files."
---

# citation-scan-failed

Rung `refs` · correctness · default `error`

## What it catches

A configured citation or retired-path scan failed or matched no eligible text files.

## Why

A misspelled or stale glob could otherwise make the citation check pass
without reading the source files it was meant to check.

## Fix

Correct each pattern or remove it if the source files were retired. If a
selected file could not be read, fix the read error. Every configured glob
must match at least one eligible text file.

## Example

```yaml
lint:
  citations: ["does-not-exist/**/*.swift"]
```
