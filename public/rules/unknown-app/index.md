---
title: "unknown-app"
description: "A ruling, defect or pass names an app that gantry.yaml does not list."
---

# unknown-app

Rung `schema` · correctness · default `error`

## What it catches

A ruling, defect or pass names an app that gantry.yaml does not list.

## Why

Apps are a closed list in gantry.yaml so that a ruling, defect or pass can say which product it concerns and be filtered by it. An app name outside the list is almost always a typo, and a typo means the record is never found by the app it was meant for.

## Fix

Correct the name, or add the app to `apps` in gantry.yaml.

## Example

```yaml
apps: [slides, tasks]
---
apps: [slidez]       # unknown-app
```
