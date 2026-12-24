---
title: "shipped-unseen"
description: "A ruling moved from proposed to ruled, or a Starboard screen moved to shipped, with no new evidence frame that shows it."
---

# shipped-unseen

Rung `history` · correctness · default `error`

## What it catches

Since this branch forked from the base (the merge-base), a ruling moved from `proposed` to `ruled`, or a Starboard screen moved to `shipped` on a platform, and no new evidence frame shows it there. A frame is new when the fork point's manifest does not list it.

- A ruling is seen on a platform when one of its amendments cites, in `evidence`, a new frame of that platform. The ruling's `n/a` cells and the `core` cell are not asked.
- A screen is seen on a platform when a new frame of that platform carries the label `starboard capture` gives it: `<pass>-<platform>-<screen>-<form factor>`, with the screen ID's dots as hyphens and the frame's device as the form factor.

## Why

A test name can hold an answer without anyone looking at the result. A ruling that ships with only a test behind it, or a screen marked shipped that was never captured, can look nothing like its design and still pass every check. Shipping something should mean somebody saw it.

## Fix

Capture the build on each platform the finding names and record the frames: `starboard capture --pass <pass>` for screens, or `gantry evidence add` for anything else. Cite the frames in the ruling's amendment with `gantry amend --evidence <frame>`.

When a platform's captures are not automated yet, excuse it in `gantry.yaml` and say why; the rule then does not ask it for frames:

```yaml
evidence:
  uncaptured:
    desktop: "No capture harness for the desktop app until the build pipeline lands."
```

## Example

```yaml
# rulings/tab-bar.md: status was proposed at the fork point
status: ruled   # no amendment cites a new frame on ios -> shipped-unseen
cells:
  ios: "Five items."
```
