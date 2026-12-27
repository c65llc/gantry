---
title: "ruling-field-missing"
description: "A ruled ruling lacks a field rulings.required lists (the pattern box)."
---

# ruling-field-missing

Rung `schema` · correctness · default `error`

## What it catches

A ruled ruling lacks a field rulings.required lists (the pattern box).

## Why

A pattern is not fully ruled until its measurable facts are written down: for The reference profile that is the box, states, touch target, dark-edge treatment and tokens. A ruling that records only prose lets each platform measure something different and then call it a match. `rulings.required` names the fields a project refuses to leave to judgement.

## Fix

Add the missing field to the ruling's front matter (a value that is null or blank, such as the empty string `gantry new ruling` writes, counts as missing), or remove it from `rulings.required` if the project does not need it.

## Example

```yaml
rulings:
  required: [noun, owner, cells, assertion, box]
```

A ruled ruling without `box:`, or with `box: ""`, fails with `ruling-field-missing`.

`assertion` in `rulings.required`, or `assertions` as the ruling spells the key, asks for the ruling's assertions. A ruled ruling without any is reported once, as [`ruling-assertion-missing`](/rules/ruling-assertion-missing/), not by this rule.
