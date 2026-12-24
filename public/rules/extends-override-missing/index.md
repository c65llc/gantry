---
title: "extends-override-missing"
description: "A ruling of the project has the ID of a base ruling, and extends.overrides does not list it."
---

# extends-override-missing

Rung `schema` · correctness · default `error`

## What it catches

A ruling of the project has the ID of a base ruling, and gantry.yaml's `extends.overrides` does not list it.

## Why

There is one ruling per pattern. A project ruling with a base ruling's ID would replace the suite's answer without anyone saying so, which is the drift a base exists to prevent. Replacing a base ruling is allowed, but only explicitly, with the reason written down beside the pin.

## Fix

If the project means to replace the base's answer, list the ruling in `extends.overrides` with the reason. If it means not to follow the base ruling at all, or not on some platforms, remove its own ruling and list it in `extends.exempt` instead. Otherwise rename the project's ruling.

## Example

```yaml
extends:
  name: suite
  repo: https://github.com/example/suite.git
  commit: 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6
  overrides:
    - ruling: no-accent
      reason: The kiosk app's chrome carries the brand colour by contract.
```
