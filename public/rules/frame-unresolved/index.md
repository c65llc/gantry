---
title: "frame-unresolved"
description: "A defect's frames or an amendment's evidence names a frame that is not in the evidence manifest."
---

# frame-unresolved

Rung `refs` · correctness · default `error`

## What it catches

A defect's frames or an amendment's evidence names a frame that is not in the evidence manifest.

## Why

A frame is a captured screenshot that shows a defect or an amendment's evidence. Citing a frame that is not in the manifest leaves the claim with nothing to look at, which is how a design argument turns into one person's recollection. Every citation has to resolve to a frame whose hash is recorded.

## Fix

Add the frame with `gantry evidence add`, or correct the label in `frames`.

## Example

```yaml
frames: ["037-ios-01-places"]   # frame-unresolved: not in evidence/manifest.yaml
```
