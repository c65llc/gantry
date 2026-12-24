---
title: "interaction-unasserted"
description: "A shipped Starboard region lists on: interactions (a swipe, a key, a long press) and no live ruling cites it as @screen:<id>#<region>."
---

# interaction-unasserted

Rung `assertions` · quality · default `info`

## What it catches

A shipped Starboard region lists on: interactions (a swipe, a key, a long press) and no live ruling cites it as @screen:<id>#<region>.

## Why

Starboard's `on:` says what a person can do to a region besides tapping it,
and what follows. A ruling is where the suite says how that should behave on
each platform, and its assertions are what hold it. A shipped gesture no
ruling cites is one nothing checks: a swipe that stops revealing its button,
or a shortcut a platform never wired, ships unseen. Screens and regions that
are proposed are skipped, and so is a region a live ruling cites in any
state (`@screen:cart.main~filled#items` counts). It is info: a project
adopting Gantry starts with many, and each is a ruling to write.

## Fix

Cite the region in the ruling that holds the interaction, with an assertion
that tests it, or write that ruling. When the interaction does something
other than Starboard says, file a defect of class `interaction`.

## Example

```yaml
# screens.yaml (Starboard)
screens:
  cart.main:
    layout:
      - region: items
        on:
          - {trigger: swipe-left, action: reveal, target: remove}   # interaction-unasserted until a ruling cites @screen:cart.main#items
```
