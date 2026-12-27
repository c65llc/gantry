---
title: "config-invalid"
description: "gantry.yaml breaks the config schema, such as a missing version, an unknown key or a value of the wrong type, or lint.rules names an unknown rule or sets a correctness rule."
---

# config-invalid

Rung `schema` · correctness · default `error`

## What it catches

gantry.yaml breaks the config schema, such as a missing version, an unknown key or a value of the wrong type, or lint.rules names an unknown rule or sets a correctness rule.

## Why

Every other rule reads its settings from gantry.yaml: the platforms, the owners, the defect classes and what closing each class owes. If that file can be misread, a typo silently turns a check off and the project looks clean because nothing was asked of it. Gantry therefore validates the configuration first and refuses unknown keys, and it keeps correctness rules out of lint.rules so that no project can quietly downgrade the checks that make a clean run mean something.

## Fix

Fix the key or value the finding names. To change how a quality rule reports, set it to `error`, `warn`, `info` or `off` under `lint.rules`. A correctness rule cannot be configured.

`base: true` marks a base whose assertions resolve in the apps that extend it, so it may not stand beside a platform's `tests`, `core` or `gates`: remove those, or `base: true` if the project is an app ([A base with no tests of its own](/guides/extends/#a-base-with-no-tests-of-its-own)).

## Example

```yaml
version: 1
platfroms:        # config-invalid: unknown key; did you mean platforms?
  web: {label: Web}
```
