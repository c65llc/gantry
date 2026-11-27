---
id: evidence-unreferenced
rung: evidence
kind: quality
default: warn
---

# evidence-unreferenced

## What it catches

A frame in the manifest is cited by no ruling, defect or pass.

## Why

A frame that no ruling, defect or pass cites is storage with no claim attached. Left alone, the evidence store fills with captures nobody can explain. The warning asks for either a citation that gives the frame a purpose, or its removal.

## Fix

Cite the frame from the record it supports, or remove it from the manifest.

This rule arrives with the evidence release: until then `gantry lint` lists it as skipped, and `gantry evidence add` is not yet available.

## Example

```yaml
frames: ["037-ios-01-places"]     # cites the frame, so it is referenced
```
