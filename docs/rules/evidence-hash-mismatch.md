---
id: evidence-hash-mismatch
rung: evidence
kind: correctness
default: error
---

# evidence-hash-mismatch

## What it catches

An LFS pointer's oid, or a pulled file's SHA-256, differs from the manifest.

## Why

Frames are content-addressed: the hash in the manifest is the frame's identity. If the file or its LFS pointer says a different hash, the frame that records cite is not the frame in the repository, and a screenshot has been swapped without anyone saying so. Git LFS hashes with SHA-256 too, so the pointer's oid can be checked without downloading the file.

## Fix

Re-add the frame with `gantry evidence add`, or restore the original file.

This rule arrives with the evidence release: until then `gantry lint` lists it as skipped, and `gantry evidence add` is not yet available.

## Example

```text
manifest sha256: ab3f...   blob oid: 91c2...   # evidence-hash-mismatch
```
