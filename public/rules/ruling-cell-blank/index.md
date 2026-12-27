---
title: "ruling-cell-blank"
description: "A ruled ruling's cell for a configured platform is blank, an n/a has no reason, or a per-app value names an app that is not configured."
---

# ruling-cell-blank

Rung `schema` · correctness · default `error`

## What it catches

A ruled ruling's cell for a configured platform is blank, an n/a has no reason, or a per-app value names an app that is not configured.

## Why

A ruling is the one answer for a pattern on every platform. A blank cell is ambiguous: it may mean "not decided", "not applicable" or "forgot", and an implementer will read it as permission to use their judgement. Writing `n/a: <reason>` makes the absence a decision someone can read and challenge, so every configured platform has an answer or a stated reason for having none.

## Fix

Write the answer, or `n/a: <reason>`. A cell that varies by app uses `{default, apps}`, and every app named in it must be listed under `apps` in gantry.yaml.

## Example

```yaml
cells:
  ios: "Bottom tab bar, five items."
  android: ""                    # ruling-cell-blank
  web: "n/a"                     # ruling-cell-blank: n/a needs a reason
```

Fixed:

```yaml
cells:
  ios: "Bottom tab bar, five items."
  android: "Navigation bar, five items."
  web: "n/a: the web app has no tab bar"
```
