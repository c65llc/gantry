---
title: "evidence-unreferenced"
description: "A frame in the manifest is cited by no defect, amendment or @evidence reference, and belongs to no pass."
---

# evidence-unreferenced

Rung `evidence` · quality · default `warn`

## What it catches

A frame in the manifest is cited by no defect, amendment or @evidence reference, and belongs to no pass.

## Why

A frame that nothing cites is storage with no claim attached. Left alone, the evidence store fills with captures nobody can explain. A frame counts as cited when a defect's `frames`, an amendment's `evidence` or an `@evidence:` reference names it, or when its `pass` is set: a pass's frames are the manifest entries tagged with its ID. The warning asks for either a citation that gives the frame a purpose, or its removal.

## Fix

Cite the frame from the record it supports, tag it with the pass it was captured in, or remove it from the manifest.

## Example

```yaml
frames: ["037-ios-01-places"]     # cites the frame, so it is referenced
```
