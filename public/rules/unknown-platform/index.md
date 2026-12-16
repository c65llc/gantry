---
title: "unknown-platform"
description: "A primer is named for a platform that gantry.yaml does not configure."
---

# unknown-platform

Rung `schema` · correctness · default `error`

## What it catches

A primer is named for a platform that gantry.yaml does not configure.

## Why

A primer is the list of mistakes one platform keeps making, so its file name is the platform it describes. A primer named for a platform the project does not configure belongs to nobody, and its lines are never checked against any platform's tests or globs.

## Fix

Rename the primer to a configured platform, or add the platform to gantry.yaml.

## Example

```text
primers/ios.md      # ios is configured
primers/tvos.md     # unknown-platform
```
