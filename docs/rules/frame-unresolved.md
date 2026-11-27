---
id: frame-unresolved
rung: refs
kind: correctness
default: error
---

# frame-unresolved

## What it catches

A defect's frames or an amendment's evidence names a frame that is not in the evidence manifest.

## Why

A frame is a captured screenshot that shows a defect or an amendment's evidence. Citing a frame that is not in the manifest leaves the claim with nothing to look at, which is how a design argument turns into one person's recollection. Every citation has to resolve to a frame whose hash is recorded.

## Fix

Add the frame with `gantry evidence add`, or correct the label in `frames`.

`gantry evidence add` arrives with the evidence release and is not yet available; until then, add the frame's blob and manifest entry by hand.

## Example

```yaml
frames: ["037-ios-01-places"]   # frame-unresolved: not in evidence/manifest.yaml
```
