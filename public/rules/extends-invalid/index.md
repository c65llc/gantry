---
title: "extends-invalid"
description: "gantry.yaml's extends block is malformed, an override or exemption names no base ruling, or the base it pins cannot be used: no gantry.yaml or folder there, or a base file that does not load."
---

# extends-invalid

Rung `schema` · correctness · default `error`

## What it catches

gantry.yaml's `extends` block is malformed, an override or exemption names no base ruling, or the base it pins cannot be used. The block needs a `name` (lowercase and kebab-case), a `repo`, and a full 40-character `commit`; `path`, when given, is a clean folder of the base's repository; every `overrides` and `exempt` entry names a ruling and gives a reason. The base is unusable when there is no such folder at the pin, it has no `gantry.yaml` there, its `gantry.yaml` or a ruling does not load, it extends another base itself, or `repo: .` with `path` names this project. A project that sets `base: true` may not have an `extends` block at all.

## Why

A base's rulings are the project's to follow, not to fix, so every problem with the base, wherever in it, is reported on the `extends` line of gantry.yaml under this one rule, naming the base's file and line. Lint stops reading the base when it finds one: following half a base would look like following all of it. An override or exemption that names nothing is a departure from the base that departs from nothing, and is removed or corrected rather than kept as noise.

## Fix

Correct the block as the message says: spell out the commit in full (`git rev-parse <ref>` in the base's repository), name the folder that holds the base's `gantry.yaml`, give every entry a reason. For a base that does not load, fix it in its own repository and move the pin with `gantry extends update`, or pin an earlier commit that loads. For an override, write the project's own ruling of that ID, or drop the override.

## Example

```text
gantry.yaml:5: error extends-invalid: base "suite" (path app-design): extends/suite/docs/design/rulings/no-accent.md:3: status: value must be one of "proposed", "ruled", "superseded", "retired" (schema-invalid) (extends)
gantry.yaml:9: error extends-invalid: extends.exempt: base "suite" has no ruling no-footr (extends.exempt)
```
